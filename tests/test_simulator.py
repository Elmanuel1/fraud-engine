import csv
import tempfile
import unittest
from collections import Counter, defaultdict
from pathlib import Path
from statistics import median

from fraudsim.genuine import SEGMENTS
from fraudsim.simulate import simulate, write

SMALL = dict(customers=400, days=40, rings=3, takeovers=15, scams=20, inflows=10)


def files(folder):
    return {p.name: p.read_text() for p in Path(folder).rglob("*.csv")}


class SimulatorTest(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.bank, cls.fraud = simulate(**SMALL, seed=7)
        cls.labels = dict(cls.bank.labels)
        cls.transactions = {t[0]: t for t in cls.bank.transactions}

    def test_same_seed_gives_same_files_and_another_seed_does_not(self):
        outputs = []
        for seed in (7, 7, 8):
            with tempfile.TemporaryDirectory() as folder:
                write(*simulate(**SMALL, seed=seed), folder)
                outputs.append(files(folder))
        self.assertEqual(outputs[0], outputs[1])
        self.assertNotEqual(outputs[0], outputs[2])

    def test_replaying_transactions_reproduces_every_balance(self):
        balances = {c.account: c.opening_balance for c in self.bank.customers}
        for _, _, source, dest, amount, _, _, _, status, before in self.bank.transactions:
            self.assertGreater(amount, 0)
            if source in balances:
                self.assertEqual(balances[source], before)
                self.assertEqual(status == "SUCCESS", before >= amount)
            if status == "SUCCESS":
                if source in balances:
                    balances[source] -= amount
                if dest in balances:
                    balances[dest] += amount
        self.assertEqual(balances, self.bank.balances)
        self.assertGreaterEqual(min(balances.values()), 0)

    def test_transactions_are_in_time_order_and_after_the_account_opened(self):
        times = [t[1] for t in self.bank.transactions]
        self.assertEqual(times, sorted(times))
        for _, when, source, *_ in self.bank.transactions:
            if source in self.bank.by_account:
                self.assertGreaterEqual(when, self.bank.by_account[source].opened_at)

    def test_every_pattern_is_present_and_labels_point_at_real_transactions(self):
        self.assertEqual({x.pattern for x in self.labels.values()},
                         {"ACCOUNT_TAKEOVER", "SCAM_PAYMENT", "MULE_NETWORK"})
        self.assertLessEqual(set(self.labels), set(self.transactions))

    def test_victims_pay_mules(self):
        mules = {m.account for r in self.fraud.rings for m in r.mules}
        for txn, label in self.labels.items():
            _, _, source, dest, *_ = self.transactions[txn]
            if label.role in ("VICTIM_PAYMENT", "MULE_INFLOW"):
                self.assertIn(dest, mules)
                self.assertNotIn(source, mules)
            else:
                self.assertIn(source, mules)

    def test_scams_use_the_victims_own_phone(self):
        for txn, label in self.labels.items():
            if label.pattern == "SCAM_PAYMENT" and label.role == "VICTIM_PAYMENT":
                _, _, source, _, _, _, _, device, *_ = self.transactions[txn]
                self.assertIn(device, self.bank.by_account[source].devices)

    def test_app_takeovers_come_from_a_newly_registered_phone(self):
        registered = {(c, d) for _, c, kind, d, _ in self.bank.events if kind == "DEVICE_REGISTERED"}
        for txn, label in self.labels.items():
            if label.pattern == "ACCOUNT_TAKEOVER" and label.role == "VICTIM_PAYMENT":
                _, _, source, _, _, _, channel, device, *_ = self.transactions[txn]
                if channel == "APP":
                    self.assertIn((self.bank.by_account[source].id, device), registered)

    def test_genuine_customers_also_look_suspicious(self):
        senders = defaultdict(set)
        for _, _, source, dest, *_ in self.bank.transactions:
            senders[dest].add(source)
        mules = {m.id for r in self.fraud.rings for m in r.mules}
        victims = {self.bank.by_account[self.transactions[t][2]].id for t, x in self.labels.items()
                   if x.role == "VICTIM_PAYMENT"}
        honest = [c for c in self.bank.customers if c.id not in mules]
        self.assertGreater(sum(len(senders[c.account]) > 20 for c in honest), 10)
        new_phones = Counter(c for _, c, kind, *_ in self.bank.events if kind == "DEVICE_REGISTERED")
        self.assertGreater(len(set(new_phones) - mules - victims), 10)

    def test_dormant_accounts_stay_quiet_until_they_wake_and_both_honest_and_mule_accounts_do(self):
        first = {}
        for _, when, source, dest, *_ in self.bank.transactions:
            for account in (source, dest):
                first.setdefault(account, when)
        mules = {m.id for r in self.fraud.rings for m in r.mules}
        dormant = [c for c in self.bank.customers if c.quiet_until]
        for customer in dormant:
            self.assertGreaterEqual(first.get(customer.account, self.bank.end), customer.quiet_until)
        woken = [c.id in mules for c in dormant if c.quiet_until < self.bank.end]
        self.assertGreater(woken.count(True), 0)
        self.assertGreater(woken.count(False), woken.count(True))

    def test_honest_customers_also_empty_their_accounts_to_other_customers(self):
        large = [t for t in self.bank.transactions if t[5] == "TRANSFER" and t[8] == "SUCCESS" and t[0] not in self.labels
                 and t[2] in self.bank.by_account and t[3] in self.bank.by_account and t[4] > 0.4 * t[9] and t[4] > 2_000_000]
        self.assertGreater(len(large), 10)

    def test_graduates_keep_student_accounts_and_some_are_honest_and_some_are_mules(self):
        bank, fraud = simulate(customers=600, days=20, seed=5, rings=6, graduates=0.4)
        graduates = [c for c in bank.customers if c.graduated]
        self.assertGreater(len(graduates), 20)
        for customer in bank.customers:
            if customer.segment == "student" and customer.born:
                age, opened = ((day - customer.born).days / 365.25 for day in (bank.start, customer.opened_at))
                self.assertGreaterEqual(opened, 15.9)
                self.assertEqual(age > 25.5, customer.graduated)
        self.assertEqual({c.segment for c in graduates}, {"student"})
        mules = [c.id in fraud.mules for c in graduates]
        self.assertGreater(mules.count(True), 0)
        self.assertGreater(mules.count(False), mules.count(True))

    def test_nobody_has_graduated_unless_asked_and_some_birth_dates_are_unknown(self):
        self.assertFalse(any(c.graduated for c in self.bank.customers))
        unknown = sum(c.born is None for c in self.bank.customers)
        self.assertTrue(0 < unknown < len(self.bank.customers) / 4)

    def test_typical_balances_stay_near_where_they_started(self):
        bank, _ = simulate(customers=600, days=90, seed=3)
        for segment in SEGMENTS:
            group = [c for c in bank.customers if c.segment == segment]
            before = median(c.opening_balance for c in group)
            after = median(bank.balances[c.account] for c in group)
            self.assertTrue(before / 5 < after < before * 5, f"{segment}: {before} -> {after}")

    def test_answers_stay_out_of_the_bank_files(self):
        with tempfile.TemporaryDirectory() as folder:
            write(self.bank, self.fraud, folder)
            for path in Path(folder).glob("*.csv"):
                with open(path) as handle:
                    header = next(csv.reader(handle))
                self.assertFalse({"pattern", "incident_id", "ring_id", "role"} & set(header))
                self.assertNotIn("RING0", path.read_text())


if __name__ == "__main__":
    unittest.main()
