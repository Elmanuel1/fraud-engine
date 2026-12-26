import unittest
from collections import Counter, defaultdict
from datetime import timedelta

from fraudsim.simulate import FIRST_DAY_CAP, simulate

DAY = timedelta(days=1)


class Rules2026Test(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.bank, cls.fraud = simulate(customers=800, days=50, rings=8, takeovers=30, scams=20, inflows=10, seed=7,
                                       graduates=0.3, rules_2026=True)
        cls.labels = dict(cls.bank.labels)
        cls.payments = {t[0]: t for t in cls.bank.transactions}
        cls.victims = {cls.bank.by_account[cls.payments[t][2]].id for t, x in cls.labels.items()
                       if x.role == "VICTIM_PAYMENT" and cls.payments[t][2] in cls.bank.by_account}

    def events(self, kind):
        return [(when, customer, device) for when, customer, k, device, _ in self.bank.events if k == kind]

    def test_new_phones_and_new_accounts_never_send_more_than_the_cap_in_their_first_day(self):
        added = {(c, d): when for when, c, d in self.events("DEVICE_REGISTERED")}
        accounts, phones = Counter(), Counter()
        for _, when, source, _, amount, _, channel, device, status, _ in self.bank.transactions:
            customer = self.bank.by_account.get(source)
            if not customer or status != "SUCCESS":
                continue
            if when - customer.opened_at < DAY:
                accounts[customer.id] += amount
            started = added.get((customer.id, device))
            if channel == "APP" and started and when - started < DAY:
                phones[customer.id, device] += amount
        self.assertGreater(len(phones), 10)
        self.assertLessEqual(max((accounts + phones).values()), FIRST_DAY_CAP)

    def test_without_the_option_there_is_no_cap_and_no_new_kind_of_event(self):
        bank, _ = simulate(customers=300, days=30, seed=7)
        self.assertIsNone(bank.cap)
        self.assertFalse({"SIM_SWAPPED", "LIMIT_RAISED"} & {kind for _, _, kind, *_ in bank.events})
        self.assertNotIn("LOAN", {t[5] for t in bank.transactions})

    def test_honest_customers_also_swap_sims_raise_limits_and_borrow(self):
        guilty = self.fraud.mules | self.victims
        for kind in ("SIM_SWAPPED", "LIMIT_RAISED"):
            self.assertGreater(len({c for _, c, _ in self.events(kind)} - guilty), 10, kind)
        borrowers = {self.bank.by_account[t[3]].id for t in self.bank.transactions if t[5] == "LOAN"}
        self.assertGreater(len(borrowers - guilty), 10)

    def test_some_takeovers_use_the_victims_own_phone(self):
        added = {(c, d) for _, c, d in self.events("DEVICE_REGISTERED")}
        kinds = Counter()
        for txn, label in self.labels.items():
            if label.pattern == "ACCOUNT_TAKEOVER" and label.role == "VICTIM_PAYMENT":
                _, _, source, _, _, _, channel, device, *_ = self.payments[txn]
                victim = self.bank.by_account[source]
                kinds["ussd" if channel == "USSD" else "new" if (victim.id, device) in added else "own"] += 1
        self.assertEqual(set(kinds), {"ussd", "new", "own"})

    def test_people_who_own_several_accounts_are_both_honest_and_mules(self):
        owners = defaultdict(list)
        for customer in self.bank.customers:
            owners[customer.bvn].append(customer)
        many = [held for held in owners.values() if len(held) >= 4]
        self.assertTrue(any(c.id in self.fraud.mules for held in many for c in held))
        self.assertGreater(sum(len(held) == 2 for held in owners.values()), 10)
        for held in owners.values():
            self.assertEqual(len({c.born for c in held}), 1)


if __name__ == "__main__":
    unittest.main()
