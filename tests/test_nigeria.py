import unittest
from datetime import datetime, timedelta

from fraudengine.customers import Receiver, Sender
from fraudengine.engine import Engine
from fraudengine.graph import Graph
from fraudengine.rulebook import Rulebook
from fraudengine.settings import default_settings

NOON = datetime(2026, 8, 1, 12)
NAIRA = 100
DAY = timedelta(days=1)
YEAR = timedelta(days=365.25)
RULES = Rulebook(default_settings())


def paid(txn, source, dest, naira, after=timedelta(0), **extra):
    return {"txn": txn, "at": NOON + after, "source": source, "dest": dest, "amount": naira * NAIRA,
            "kind": "TRANSFER", "device": "", "balance": 10_000_000 * NAIRA, **extra}


class TakeoverTest(unittest.TestCase):
    def points(self, sender, naira=50_000, after=timedelta(0), **extra):
        return sum(points for points, _ in RULES.ask("control", paid("1", "V", "R", naira, after, **extra), sender))

    def test_a_sim_swap_counts_for_three_days(self):
        sender = Sender(sim_swapped=NOON)
        self.assertEqual([self.points(sender, after=d * DAY) for d in (0, 2.9, 3)], [20, 20, 0])

    def test_a_raised_limit_counts_for_one_day(self):
        sender = Sender(limit_raised=NOON)
        self.assertEqual([self.points(sender, after=d * DAY) for d in (0, 0.9, 1)], [15, 15, 0])

    def test_a_large_payment_from_a_new_phone_counts_only_after_the_cap_ends(self):
        sender = Sender()
        sender.new_devices["NEW"] = NOON
        large = dict(device="NEW", balance=100_000 * NAIRA)
        self.assertEqual([self.points(sender, after=d * DAY, **large) for d in (0.9, 1, 2.9, 3)], [0, 15, 15, 0])
        self.assertEqual(self.points(sender, naira=20_000, after=DAY, **large), 0)
        self.assertEqual(self.points(sender, after=DAY, device="OLD", balance=100_000 * NAIRA), 0)

    def test_a_loan_counts_only_when_most_of_it_leaves_within_a_day(self):
        sender = Sender(loan=(NOON, 80_000 * NAIRA))
        self.assertEqual(self.points(sender, naira=40_000), 5)
        self.assertEqual(self.points(sender, naira=39_000), 0)
        self.assertEqual(self.points(sender, after=DAY), 0)

    def test_small_payments_are_left_alone(self):
        sender = Sender(sim_swapped=NOON, limit_raised=NOON, loan=(NOON, 10_000 * NAIRA))
        self.assertEqual(self.points(sender, naira=9_999), 0)


class OwnerTest(unittest.TestCase):
    def signs(self, receiver, naira=50_000):
        return {kind for kind, _ in RULES.ask("incoming", paid("1", "X", "R", naira), receiver, False, NOON)} - {"DORMANT"}

    def test_a_week_old_account_receiving_a_million_is_a_sign(self):
        self.assertEqual(self.signs(Receiver(NOON - 6 * DAY), 1_000_000), {"NEW_ACCOUNT"})
        self.assertEqual(self.signs(Receiver(NOON - 6 * DAY), 999_999), set())
        self.assertEqual(self.signs(Receiver(NOON - 7 * DAY), 1_000_000), set())

    def test_a_child_may_own_a_student_account_but_not_a_business(self):
        old = NOON - 90 * DAY
        self.assertEqual(self.signs(Receiver(old, "business", NOON - 12 * YEAR)), {"CHILD_OWNER"})
        self.assertEqual(self.signs(Receiver(old, "business", NOON - 19 * YEAR)), set())
        self.assertEqual(self.signs(Receiver(old, "business", None)), set())
        self.assertEqual(self.signs(Receiver(old, "student", NOON - 17 * YEAR)), set())

    def test_two_or_three_accounts_are_normal_and_four_are_remembered(self):
        account, payment = Receiver(NOON - 90 * DAY), paid("1", "X", "R", 50_000)
        self.assertEqual([[kind for kind, _ in RULES.ask("background", payment, account, n)] for n in (2, 3, 4)], [[], [], ["MANY_ACCOUNTS"]])

    def test_a_known_payer_or_a_small_payment_is_not_a_sign(self):
        engine = Engine()
        engine.on_customer("R", NOON - DAY, "business", NOON - 12 * YEAR)
        engine.on_paid(paid("1", "X", "R", 19_999))
        engine.on_paid(paid("2", "X", "R", 5_000_000))
        self.assertEqual(engine.cases.by_account, {})

    def test_outgrown_uses_the_birth_date_and_falls_back_to_the_opening_date(self):
        def check(segment="student", opened=1, age=None):
            return bool(RULES.ask("background", paid("1", "X", "R", 50_000),
                                  Receiver(NOON - opened * YEAR, segment, age and NOON - age * YEAR), 1))
        self.assertTrue(check(age=27))
        self.assertFalse(check(age=25, opened=8))
        self.assertTrue(check(opened=6.1))
        self.assertFalse(check(opened=5.9))
        self.assertFalse(check(segment="salaried", age=40, opened=9))


