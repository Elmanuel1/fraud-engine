import random
import unittest
from datetime import datetime, timedelta
from types import SimpleNamespace

from fraudsim.bank import Bank, Customer, Label
from fraudsim.fraud2026 import LARGE, Fraud2026
from fraudsim.simulate import fraud_reports, simulate

NOON = datetime(2026, 8, 1, 12)
HOUR = timedelta(hours=1)


def bank_with(opened_days_ago=900, cap=20_000, balance=100_000_000):
    bank = Bank(random.Random(1), NOON, NOON + timedelta(days=30), cap)
    customer = Customer("CUS1", "student", "Lagos", NOON - timedelta(days=opened_days_ago), balance, ["OLD"])
    bank.add_customer(customer)
    return bank, customer


class FirstDayCapTest(unittest.TestCase):
    def test_what_was_sent_before_a_new_phone_does_not_count_against_it(self):
        bank, customer = bank_with()
        self.assertTrue(bank.pay(NOON, customer, "X", 30_000))
        bank.register_device(NOON + HOUR, customer, "NEW")
        self.assertTrue(bank.pay(NOON + 2 * HOUR, customer, "X", 1_000))
        self.assertFalse(bank.pay(NOON + 3 * HOUR, customer, "X", 19_500))
        self.assertTrue(bank.pay(NOON + 26 * HOUR, customer, "X", 30_000))

    def test_a_new_account_keeps_its_own_cap_when_the_phone_changes(self):
        bank, customer = bank_with(opened_days_ago=0)
        self.assertTrue(bank.pay(NOON + HOUR, customer, "X", 15_000))
        bank.register_device(NOON + 2 * HOUR, customer, "NEW")
        self.assertFalse(bank.pay(NOON + 3 * HOUR, customer, "X", 6_000))
        self.assertTrue(bank.pay(NOON + 3 * HOUR, customer, "X", 5_000))


class OnePhoneTest(unittest.TestCase):
    def test_the_app_works_only_on_the_phone_registered_last(self):
        bank, customer = bank_with()
        bank.event(NOON, customer, "DEVICE_REGISTERED", "THIEF")
        self.assertFalse(bank.pay(NOON + 30 * HOUR, customer, "X", 1_000))
        self.assertTrue(bank.pay(NOON + 30 * HOUR, customer, "X", 1_000, device="THIEF"))
        self.assertTrue(bank.pay(NOON + 30 * HOUR, customer, "X", 1_000, channel="USSD"))

    def test_without_the_2026_rules_every_phone_works(self):
        bank, customer = bank_with(cap=None)
        bank.event(NOON, customer, "DEVICE_REGISTERED", "THIEF")
        self.assertTrue(bank.pay(NOON + HOUR, customer, "X", 1_000))


class FraudTest(unittest.TestCase):
    def fraud(self, bank, mule):
        fraud = Fraud2026.__new__(Fraud2026)
        fraud.bank, fraud.rng, fraud.genuine = bank, bank.rng, SimpleNamespace()
        return fraud, SimpleNamespace(mules=[mule], device="RING", cash_points=["Y"])

    def test_an_emptied_account_gives_no_payments_of_nothing(self):
        bank, victim = bank_with(balance=0)
        fraud, ring = self.fraud(bank, victim)
        fraud._drain(NOON, victim, ring, Label("I", "ACCOUNT_TAKEOVER", "VICTIM_PAYMENT"), 3, (0.7, 0.9), "APP", None)
        bank.run()
        self.assertEqual(bank.transactions, [])

    def test_a_large_amount_is_passed_on_whole_in_parts_that_are_not_too_large(self):
        for amount in (LARGE + 1, 10 * LARGE, 10 * LARGE + 7):
            bank, mule = bank_with()
            fraud, ring = self.fraud(bank, mule)
            parts = []
            fraud._forward_later = lambda when, ring, mule, part, label, hops: parts.append(part)
            fraud._forward(NOON, ring, mule, amount, None, 0)
            self.assertEqual(sum(parts), amount)
            self.assertLessEqual(max(parts), LARGE)


class ReportTest(unittest.TestCase):
    def test_every_report_comes_after_its_payment(self):
        for rules_2026 in (False, True):
            bank, _ = simulate(customers=300, days=40, seed=3, rings=6, takeovers=20, scams=20, inflows=20, rules_2026=rules_2026)
            paid_at = {t[0]: t[1].replace(microsecond=0) for t in bank.transactions}
            reports = fraud_reports(bank)
            self.assertGreater(len(reports), 20)
            self.assertTrue(all(when.replace(microsecond=0) > paid_at[txn] for when, txn in reports))


if __name__ == "__main__":
    unittest.main()
