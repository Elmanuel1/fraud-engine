import tempfile
import unittest
from datetime import datetime, timedelta
from pathlib import Path

from fraudengine.engine import Decision, Engine
from fraudengine.history import History
from fraudengine.learning import LearningEngine
from fraudengine.learning import combine as combine_with
from fraudengine.model import load_model
from fraudengine.replay import replay
from fraudengine.settings import default_settings, with_changes
from fraudengine.train import examples, learn
from fraudsim.__main__ import main as simulate

NOON = datetime(2026, 8, 1, 12)


def paid(source, dest, naira, hours=0, device="D"):
    return {"at": NOON + timedelta(hours=hours), "source": source, "dest": dest, "amount": naira * 100,
            "kind": "TRANSFER", "device": device, "balance": 100_000_00}


def combine(decision, probability, in_review=True):
    return combine_with(decision, probability, default_settings(), in_review)


class HistoryTest(unittest.TestCase):
    def test_counts_only_what_happened_before_inside_each_window(self):
        history = History(default_settings())
        for payment in (paid("A", "B", 1_000), paid("A", "C", 1_000, 22), paid("X", "A", 1_000, 22)):
            history.on_paid(payment)
        facts = history.describe(paid("A", "B", 4_000, 25))
        self.assertEqual([facts[f"sender sent in {window}, count"] for window in ("1 hour", "1 day")], [0, 1])
        self.assertEqual(facts["sender payments in 7 days"], 2)
        self.assertEqual(facts["sender received in 1 day, others"], 1)
        self.assertEqual((facts["times usual amount"], facts["times paid this receiver"]), (4, 1))

    def test_an_account_never_seen_before(self):
        facts = History(default_settings()).describe(paid("A", "B", 1_000))
        self.assertEqual((facts["times usual amount"], facts["sender days since last payment"]), (1, 30))

    def test_the_hour_is_the_one_on_the_customers_clock(self):
        for zone, hour in (("Africa/Lagos", 13), ("UTC", 12), ("Asia/Tokyo", 21)):
            facts = History(with_changes({"country": {"time_zone": zone}})).describe(paid("A", "B", 1_000))
            self.assertEqual(facts["hour of day"], hour)

    def test_only_the_latest_payments_are_counted(self):
        history = History(with_changes({"payment_history": {"most_payments": 2}}))
        for number in range(3):
            history.on_paid(paid("A", "B", 1_000, number / 10))
        facts = history.describe(paid("A", "B", 1_000, 0.5))
        self.assertEqual((facts["sender payments in 7 days"], facts["times paid this receiver"]), (2, 3))

    def test_money_that_arrived_is_kept_for_as_long_as_the_longest_window(self):
        history = History(with_changes({"passing_on": {"within_hours": 240}}))
        history.on_paid(paid("X", "A", 1_000))
        history.on_paid(paid("A", "B", 1_000))
        facts = history.describe(paid("A", "B", 1_000, 8 * 24))
        self.assertGreater(facts["sender received in 10 days"], 0)
        self.assertEqual(facts["sender payments in 7 days"], 0)


class CombineTest(unittest.TestCase):
    def test_a_sure_model_stops_a_payment_the_rules_missed(self):
        decision = combine(Decision("ALLOW", 20, ["r"]), 0.8)
        self.assertEqual((decision.action, decision.score, decision.fraud_type), ("HOLD", 60, "UNUSUAL"))
        self.assertIn("80%", decision.reasons[0])

    def test_a_doubtful_model_turns_a_stop_into_a_request_for_proof(self):
        decision = combine(Decision("BLOCK", 95, ["r"], "SCAM"), 0.2)
        self.assertEqual((decision.action, decision.score, decision.fraud_type), ("VERIFY", 59, "SCAM"))

    def test_a_refusal_the_model_doubts_is_paused_when_nobody_is_looking(self):
        decision = combine(Decision("BLOCK", 95, ["r"], "SCAM"), 0.2, in_review=False)
        self.assertEqual((decision.action, decision.score, decision.fraud_type, decision.warn), ("HOLD", 89, "SCAM", False))
        self.assertIn("20%", decision.reasons[-1])

    def test_a_pause_the_model_doubts_is_a_request_for_proof_even_when_nobody_is_looking(self):
        self.assertEqual(combine(Decision("HOLD", 70, ["r"]), 0.2, in_review=False).action, "VERIFY")

    def test_a_refusal_the_model_agrees_with_stays_a_refusal(self):
        self.assertEqual(combine(Decision("BLOCK", 95, ["r"]), 0.4, in_review=False).action, "BLOCK")

    def test_otherwise_the_rules_decide(self):
        for decision, probability in ((Decision("HOLD", 70, []), 0.5), (Decision("BLOCK", 95, []), 0.9),
                                      (Decision("VERIFY", 40, []), 0.1), (Decision("ALLOW", 0, []), 0.1)):
            self.assertIs(combine(decision, probability), decision)

    def test_an_unsure_model_warns_the_customer_but_changes_nothing_else(self):
        for before in (Decision("ALLOW", 0, []), Decision("VERIFY", 40, ["r"], "SCAM")):
            after = combine(before, 0.3)
            self.assertTrue(after.warn)
            self.assertEqual((after.action, after.score, after.reasons), (before.action, before.score, before.reasons))

    def test_a_stop_turned_into_a_request_for_proof_warns_only_when_unsure(self):
        self.assertEqual([combine(Decision("BLOCK", 95, []), p).warn for p in (0.05, 0.3)], [False, True])

    def test_a_stopped_payment_carries_no_warning(self):
        self.assertFalse(combine(Decision("ALLOW", 0, []), 0.9).warn or combine(Decision("HOLD", 70, []), 0.5).warn)


