import unittest
from datetime import datetime, timedelta

from fraudengine.chains import Chains
from fraudengine.settings import default_settings

NOON = datetime(2026, 8, 1, 12)
SENDER, RECEIVER = "sender longest chain in 3 days", "receiver longest chain in 3 days"


def paid(source, dest, naira, hours=0):
    return {"at": NOON + timedelta(hours=hours), "source": source, "dest": dest, "amount": naira * 100}


def after(*payments):
    chains = Chains(default_settings())
    for payment in payments:
        chains.on_paid(payment)
    return chains


class ChainsTest(unittest.TestCase):
    def length(self, arrived, naira, hours=1):
        return after(paid("Ada", "Bola", arrived)).describe(paid("Bola", "Chidi", naira, hours))["chain length"]

    def test_money_that_moves_on_makes_a_longer_chain(self):
        facts = after(paid("Ada", "Bola", 100), paid("Bola", "Chidi", 95, 1)).describe(paid("Chidi", "Bola", 90, 2))
        self.assertEqual((facts["chain length"], facts[SENDER], facts[RECEIVER]), (3, 2, 1))

    def test_nothing_arrived(self):
        facts = after().describe(paid("Ada", "Bola", 100))
        self.assertEqual((facts["chain length"], facts[SENDER], facts[RECEIVER]), (1, 0, 0))

    def test_every_limit_is_inclusive(self):
        self.assertEqual([self.length(100, naira) for naira in (49, 50, 105, 106)], [1, 2, 2, 1])
        self.assertEqual([self.length(100, 100, hours) for hours in (72, 72.01)], [2, 1])

    def test_only_the_latest_200_payments_that_arrived_are_looked_at(self):
        def later(number):
            return [paid("Dayo", "Bola", 1, 1)] * number
        for number, length in ((199, 2), (200, 1)):
            facts = after(paid("Ada", "Bola", 100), *later(number)).describe(paid("Bola", "Chidi", 100, 2))
            self.assertEqual(facts["chain length"], length)


if __name__ == "__main__":
    unittest.main()
