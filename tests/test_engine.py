import shutil
import tempfile
import unittest
from datetime import datetime, timedelta
from pathlib import Path

from fraudengine.engine import Engine
from fraudengine.graph import Graph
from fraudengine.replay import replay
from fraudengine.settings import default_settings
from fraudsim.simulate import simulate, write

NOON = datetime(2026, 1, 1, 12)
NAIRA = 100


def paid(txn, source, dest, naira, minutes=0, **extra):
    return {"txn": txn, "at": NOON + timedelta(minutes=minutes), "source": source, "dest": dest,
            "amount": naira * NAIRA, "kind": "TRANSFER", "device": "", "balance": 10_000_000 * NAIRA, **extra}


class GraphTest(unittest.TestCase):
    def setUp(self):
        self.graph = Graph(default_settings())

    def pay(self, source, dest, naira, minutes):
        self.graph.add_payment(NOON + timedelta(minutes=minutes), source, dest, naira * NAIRA)

    def linked(self, account):
        """Only the links that are set, leaving out the ring."""
        return {name: value for name, value in self.graph.links(account).items() if value and name != "ring"}

    def test_money_passed_on_quickly_links_the_accounts_at_once(self):
        self.pay("V", "M1", 50_000, 0)
        self.pay("M1", "M2", 46_000, 20)
        self.assertEqual(self.linked("M2"), {})
        self.graph.add_report("M1")
        self.assertEqual(self.linked("M2"), {"money_from_reported": 1})

    def test_slow_or_unrelated_spending_is_not_passing_on(self):
        self.pay("V", "M1", 50_000, 0)
        self.pay("M1", "SHOP", 9_000, 20)
        self.pay("M1", "M2", 46_000, 300)
        self.graph.add_report("M1")
        self.assertEqual((self.linked("M2"), self.linked("SHOP")), ({}, {}))

    def test_counters_count_every_payment_and_report(self):
        for minutes in (0, 5):
            self.pay("V", "M1", 50_000, minutes)
        for minutes in (20, 25):
            self.pay("M1", "M2", 46_000, minutes)
        for _ in range(3):
            self.graph.add_report("M1")
        self.assertEqual((self.graph._passing("M1"), self.graph.reports["M1"]), ((2, 1.0), 3))
        stored = self.graph._run("MATCH (a:Account)-[:PASSED_TO]->(b:Account) RETURN a.id, b.id")
        self.assertEqual(stored, [["M1", "M2"]])

    def test_shared_phone_and_shared_destination(self):
        for account, device in (("M1", "PHONE"), ("M2", "PHONE"), ("V", "OTHER")):
            self.graph.add_device_use(account, device)
        self.pay("V", "M1", 50_000, 0)
        self.pay("M1", "OUT", 46_000, 20)
        self.pay("V", "M2", 60_000, 30)
        self.pay("M2", "OUT", 55_000, 50)
        self.graph.add_report("M1")
        self.assertEqual(self.linked("M2"), {"phone_with_reported": 1, "destination_with_reported": 1})
        self.assertEqual(self.graph.reported_users("PHONE", besides="M2"), ["M1"])
        self.assertEqual(self.graph.reported_users("PHONE", besides="M1"), [])
        self.assertEqual(self.linked("V"), {})

    def test_everyone_uses_cash_so_cash_links_nobody(self):
        self.pay("V", "M1", 50_000, 0)
        self.pay("M1", "CASH", 46_000, 20)
        self.pay("V", "M2", 60_000, 30)
        self.pay("M2", "CASH", 55_000, 50)
        self.graph.add_report("M1")
        self.assertEqual(self.linked("M2"), {})

    def test_a_ring_is_found_before_anyone_reports_it(self):
        """M1 -> M2 -> M3 pass money on; NEW only shares a phone with M1."""
        for start in (0, 400):
            self.pay("V", "M1", 50_000, start)
            self.pay("M1", "M2", 46_000, start + 20)
            self.pay("M2", "M3", 43_000, start + 40)
            self.pay("M3", "OUT", 40_000, start + 60)
        self.graph.add_device_use("M1", "PHONE")
        self.graph.add_device_use("NEW", "PHONE")
        self.assertEqual(self.graph.ring("NEW"), ({"M1", "M2", "M3"}, {"phone", "fast money"}))
        self.assertEqual(self.linked("NEW"), {})
        self.graph.add_report("M1")
        self.assertEqual(self.linked("NEW"), {"phone_with_reported": 1})

    def test_only_the_last_50_payments_count(self):
        for start in (0, 30, 60):
            self.pay("V", "M1", 50_000, start)
            self.pay("M1", "M2", 46_000, start + 10)
        self.assertTrue(self.linked("M1")["moves_money_fast"])
        for minutes in range(1_000, 1_050):
            self.pay("M1", "SHOP", 300, minutes)
        self.assertNotIn("moves_money_fast", self.linked("M1"))

    def test_a_reported_link_is_never_hidden_behind_harmless_ones(self):
        for number in range(12):
            self.graph.add_device_use(f"A{number:02d}", "PHONE")
        self.pay("V", "A11", 50_000, 0)
        self.graph.add_report("A11")
        near = self.graph.neighbours("A00")
        self.assertEqual(len(near["phone"]), 5)
        self.assertIn("A11", near["phone"])
        self.assertEqual(self.linked("A00")["phone_with_reported"], 1)

    def test_a_family_or_an_honest_customer_is_not_a_ring(self):
        for account in ("PARENT", "CHILD", "AUNT"):
            self.graph.add_device_use(account, "FAMILY")
        self.pay("V", "PARENT", 50_000, 0)
        self.pay("PARENT", "CHILD", 46_000, 20)
        self.assertEqual(self.graph.ring("AUNT"), (set(), set()))

    def test_clearing_a_victim_leaves_everyone_elses_phones_alone(self):
        for account, phone in (("MUM", "FAMILY"), ("SON", "FAMILY"), ("VICTIM", "OWN"), ("SISTER", "OWN"),
                               ("THIEF", "STOLEN"), ("VICTIM", "STOLEN")):
            self.graph.add_device_use(account, phone)
        self.graph.clear_victim("VICTIM", "THIEF", stolen_with="STOLEN")
        self.assertEqual([self.graph.shares_phone(a) for a in ("SON", "VICTIM", "THIEF")], [True, True, False])


