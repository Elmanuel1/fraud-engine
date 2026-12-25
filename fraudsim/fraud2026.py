"""How fraud changes under the July 2026 rules: thieves use the victim's own phone, or wait out the 24-hour cap."""
from datetime import timedelta
from math import ceil

from .ages import YEAR
from .fraud import Fraud
from .genuine import NAIRA

HERD = 4  # accounts opened by one person for a ring
LARGE = 1_000_000 * NAIRA


class Fraud2026(Fraud):
    def _recruit(self, ring_id):
        super()._recruit(ring_id)
        ring = self.rings[-1]
        if self.rng.random() < 0.5:
            self._open_herd(ring)
        self._open_shell(ring)

    def _open_herd(self, ring):
        fresh = [m for m in ring.mules if m.opened_at > self.bank.start - timedelta(days=61)]
        while len(fresh) < HERD:
            fresh.append(self._join(ring, "salaried", self.bank.start - timedelta(days=self.rng.randint(-5, 60))))
        owner = next((m for m in fresh if m.born), fresh[0])
        for mule in fresh:
            mule.bvn, mule.born = owner.bvn, owner.born

    def _open_shell(self, ring):
        """A new company account that receives millions within days. Half are opened with a child's identity."""
        day = self.rng.randint(3, max(3, self.genuine.days - 6))
        shell = self._join(ring, "business", self.genuine.moment(day), everyday=False)
        if self.rng.random() < 0.5:
            shell.born = shell.opened_at - self.rng.uniform(8, 16) * YEAR
        label = self._incident("MULE_NETWORK", 0.4)
        label.role = "MULE_INFLOW"
        for _ in range(self.rng.randint(1, 3)):
            def land(t):
                amount = self.genuine.naira(5_000_000, 0.6)
                self.bank.receive(t, self.genuine.external(), shell, amount, label)
                self._forward_later(t, ring, shell, amount, label, hops=0)
            self.bank.at(shell.opened_at + timedelta(hours=self.rng.uniform(1, 72)), land)

    def _join(self, ring, segment, opened_at, everyday=True):
        mule = self.genuine.new_customer(segment, opened_at)
        mule.payees.extend(self.genuine.external() for _ in range(3))
        if everyday:
            self.genuine.plan(mule)
        ring.mules.append(mule)
        self.mules.add(mule.id)
        return mule

    def _takeover(self, when):
        victim = self._target(when)
        if not victim:
            return
        ring, label, rng = self.rng.choice(self.rings), self._incident("ACCOUNT_TAKEOVER", 0.9), self.rng
        style = rng.random()
        if style < 0.45:
            self._stolen_phone(when, victim, ring, label)
        elif style < 0.80:
            self._new_phone_and_wait(when, victim, ring, label)
        else:
            self.bank.event(when, victim, "SIM_SWAPPED")
            self._later(when, (10, 120), lambda t: self._empty(t, victim, ring, label, "USSD", None))

    def _later(self, when, minutes, action):
        self.bank.at(when + timedelta(minutes=self.rng.uniform(*minutes)), action)

    def _empty(self, when, victim, ring, label, channel, device):
        self._drain(when, victim, ring, label, self.rng.randint(1, 4), (0.7, 0.98), channel, device)

    def _stolen_phone(self, when, victim, ring, label):
        """The victim's own phone, so nothing about the device looks new."""
        device = victim.devices[-1]
        if self.rng.random() < 0.7:
            self.bank.event(when, victim, "SIM_SWAPPED")

        def prepare(t):
            if self.rng.random() < 0.7:
                self.bank.event(t, victim, "LIMIT_RAISED", device)
            if self.rng.random() < 0.35:
                self.bank.lend(t, victim, self.genuine.naira(80_000, 0.6))
            self._later(t, (2, 20), lambda u: self._empty(u, victim, ring, label, "APP", device))
        self._later(when, (10, 90), prepare)

    def _new_phone_and_wait(self, when, victim, ring, label):
        device = ring.device if self.rng.random() < 0.4 else self.genuine.new_device()
        self.bank.event(when, victim, "SIM_SWAPPED")

        def register(t):
            self.bank.event(t, victim, "DEVICE_REGISTERED", device)
            self._later(t, (24 * 60 + 1, 30 * 60), finish)

        def finish(t):
            if self.rng.random() < 0.7:
                self.bank.event(t, victim, "LIMIT_RAISED", device)
            self._later(t, (2, 20), lambda u: self._empty(u, victim, ring, label, "APP", device))
        self._later(when, (10, 60), register)

    def _phone(self, ring, mule):
        return self.bank.phone(mule)

    def _forward(self, when, ring, mule, amount, label, hops):
        free = self.bank.capped_until(when, mule, "APP", self._phone(ring, mule))
        if free and amount > self.bank.cap:
            self._forward_later(free, ring, mule, amount, label, hops)
        elif amount > LARGE:
            parts = max(self.rng.randint(3, 6), ceil(amount / LARGE))
            for part in range(parts):
                self._forward_later(when, ring, mule, amount // parts + (part < amount % parts), label, hops)
        else:
            super()._forward(when, ring, mule, amount, label, hops)
