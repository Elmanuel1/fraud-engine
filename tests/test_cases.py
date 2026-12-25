import unittest
from datetime import datetime, timedelta

from fraudengine.engine import Engine

NOON = datetime(2026, 8, 1, 12)


def paid(txn, dest, naira, hours=0, source="X"):
    return {"txn": txn, "at": NOON + timedelta(hours=hours), "source": source, "dest": dest, "amount": naira * 100,
            "kind": "TRANSFER", "device": "", "balance": 1_000_000_00}


class ReceivedTest(unittest.TestCase):
    """How much money a case shows to the person who reviews it."""

    def setUp(self):
        self.engine = Engine()
        self.engine.on_customer("OURS", NOON - timedelta(days=2))

    def report(self, txn, hours):
        self.engine.on_report(txn, NOON + timedelta(hours=hours))

    def received(self, account):
        return self.engine.cases.by_account[account].received // 100

    def test_a_payment_reported_at_the_moment_it_was_made_counts(self):
        self.engine.on_paid(paid("1", "OURS", 5_000))
        self.report("1", 0)
        self.assertEqual(self.received("OURS"), 5_000)

    def test_a_payment_that_gave_a_sign_and_is_reported_later_counts_once(self):
        self.engine.on_paid(paid("1", "OURS", 1_500_000))
        self.assertEqual(self.received("OURS"), 1_500_000)
        self.report("1", 1)
        self.assertEqual((self.received("OURS"), self.engine.graph.reports["OURS"]), (1_500_000, 1))

    def test_a_second_report_of_a_payment_changes_nothing(self):
        for txn in ("1", "2"):
            self.engine.on_paid(paid(txn, "OURS", 5_000))
        for hours in (1, 2):
            self.report("1", hours)
        self.assertEqual((self.received("OURS"), self.engine.graph.reports["OURS"]), (5_000, 1))
        self.report("2", 3)
        self.assertEqual((self.received("OURS"), self.engine.graph.reports["OURS"]), (10_000, 2))

    def test_an_account_at_another_bank_is_counted_like_our_own(self):
        for account in ("OURS", "ELSEWHERE"):
            self.engine.on_paid(paid("1" + account, account, 50_000))
            self.engine.on_paid(paid("2" + account, account, 7))
            self.report("1" + account, 1)
            self.engine.on_paid(paid("3" + account, account, 100_000, 2))
            self.report("3" + account, 3)
            self.assertEqual(self.received(account), 150_000)


if __name__ == "__main__":
    unittest.main()
