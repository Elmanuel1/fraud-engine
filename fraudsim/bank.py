"""The bank: accounts, balances, a time-ordered queue of actions, and the records they leave."""
import heapq
from collections import defaultdict
from dataclasses import dataclass, field
from datetime import datetime, timedelta

DAY = timedelta(days=1)


@dataclass
class Customer:
    id: str
    segment: str
    city: str
    opened_at: datetime
    opening_balance: int
    devices: list
    payees: list = field(default_factory=list)
    quiet_until: datetime | None = None  # a dormant account; the last day of the run means it never wakes
    born: datetime | None = None  # None when the bank does not know
    bvn: str = ""  # one per person, so accounts with the same one have the same owner
    graduated: bool = False  # finished studying, but the account is still a student account

    @property
    def account(self):
        return self.id.replace("CUS", "ACC")

    @property
    def lives_as(self):
        return "salaried" if self.graduated else self.segment


@dataclass
class Label:
    incident_id: str
    pattern: str
    role: str
    reported_at: datetime | None = None


class Bank:
    def __init__(self, rng, start, end, cap=None):
        self.rng, self.start, self.end = rng, start, end
        self.cap = cap  # the most a new phone or new account can send in its first day
        self._registered, self._sent = {}, defaultdict(list)
        self.customers, self.by_account, self.balances = [], {}, {}
        self.transactions, self.events, self.labels = [], [], []
        self._queue, self._seq = [], 0

    def add_customer(self, customer):
        self.customers.append(customer)
        self.by_account[customer.account] = customer
        self.balances[customer.account] = customer.opening_balance

    def at(self, when, action):
        self._seq += 1
        heapq.heappush(self._queue, (when, self._seq, action))

    def run(self):
        while self._queue:
            when, _, action = heapq.heappop(self._queue)
            if when >= self.end:
                break
            action(when)

    def event(self, when, customer, kind, device="", detail=""):
        self.events.append((when, customer.id, kind, device, detail))
        if kind == "DEVICE_REGISTERED":
            self._registered[customer.id, device] = when

    def register_device(self, when, customer, device):
        if device not in customer.devices:
            customer.devices.append(device)
            self.event(when, customer, "DEVICE_REGISTERED", device)

    def receive(self, when, source, customer, amount, label=None):
        """Money arriving from another bank."""
        return self._post(when, source, customer.account, amount, "TRANSFER", "INTERBANK", "", label)

    def lend(self, when, customer, amount):
        self._post(when, "EXT-LOAN", customer.account, amount, "LOAN", "INTERNAL", "", None)

    def capped_until(self, when, customer, channel, device):
        """When this account's first-day cap ends, or None if it is not capped."""
        if self.cap is None:
            return None
        started = [customer.opened_at]
        if channel == "APP" and (customer.id, device) in self._registered:
            started.append(self._registered[customer.id, device])
        ends = max(started) + DAY
        return ends if when < ends else None

    def _over_cap(self, when, customer, amount, channel, device):
        if not self.capped_until(when, customer, channel, device):
            return False
        return amount + sum(a for t, a in self._sent[customer.id] if t > when - DAY) > self.cap

    def pay(self, when, customer, dest, amount, kind="TRANSFER", channel="APP", device=None, label=None):
        """Money leaving a customer. Returns False when the balance does not cover it."""
        if channel != "APP":
            device = ""
        else:
            device = device or customer.devices[-1]
            self.event(when - timedelta(seconds=self.rng.randint(60, 240)), customer, "LOGIN", device)
        if kind == "TRANSFER" and dest not in customer.payees:
            customer.payees.append(dest)
            self.event(when - timedelta(seconds=self.rng.randint(10, 50)), customer,
                       "BENEFICIARY_ADDED", device, dest)
        allowed = not self._over_cap(when, customer, amount, channel, device)
        ok = self._post(when, customer.account, dest, amount, kind, channel, device, label, allowed)
        if ok and self.cap is not None:
            self._sent[customer.id].append((when, amount))
        return ok

    def _post(self, when, source, dest, amount, kind, channel, device, label, allowed=True):
        before = self.balances.get(source)
        ok = allowed and (before is None or before >= amount)
        if ok:
            if source in self.balances:
                self.balances[source] -= amount
            if dest in self.balances:
                self.balances[dest] += amount
        txn_id = f"TXN{len(self.transactions) + 1:08d}"
        self.transactions.append((txn_id, when, source, dest, amount, kind, channel, device,
                                  "SUCCESS" if ok else "DECLINED", "" if before is None else before))
        if label:
            self.labels.append((txn_id, label))
        return ok