class DecisionTest(unittest.TestCase):
    def event(self, engine, account, kind, device="", beneficiary=""):
        engine.on_event({"at": NOON, "account": account, "kind": kind, "device": device, "beneficiary": beneficiary})

    def test_ordinary_payment_is_allowed(self):
        decision = Engine().decide(paid("1", "A", "B", 5_000))
        self.assertEqual((decision.action, decision.score, decision.reasons), ("ALLOW", 0, []))

    def test_a_phone_shared_with_a_reported_account_is_not_enough_to_stop_a_payment(self):
        engine = Engine()
        self.event(engine, "CHILD", "LOGIN", "FAMILY")
        self.event(engine, "PARENT", "LOGIN", "FAMILY")
        engine.on_paid(paid("1", "X", "CHILD", 20_000))
        engine.on_report("1", NOON)
        decision = engine.decide(paid("2", "PARENT", "SHOP", 20_000, 60, device="FAMILY"))
        self.assertEqual((decision.action, decision.score), ("ALLOW", 30))

    def test_takeover_paying_a_reported_mule_is_blocked_with_reasons(self):
        engine = Engine()
        engine.on_paid(paid("1", "X", "MULE", 80_000))
        engine.on_report("1", NOON)
        self.event(engine, "V", "DEVICE_REGISTERED", "NEW")
        self.event(engine, "V", "BENEFICIARY_ADDED", "NEW", "MULE")
        decision = engine.decide(paid("2", "V", "MULE", 90_000, 5, device="NEW", balance=100_000 * NAIRA))
        self.assertEqual(decision.action, "BLOCK")
        self.assertIn("receiver received 1 payment(s) reported as fraud", decision.reasons)
        self.assertIn("phone was added in the last day", decision.reasons)

    def ring_of_three(self, engine, shared_phone):
        """M1, M2 and M3 each pass on two payments along a chain, and M3 pays NEW."""
        engine.on_customer("NEW", NOON - timedelta(days=900))
        for start in (0, 60):
            for number, (source, dest) in enumerate((("V", "M1"), ("M1", "M2"), ("M2", "M3"), ("M3", "NEW"))):
                engine.on_paid(paid(f"{start}{number}", source, dest, 50_000 - number * 1_000, start + number * 5))
        if shared_phone:
            self.event(engine, "NEW", "LOGIN", "PHONE")
            self.event(engine, "M1", "LOGIN", "PHONE")

    def test_a_ring_opens_a_case_but_adds_nothing_to_the_score(self):
        engine = Engine()
        self.ring_of_three(engine, shared_phone=True)
        decision = engine.decide(paid("9", "NEW", "SHOP", 5_000, 2_000))
        self.assertEqual((decision.action, decision.score), ("ALLOW", 0))
        self.assertEqual(engine.cases.by_account["NEW"].reasons,
                         ["tied to 3 other suspicious accounts by fast money and phone"])

    def test_one_kind_of_link_is_not_a_ring(self):
        engine = Engine()
        self.ring_of_three(engine, shared_phone=False)
        self.assertEqual(engine.graph.ring("NEW"), ({"M1", "M2", "M3"}, {"fast money"}))
        engine.decide(paid("9", "NEW", "SHOP", 5_000, 2_000))
        self.assertNotIn("NEW", engine.cases.by_account)

    def takeover(self, engine):
        self.event(engine, "MULE", "LOGIN", "THIEF")
        self.event(engine, "V", "DEVICE_REGISTERED", "THIEF")
        engine.on_paid(paid("1", "V", "MULE", 80_000, 5, device="THIEF"))

    def test_a_reported_takeover_unlinks_the_victim_from_the_thief(self):
        engine = Engine()
        self.takeover(engine)
        self.assertEqual(engine.graph.neighbours("V")["phone"], ["MULE"])
        engine.on_report("1", NOON)
        self.assertEqual(engine.graph.neighbours("V")["phone"], [])
        self.assertEqual(engine.decide(paid("2", "V", "SHOP", 5_000, 3_000)).score, 0)

    def test_a_suspect_cannot_clear_their_own_links_by_reporting(self):
        engine = Engine()
        engine.on_paid(paid("0", "X", "V", 20_000))
        engine.on_report("0", NOON)
        self.takeover(engine)
        engine.on_report("1", NOON)
        self.assertEqual(engine.graph.neighbours("V")["phone"], ["MULE"])

    def test_a_large_payment_to_a_new_account_on_a_shared_phone_opens_a_case_and_a_watch(self):
        engine = Engine()
        engine.on_customer("NEW", NOON - timedelta(days=10))
        engine.on_paid(paid("0", "X0", "NEW", 60_000))
        self.assertNotIn("NEW", engine.cases.by_account)
        self.event(engine, "NEW", "LOGIN", "PHONE")
        self.event(engine, "OTHER", "LOGIN", "PHONE")
        engine.on_paid(paid("1", "X0", "NEW", 60_000, 1))
        self.assertNotIn("NEW", engine.cases.by_account)
        engine.on_paid(paid("2", "X2", "NEW", 60_000, 2))
        self.assertEqual(engine.cases.by_account["NEW"].reasons,
                         ["new account shares a phone and received a large payment"])
        warning = "sender had a warning sign in the last day"
        self.assertIn(warning, engine.decide(paid("3", "NEW", "OUT", 5_000, 500)).reasons)
        self.assertNotIn(warning, engine.decide(paid("4", "NEW", "OUT", 5_000, 1_500)).reasons)

    def test_an_old_account_on_a_family_phone_is_left_alone(self):
        engine = Engine()
        engine.on_customer("OLD", NOON - timedelta(days=900))
        self.event(engine, "OLD", "LOGIN", "FAMILY")
        self.event(engine, "CHILD", "LOGIN", "FAMILY")
        engine.on_paid(paid("1", "X", "OLD", 60_000))
        self.assertEqual(engine.cases.by_account, {})

    def test_only_a_quiet_account_counts_as_dormant(self):
        engine, day = Engine(), 24 * 60
        for account in ("QUIET", "ACTIVE"):
            engine.on_customer(account, NOON - timedelta(days=900))
        engine.on_paid(paid("0", "X", "QUIET", 60_000))
        self.assertEqual(engine.cases.by_account, {})  # the records only start here, so nobody is known to be quiet
        engine.on_paid(paid("1", "ACTIVE", "SHOP", 1_000, 20 * day))
        engine.on_paid(paid("2", "Y", "ACTIVE", 60_000, 31 * day))
        engine.on_paid(paid("3", "Y", "QUIET", 60_000, 31 * day))
        self.assertEqual({a: c.reasons for a, c in engine.cases.by_account.items()},
                         {"QUIET": ["dormant account received a large payment"]})

    def test_a_trader_paid_by_many_strangers_is_left_alone(self):
        engine = Engine()
        engine.on_customer("TRADER", NOON - timedelta(days=900))
        for number in range(20):
            engine.on_paid(paid(str(number), f"X{number}", "TRADER", 15_000, number))
        self.assertEqual(engine.cases.by_account, {})

    def two_signs(self, engine):
        engine.on_customer("NEW", NOON - timedelta(days=10))
        self.event(engine, "NEW", "LOGIN", "PHONE")
        self.event(engine, "OTHER", "LOGIN", "PHONE")
        engine.on_paid(paid("1", "X", "NEW", 60_000))
        self.assertEqual(engine.cases.review_queue(), [])
        engine.on_report("1", NOON + timedelta(hours=2))

    def test_one_sign_is_watched_and_a_second_kind_goes_to_a_person(self):
        engine = Engine()
        self.two_signs(engine)
        [case] = engine.cases.review_queue()
        self.assertEqual((case.account, case.opened_at, case.review_at, case.received),
                         ("NEW", NOON, NOON + timedelta(hours=2), 60_000 * NAIRA))
        self.assertEqual(set(case.signs), {"NEW_ACCOUNT", "REPORT"})

    def pay_after_new_phone(self, engine, naira):
        """V, on a phone added minutes ago, sends most of their balance to a new beneficiary."""
        for account in ("V", "R"):
            engine.on_customer(account, NOON - timedelta(days=900))
        self.event(engine, "V", "DEVICE_REGISTERED", "NEW")
        self.event(engine, "V", "BENEFICIARY_ADDED", "NEW", "R")
        engine.on_paid(paid("1", "V", "R", naira, 5, device="NEW", balance=naira * NAIRA))

    def test_a_payment_unusual_for_its_sender_puts_the_receiver_on_watch(self):
        engine = Engine()
        self.pay_after_new_phone(engine, 90_000)
        self.assertEqual(set(engine.cases.by_account["R"].signs), {"RISKY_PAYER"})
        self.assertEqual(engine.cases.review_queue(), [])
        self.assertIn("sender had a warning sign in the last day",
                      engine.decide(paid("2", "R", "OUT", 5_000, 20)).reasons)

    def test_a_small_or_ordinary_payment_says_nothing_about_the_receiver(self):
        engine = Engine()
        self.pay_after_new_phone(engine, 5_000)
        engine.on_paid(paid("2", "R", "V", 60_000, 30))
        self.assertEqual(engine.cases.by_account, {})

    def test_nothing_is_known_about_a_sender_at_another_bank(self):
        engine = Engine()
        engine.on_customer("R", NOON - timedelta(days=900))
        engine.on_paid(paid("1", "EXT", "R", 90_000, balance=0))
        self.assertEqual(engine.cases.by_account, {})

    def test_two_reports_are_still_one_kind_of_sign(self):
        engine = Engine()
        for txn in ("1", "2"):
            engine.on_paid(paid(txn, "X", "M", 60_000))
            engine.on_report(txn, NOON)
        self.assertEqual(engine.cases.review_queue(), [])

    def test_the_review_queue_puts_the_most_money_first(self):
        cases = Engine().cases
        for account, received in (("A", 5), ("B", 9)):
            for kind in ("REPORT", "RING"):
                cases.add(account, NOON, kind, "", {kind}).received = received
        self.assertEqual([case.account for case in cases.review_queue()], ["B", "A"])

    def test_an_account_marked_honest_needs_new_evidence(self):
        engine = Engine()
        self.two_signs(engine)
        engine.cases.close("NEW", "honest")
        engine.on_report("1", NOON + timedelta(hours=3))
        self.assertEqual((engine.cases.review_queue(), engine.cases.by_account["NEW"].signs), ([], {}))
        engine.on_paid(paid("2", "Y", "NEW", 60_000, 300))
        engine.on_report("2", NOON + timedelta(hours=6))
        self.assertEqual([case.account for case in engine.cases.review_queue()], ["NEW"])

    def test_an_account_marked_mule_leaves_the_queue(self):
        engine = Engine()
        self.two_signs(engine)
        engine.cases.close("NEW", "mule")
        self.assertEqual(engine.cases.review_queue(), [])
        with self.assertRaises(ValueError):
            engine.cases.close("NEW", "maybe")