class EngineTest(unittest.TestCase):
    def engine(self, *accounts):
        """Each account is (name, days open, segment, age, owner)."""
        engine = Engine()
        for name, days, segment, age, owner in accounts:
            engine.on_customer(name, NOON - days * DAY, segment, age and NOON - age * YEAR, owner)
        return engine

    def event(self, engine, account, kind, device="", beneficiary="", after=timedelta(0)):
        engine.on_event({"at": NOON + after, "account": account, "kind": kind, "device": device,
                         "beneficiary": beneficiary})

    def test_a_stolen_phone_with_a_swapped_sim_and_raised_limit_is_stopped(self):
        engine = self.engine(("V", 900, "salaried", 40, "B1"))
        for kind in ("SIM_SWAPPED", "LIMIT_RAISED", "BENEFICIARY_ADDED"):
            self.event(engine, "V", kind, beneficiary="EXT")
        decision = engine.decide(paid("1", "V", "EXT", 90_000, device="OWN", balance=100_000 * NAIRA))
        self.assertEqual((decision.action, decision.score), ("HOLD", 70))
        self.assertIn("SIM was swapped in the last three days", decision.reasons)

    def unusual(self, engine, dest="EXT"):
        """Most of the balance, far above the usual amount, to a beneficiary added just now: 50 points."""
        for number in range(5):
            engine.on_paid(paid(f"u{number}", "V", "SHOP", 1_000))
        self.event(engine, "V", "BENEFICIARY_ADDED", beneficiary=dest)
        return engine.decide(paid("9", "V", dest, 90_000, balance=100_000 * NAIRA))

    def test_one_phone_sign_asks_for_proof_and_two_stop_the_payment(self):
        expected = {(): 50, ("SIM_SWAPPED",): 59, ("LIMIT_RAISED",): 59, ("SIM_SWAPPED", "LIMIT_RAISED"): 85}
        for kinds, score in expected.items():
            engine = self.engine(("V", 900, "salaried", 40, "B1"))
            for kind in kinds:
                self.event(engine, "V", kind)
            decision = self.unusual(engine)
            self.assertEqual((decision.score, decision.action), (score, "HOLD" if len(kinds) == 2 else "VERIFY"), kinds)

    def test_one_phone_sign_stops_a_payment_to_a_reported_account(self):
        engine = self.engine(("V", 900, "salaried", 40, "B1"), ("M", 900, "salaried", 30, "B2"))
        engine.on_paid(paid("1", "X", "M", 60_000))
        engine.on_report("1", NOON)
        self.event(engine, "V", "SIM_SWAPPED")
        decision = engine.decide(paid("2", "V", "M", 90_000, balance=100_000 * NAIRA))
        self.assertEqual((decision.score, decision.action), (75, "HOLD"))

    def test_one_phone_sign_never_lowers_a_score(self):
        engine = self.engine(("V", 900, "salaried", 40, "B1"))
        self.event(engine, "V", "SIM_SWAPPED")
        self.event(engine, "V", "DEVICE_REGISTERED", "NEW")
        self.event(engine, "V", "BENEFICIARY_ADDED", beneficiary="EXT")
        decision = engine.decide(paid("1", "V", "EXT", 90_000, device="NEW", balance=100_000 * NAIRA))
        self.assertEqual(decision.score, 65)

    def test_an_honest_owner_of_four_accounts_is_left_alone(self):
        engine = self.engine(*((name, 900, "salaried", 40, "B1") for name in "ABCD"))
        for number, account in enumerate("ABCD"):
            engine.on_paid(paid(str(number), "X", account, 60_000))
        self.assertEqual(engine.cases.by_account, {})

    def test_many_accounts_back_up_a_report_whichever_comes_first(self):
        for report_first in (True, False):
            engine = self.engine(*((name, 900, "salaried", 40, "B1") for name in "ABCD"))
            engine.on_paid(paid("1", "X", "A", 60_000 if not report_first else 15_000))
            engine.on_report("1", NOON)
            engine.on_paid(paid("2", "Y", "A", 60_000, DAY))
            self.assertEqual([c.account for c in engine.cases.review_queue()], ["A"])
            self.assertEqual(set(engine.cases.by_account["A"].signs), {"REPORT", "MANY_ACCOUNTS"})

    def test_a_loan_is_remembered_from_the_bank_paying_it_in(self):
        engine = self.engine(("V", 900, "salaried", 40, "B1"))
        engine.on_paid(paid("1", "EXT-LOAN", "V", 80_000, kind="LOAN", balance=0))
        self.assertEqual(engine.decide(paid("2", "V", "EXT", 60_000, DAY / 24)).reasons,
                         ["sends out a loan taken in the last day"])
        self.assertEqual(engine.cases.by_account, {})

    def test_an_outgrown_account_is_never_watched_for_that_alone(self):
        engine = self.engine(("G", 2000, "student", 30, "B1"))
        engine.on_paid(paid("1", "X", "G", 60_000))
        self.assertEqual(engine.cases.by_account, {})

    def test_a_graduate_returning_to_a_dormant_account_is_watched_but_not_reviewed(self):
        engine = self.engine(("G", 2000, "student", 30, "B1"))
        engine.on_paid(paid("0", "A", "B", 1_000))
        engine.on_paid(paid("1", "X", "G", 60_000, 31 * DAY))
        self.assertEqual(set(engine.cases.by_account["G"].signs), {"DORMANT"})

    def test_one_unusual_payment_to_a_graduate_is_watched_but_not_reviewed(self):
        engine = self.engine(("G", 2000, "student", 30, "B1"), ("V", 900, "salaried", 40, "B2"))
        self.event(engine, "V", "SIM_SWAPPED")
        self.event(engine, "V", "LIMIT_RAISED")
        engine.on_paid(paid("1", "V", "G", 90_000, balance=100_000 * NAIRA))
        engine.on_paid(paid("2", "X", "G", 60_000, DAY))
        self.assertEqual(set(engine.cases.by_account["G"].signs), {"RISKY_PAYER"})

    def test_outgrown_adds_to_a_fraud_report(self):
        engine = self.engine(("G", 2000, "student", 30, "B1"), ("S", 900, "student", 20, "B2"))
        for number, account in enumerate("GS"):
            engine.on_paid(paid(f"a{number}", "X", account, 60_000))
            engine.on_report(f"a{number}", NOON)
            engine.on_paid(paid(f"b{number}", "Y", account, 60_000, DAY))
        self.assertEqual({a: set(c.signs) for a, c in engine.cases.by_account.items()},
                         {"G": {"REPORT", "OUTGROWN"}, "S": {"REPORT"}})

    def test_a_company_opened_with_a_childs_identity_and_millions_goes_to_a_person(self):
        engine = self.engine(("SHELL", 1, "business", 11, "B1"), ("SHOP", 1, "business", 35, "B2"))
        engine.on_paid(paid("1", "X", "SHELL", 5_000_000))
        engine.on_paid(paid("2", "X", "SHOP", 5_000_000))
        self.assertEqual([c.account for c in engine.cases.review_queue()], ["SHELL"])
        self.assertEqual(set(engine.cases.by_account["SHOP"].signs), {"NEW_ACCOUNT"})

    def test_the_other_account_of_a_reported_owner_scores_higher(self):
        engine = self.engine(("M1", 90, "salaried", 30, "B1"), ("M2", 90, "salaried", 30, "B1"),
                             ("C", 90, "salaried", 30, "B2"))
        engine.on_paid(paid("1", "X", "M1", 60_000))
        engine.on_report("1", NOON)
        scores = {a: engine.decide(paid("2", a, "EXT", 5_000, DAY)).score for a in ("M2", "C")}
        self.assertEqual(scores, {"M2": 30, "C": 0})

    def test_accounts_without_a_bvn_are_not_linked_to_each_other(self):
        engine = self.engine(*((name, 90, "salaried", 30, "") for name in "ABCDE"))
        self.assertEqual(engine.graph.accounts_held("A"), 0)
        engine.on_paid(paid("1", "X", "A", 60_000))
        self.assertEqual(engine.cases.by_account, {})

    def test_the_graph_counts_an_owners_accounts_once(self):
        graph = Graph(default_settings())
        for account in ("A", "B", "B", "C"):
            graph.add_owner(account, "B1")
        self.assertEqual((graph.accounts_held("A"), graph.accounts_held("Z")), (3, 0))
        self.assertEqual(set(graph.neighbours("A")["owner"]), {"B", "C"})


if __name__ == "__main__":
    unittest.main()
