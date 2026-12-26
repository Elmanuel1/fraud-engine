import tempfile
import unittest
from datetime import datetime, timedelta
from pathlib import Path

from fraudengine.engine import Engine
from fraudengine.learning import LearningEngine
from fraudengine.replay import replay
from fraudsim.simulate import simulate, write

NOON = datetime(2026, 8, 1, 12)


def paid(txn, source, dest, minutes=0):
    return {"txn": txn, "at": NOON + timedelta(minutes=minutes), "source": source, "dest": dest, "amount": 5_000_000,
            "kind": "TRANSFER", "device": "", "balance": 100_000_000, "outgoing": True}


class EngineTest(unittest.TestCase):
    def setUp(self):
        self.engine = Engine()
        for account, owner in (("A", "1"), ("BAD", "2"), ("BAD2", "2")):
            self.engine.on_customer(account, NOON - timedelta(days=900), owner=owner)

    def test_a_listed_receiver_raises_the_score_but_does_not_stop_the_payment_alone(self):
        self.assertEqual(self.engine.decide(paid("1", "A", "BAD")).action, "ALLOW")
        self.engine.on_watchlist("BAD", NOON)
        decision = self.engine.decide(paid("2", "A", "BAD"))
        self.assertEqual((decision.action, decision.score), ("VERIFY", 55))
        self.assertEqual(decision.reasons, ["receiver is on the national fraud watchlist"])

    def test_works_for_an_account_at_another_bank(self):
        self.engine.on_watchlist("EXT-1", NOON)
        self.assertEqual(self.engine.decide(paid("1", "A", "EXT-1")).score, 55)

    def test_another_account_of_the_same_owner_is_suspicious(self):
        self.engine.on_watchlist("BAD", NOON)
        self.assertEqual(self.engine.decide(paid("1", "A", "BAD2")).score, 30)

    def test_the_learned_model_can_read_it(self):
        engine = LearningEngine()
        engine.on_customer("A", NOON - timedelta(days=900))
        engine.on_watchlist("EXT-1", NOON)
        engine.decide(paid("1", "A", "EXT-1"))
        self.assertEqual([engine.last_facts[f"{side} on watchlist"] for side in ("sender", "receiver")], [0, 1])

    def test_it_is_one_sign_so_it_is_watched_and_a_report_sends_it_to_a_person(self):
        self.engine.on_watchlist("BAD", NOON)
        self.engine.on_watchlist("BAD", NOON)
        self.assertEqual(self.engine.cases.review_queue(), [])
        self.engine.on_paid(paid("1", "A", "BAD"))
        self.engine.on_report("1", NOON + timedelta(hours=1))
        self.assertEqual([case.account for case in self.engine.cases.review_queue()], ["BAD"])


class FilesTest(unittest.TestCase):
    def test_the_list_is_optional_and_changes_no_other_file(self):
        with tempfile.TemporaryDirectory() as folder:
            plain, listed = Path(folder) / "plain", Path(folder) / "listed"
            options = dict(customers=200, days=20, seed=3, rings=2, takeovers=8, scams=8, inflows=6)
            write(*simulate(**options), plain)
            write(*simulate(**options), listed, 0.5, 3)
            self.assertFalse((plain / "watchlist.csv").exists())
            for name in ("customers.csv", "events.csv", "transactions.csv", "fraud_reports.csv"):
                self.assertEqual((plain / name).read_bytes(), (listed / name).read_bytes())
            rows = (listed / "watchlist.csv").read_text().splitlines()[1:]
            self.assertTrue(rows)
            engine = Engine()
            list(replay(listed, engine))
            self.assertEqual(engine.graph.listed, {row.split(",")[1] for row in rows})


if __name__ == "__main__":
    unittest.main()
