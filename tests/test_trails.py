import unittest
from datetime import datetime, timedelta

from fraudengine.settings import default_settings, with_changes
from fraudengine.trails import Trails

NOON = datetime(2026, 8, 1, 12)
OUT, IN = "receiver sent to flagged, share in 3 steps", "receiver received from flagged, share in 3 steps"


def trails(payments, flagged=("BAD",), settings=None):
    result = Trails(lambda account: 1.0 if account in flagged else 0.0, settings or default_settings())
    for source, dest, naira, hours in payments:
        result.on_paid({"at": NOON + timedelta(hours=hours), "source": source, "dest": dest, "amount": naira * 100})
    return result


def facts(result, account, hours=1):
    return result.describe(account, NOON + timedelta(hours=hours), "receiver")


class TrailsTest(unittest.TestCase):
    def test_each_further_step_counts_half_as_much(self):
        chain = trails([("C", "BAD", 10, 0), ("B", "C", 10, 0), ("A", "B", 10, 0), ("Z", "A", 10, 0)])
        self.assertEqual([facts(chain, account)[OUT] for account in "CBAZ"], [1, 0.5, 0.25, 0])

    def test_only_the_share_of_money_that_went_there_counts(self):
        self.assertEqual(facts(trails([("A", "BAD", 25, 0), ("A", "SHOP", 75, 0)]), "A")[OUT], 0.25)

    def test_money_that_came_from_a_flagged_account(self):
        self.assertEqual(facts(trails([("BAD", "B", 10, 0), ("B", "A", 10, 0)]), "A")[IN], 0.5)

    def test_payments_going_round_in_a_circle_end(self):
        self.assertEqual(facts(trails([("A", "B", 10, 0), ("B", "A", 10, 0)]), "A")[OUT], 0)

    def test_old_payments_are_forgotten(self):
        self.assertEqual(facts(trails([("A", "BAD", 10, 0)]), "A", hours=15 * 24)[OUT], 0)

    def test_only_the_latest_payments_are_looked_at(self):
        few = with_changes({"payment_history": {"most_payments": 2}})
        paid = trails([(payer, "M", 100, 0) for payer in ("P1", "P2", "P3")], settings=few)
        self.assertEqual(facts(paid, "M")["receiver new payers in 3 days"], 2)

    def test_many_new_payers_then_the_money_leaves_in_similar_amounts(self):
        paid = trails([("P1", "M", 100, 0), ("P2", "M", 100, 0.5), ("M", "X", 95, 1), ("M", "Y", 100, 1.5)])
        pattern = facts(paid, "M", hours=2)
        self.assertEqual((pattern["receiver new payers in 3 days"], pattern["receiver payments out of similar size"]), (2, 2))
        self.assertEqual((pattern["receiver places money went"], pattern["receiver money gone in 3 hours"]), (2, 0.975))

    def test_money_that_left_is_matched_with_only_one_payment_that_arrived(self):
        for out, share in (([(100, 1)], 0.5), ([(150, 1)], 0.75), ([(100, 1), (100, 2)], 1), ([(100, 1), (100, 4)], 0.5), ([(300, 1)], 1)):
            paid = trails([("P1", "M", 100, 0), ("P2", "M", 100, 0.5)] + [("M", "X", naira, hours) for naira, hours in out])
            self.assertEqual(facts(paid, "M", hours=5)["receiver money gone in 3 hours"], share, out)


if __name__ == "__main__":
    unittest.main()