class FixedModel:
    def __init__(self, probability):
        self.probability = lambda facts: probability

    def check(self, settings):
        pass


class DoubtedRefusalTest(unittest.TestCase):
    """The rules refuse, the model says 10%."""

    def decide(self, engine):
        engine._judge = lambda evidence: Decision("BLOCK", 95, ["r"], "MULE")
        return engine.decide({**paid("A", "B", 50_000), "txn": "T1"})

    def in_review(self, account):
        engine = LearningEngine(FixedModel(0.1))
        engine.cases.add(account, NOON, "REPORT", "reported", {"t"})
        engine.cases.add(account, NOON, "RING", "in a ring", {"X"})
        return engine, engine.cases.by_account[account]

    def test_it_is_paused_when_neither_account_is_in_review(self):
        engine = LearningEngine(FixedModel(0.1))
        engine.cases.add("A", NOON, "DORMANT", "was dormant", {"t"})  # only watched
        self.assertEqual(self.decide(engine).action, "HOLD")
        self.assertEqual(engine.cases.by_account["A"].to_check, [])

    def test_it_is_shown_in_the_review_of_either_account(self):
        for account in ("A", "B"):
            engine, case = self.in_review(account)
            self.assertEqual([self.decide(engine).action, self.decide(engine).action], ["VERIFY", "VERIFY"])
            self.assertEqual(case.to_check, ["T1"])

    def test_a_closed_review_does_not_count(self):
        for verdict in ("mule", "honest"):
            engine, case = self.in_review("A")
            self.decide(engine)
            engine.cases.close("A", verdict)
            self.assertEqual((self.decide(engine).action, case.to_check), ("HOLD", []))

    def test_a_refusal_the_model_agrees_with_is_not_shown(self):
        engine, case = self.in_review("A")
        engine._model = FixedModel(0.8)
        self.assertEqual((self.decide(engine).action, case.to_check), ("BLOCK", []))


class LearningTest(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        import contextlib
        import io
        import sys
        from unittest import mock
        cls.folder = tempfile.TemporaryDirectory()
        cls.bank = Path(cls.folder.name) / "bank"
        arguments = ["fraudsim", "--out", str(cls.bank), "--customers", "200", "--days", "20", "--rings", "1",
                     "--takeovers", "5", "--scams", "5", "--inflows", "5"]
        with mock.patch.object(sys, "argv", arguments), contextlib.redirect_stdout(io.StringIO()):
            simulate()
        cls.rows = examples(cls.bank)
        cls.model = learn(cls.rows)

    @classmethod
    def tearDownClass(cls):
        cls.folder.cleanup()

    def test_without_a_model_every_decision_is_the_normal_engines(self):
        plain, learning = ([d for _, d in replay(self.bank, engine)] for engine in (Engine(), LearningEngine()))
        self.assertEqual(plain, learning)

    def test_fraud_scores_higher_than_honest_payments(self):
        fraud = [self.model.probability(facts) for facts, answer in self.rows if answer]
        honest = [self.model.probability(facts) for facts, answer in self.rows[-200:] if not answer]
        self.assertGreater(min(fraud) + sum(fraud) / len(fraud), 2 * sum(honest) / len(honest))

    def test_a_saved_model_gives_the_same_answers(self):
        path = Path(self.folder.name) / "model.json"
        self.model.save(path)
        saved = load_model(path)
        self.assertEqual((saved.names, saved.learned_with), (self.model.names, self.model.learned_with))
        self.assertEqual([saved.probability(facts) for facts, _ in self.rows], [self.model.probability(facts) for facts, _ in self.rows])


if __name__ == "__main__":
    unittest.main()
