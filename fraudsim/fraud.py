"""Three fraud patterns: account takeover, scam payments, and the mule rings that move the money."""
from dataclasses import dataclass
from datetime import timedelta

from .bank import Label
from .genuine import NAIRA

MIN_TARGET = 20_000 * NAIRA
SOLD_AFTER_GRADUATING = 0.5  # a guess: how often a rented student account belongs to a graduate


@dataclass
class Ring:
    id: str
    mules: list
    device: str
    cash_points: list


class Fraud:
    def __init__(self, bank, genuine):
        self.bank, self.genuine, self.rng = bank, genuine, bank.rng
        self.rings, self.mules, self._incidents = [], set(), 0
        self.missed = 0

    def plan(self, rings, takeovers, scams, inflows):
        self.targets = list(self.bank.customers)
        for number in range(rings):
            self._recruit(f"RING{number + 1:03d}")
        last_day = self.genuine.days - 1
        for count, action in ((takeovers, self._takeover), (scams, self._scam), (inflows, self._inflow)):
            for _ in range(count):
                day = self.rng.randint(min(7, last_day), last_day)
                self.bank.at(self.genuine.moment(day), action)

    def _recruit(self, ring_id):
        """Some mules open fresh accounts, some rent out the one they use, and some sell one they no longer use."""
        ring = Ring(ring_id, [], self.genuine.new_device(), [self.genuine.external() for _ in range(3)])
        for _ in range(self.rng.randint(4, 9)):
            if self.rng.random() < 0.6:
                opened = self.bank.start - timedelta(days=self.rng.randint(-5, 60))
                mule = self.genuine.new_customer(self.rng.choice(["student", "salaried"]), opened)
                mule.payees.extend(self.genuine.external() for _ in range(3))
                self.genuine.plan(mule)
            else:
                mule = self._existing(dormant=self.rng.random() < 0.5)
            if self.rng.random() < 0.5:  # half are run from the ring's phone
                joined = max(mule.quiet_until or mule.opened_at, self.bank.start) + timedelta(hours=self.rng.uniform(1, 150))
                self.bank.at(joined, lambda t, m=mule: self.bank.register_device(t, m, ring.device))
            ring.mules.append(mule)
            self.mules.add(mule.id)
        self.rings.append(ring)

    def _existing(self, dormant):
        free = [c for c in self.targets if c.id not in self.mules and c.opened_at < self.bank.start]
        unused = [c for c in free if c.quiet_until == self.bank.end]
        if dormant and unused:
            mule = self.rng.choice(unused)
            mule.quiet_until = self.genuine.wake_date()
            return mule
        students = [c for c in free if c.segment == "student" and not c.quiet_until]
        graduates = [c for c in students if c.graduated]
        if graduates and self.rng.random() < SOLD_AFTER_GRADUATING:
            return self.rng.choice(graduates)
        return self.rng.choice(students)

    def _target(self, when):
        for _ in range(200):
            customer = self.rng.choice(self.targets)
            if (customer.id not in self.mules and (customer.quiet_until or customer.opened_at) < when
                    and self.bank.balances[customer.account] >= MIN_TARGET):
                return customer
        self.missed += 1
        return None

    def _incident(self, pattern, reported_share):
        """Plenty of fraud is never reported, so reported_at is blank for the rest."""
        self._incidents += 1
        reported_after = self.bank.time_to_report() if self.rng.random() < reported_share else None
        return Label(f"INC{self._incidents:05d}", pattern, "VICTIM_PAYMENT", reported_after)

    def _takeover(self, when):
        victim = self._target(when)
        if not victim:
            return
        ring, label = self.rng.choice(self.rings), self._incident("ACCOUNT_TAKEOVER", 0.9)
        channel, device = "APP", None
        if self.rng.random() < 0.25:  # stolen SIM and PIN: no new device to see
            channel = "USSD"
        else:
            device = ring.device if self.rng.random() < 0.4 else self.genuine.new_device()
            registered = when - timedelta(minutes=self.rng.uniform(5, 40))
            if self.rng.random() < 0.7:
                self.bank.event(registered - timedelta(minutes=self.rng.uniform(2, 15)), victim,
                                "PASSWORD_RESET", device)
            self.bank.event(registered, victim, "DEVICE_REGISTERED", device)
        self._drain(when, victim, ring, label, self.rng.randint(1, 4), (0.7, 0.98), channel, device)

    def _scam(self, when):
        """The real customer, on their own phone, sends money to a fraudster."""
        victim = self._target(when)
        if victim:
            label = self._incident("SCAM_PAYMENT", 0.6)
            self._drain(when, victim, self.rng.choice(self.rings), label,
                        self.rng.choice([1, 1, 1, 2, 3]), (0.25, 0.9), "APP", None)

    def _drain(self, when, victim, ring, label, parts, share, channel, device):
        total = self.bank.balances[victim.account] * self.rng.uniform(*share)
        mule = self._mule(ring, when)
        amount = int(total / parts)
        amount -= amount % (500 * NAIRA)
        if amount <= 0:  # the customer spent it before the thief got to it
            return
        for part in range(parts):
            def send(t):
                if self.bank.pay(t, victim, mule.account, amount, channel=channel, device=device, label=label):
                    self._forward_later(t, ring, mule, amount, label, hops=0)
            self.bank.at(when + timedelta(minutes=part * self.rng.uniform(2, 15)), send)

    def _inflow(self, when):
        """Victims at other banks: this bank only sees money land on the mule."""
        ring, label = self.rng.choice(self.rings), self._incident("MULE_NETWORK", 0.4)
        label.role = "MULE_INFLOW"
        mule = self._mule(ring, when)
        for _ in range(self.rng.randint(2, 6)):
            def land(t):
                amount = self.genuine.naira(60_000, 0.9)
                self.bank.receive(t, self.genuine.external(), mule, amount, label)
                self._forward_later(t, ring, mule, amount, label, hops=0)
            self.bank.at(when + timedelta(minutes=self.rng.uniform(0, 240)), land)

    def _mule(self, ring, when, exclude=None):
        ready = [m for m in ring.mules if (m.quiet_until or m.opened_at) < when and m is not exclude]
        return self.rng.choice(ready or [m for m in ring.mules if m is not exclude])

    def _phone(self, ring, mule):
        return ring.device if ring.device in mule.devices else mule.devices[0]

    def _forward_later(self, when, ring, mule, amount, label, hops):
        delay = timedelta(minutes=self.rng.lognormvariate(3.2, 0.9))
        self.bank.at(when + delay, lambda t: self._forward(t, ring, mule, amount, label, hops))

    def _forward(self, when, ring, mule, amount, label, hops):
        """The mule keeps a small cut and passes the rest on, out or to the next mule."""
        amount = min(int(amount * self.rng.uniform(0.88, 0.97)), self.bank.balances[mule.account])
        amount -= amount % (500 * NAIRA)
        if amount <= 0:
            return
        onward = Label(label.incident_id, label.pattern, "MULE_FORWARD", label.reported_after)
        device = self._phone(ring, mule)
        route = self.rng.random()
        if route < 0.35 and hops < 2:
            next_mule = self._mule(ring, when, exclude=mule)
            if self.bank.pay(when, mule, next_mule.account, amount, device=device, label=onward):
                self._forward_later(when, ring, next_mule, amount, label, hops + 1)
        elif route < 0.70:
            self.bank.pay(when, mule, self.rng.choice(ring.cash_points), amount, device=device, label=onward)
        else:
            self.bank.pay(when, mule, "CASH", amount, "CASH_OUT", "AGENT", label=onward)