class ReplayTest(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.temp = tempfile.TemporaryDirectory()
        cls.folder = Path(cls.temp.name)
        write(*simulate(customers=200, days=20, rings=2, takeovers=12, scams=16, inflows=8, seed=5), cls.folder)
        shutil.rmtree(cls.folder / "answers")
        cls.full = cls.decisions(cls.folder)

    @classmethod
    def tearDownClass(cls):
        cls.temp.cleanup()

    @staticmethod
    def decisions(folder):
        return {p["txn"]: (d.action, d.score, d.reasons) for p, d in replay(folder, Engine())}

    def test_runs_without_the_answers_folder(self):
        self.assertGreater(sum(action in ("HOLD", "BLOCK") for action, _, _ in self.full.values()), 10)

    def test_decisions_never_depend_on_the_future(self):
        with tempfile.TemporaryDirectory() as name:
            for path in self.folder.glob("*.csv"):
                lines = path.read_text().splitlines(keepends=True)
                column = {"events.csv": 1, "transactions.csv": 1, "fraud_reports.csv": 0}.get(path.name)
                if column is not None:
                    lines = lines[:1] + [x for x in lines[1:] if x.split(",")[column] < "2026-01-14"]
                (Path(name) / path.name).write_text("".join(lines))
            early = self.decisions(name)
        self.assertGreater(len(early), 1_000)
        changed = {txn: (early[txn], self.full[txn]) for txn in early if early[txn] != self.full[txn]}
        self.assertEqual(changed, {})


if __name__ == "__main__":
    unittest.main()
