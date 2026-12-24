"""Genuine customers, including the ones who look like fraud but are not."""
from datetime import timedelta

from .bank import Customer

NAIRA = 100
CITIES = ["Lagos"] * 5 + ["Abuja"] * 2 + ["Port Harcourt", "Ibadan", "Kano", "Enugu", "Benin City"]
SEGMENTS = {
    # weight, payments per day, typical payment, typical opening balance (naira)
    "salaried": (45, 0.9, 6_000, 120_000),
    "student": (25, 0.6, 2_000, 15_000),
    "trader": (22, 1.6, 9_000, 90_000),
    "business": (8, 2.5, 45_000, 900_000),
}
HOURS = [1, 1, 1, 1, 1, 3, 8, 14, 20, 24, 25, 25, 26, 25, 24, 23, 24, 26, 28, 28, 24, 16, 8, 3]


class Genuine:
    def __init__(self, bank, ages):
        self.bank, self.rng, self.ages = bank, bank.rng, ages
        self.days = (bank.end - bank.start).days
        self._used = set()

    def naira(self, median, spread=0.8):
        """A skewed amount in kobo; people mostly send round figures."""
        amount = self.rng.lognormvariate(0, spread) * median
        step = 50 if amount < 5_000 else 500
        return max(100, round(amount / step) * step) * NAIRA

    def moment(self, day):
        hour = self.rng.choices(range(24), HOURS)[0]
        return self.bank.start + timedelta(days=day, hours=hour, seconds=self.rng.randrange(3600))

    def new_device(self):
        return self.new_id("DEV", 7)

    def new_id(self, prefix, digits):
        """Random, so the order of ids never gives away who was added as a mule."""
        while (number := f"{prefix}{self.rng.randrange(10 ** digits):0{digits}d}") in self._used:
            pass
        self._used.add(number)
        return number

    def external(self, kind="NIP", pool=5_000):
        return f"EXT-{kind}-{self.rng.randrange(pool):05d}"

    def new_customer(self, segment=None, opened_at=None):
        segment = segment or self.rng.choices(list(SEGMENTS), [s[0] for s in SEGMENTS.values()])[0]
        if opened_at is None:
            joins_during_run = self.rng.random() < 0.10
            opened_at = (self.moment(self.rng.randrange(self.days)) if joins_during_run
                         else self.bank.start - timedelta(days=self.rng.randint(10, 2_500)))
        customer = Customer(self.new_id("CUS", 7), segment, self.rng.choice(CITIES),
                            opened_at, self.naira(SEGMENTS[segment][3]), [self.new_device()])
        customer.born, customer.graduated = self.ages.draw(segment, opened_at)
        customer.bvn = self.ages.bvn()
        self.bank.add_customer(customer)
        return customer

    def populate(self, count):
        customers = [self.new_customer() for _ in range(count)]
        for customer in customers:
            if self.rng.random() < 0.08:  # families sharing one phone
                customer.devices.append(self.rng.choice(customers).devices[0])
            if customer.opened_at < self.bank.start and self.rng.random() < 0.08:
                customer.quiet_until = self.wake_date() if self.rng.random() < 0.5 else self.bank.end
        for customer in customers:
            for _ in range(self.rng.randint(3, 10)):
                customer.payees.append(self.someone(customer))
        for customer in customers:
            self.plan(customer)

    def wake_date(self):
        return self.moment(self.rng.randrange(self.days // 3, self.days))

    def _wake(self, when, customer):
        """An honest customer comes back to an old account, often on a new phone and with a large first payment in."""
        if self.rng.random() < 0.5:
            self.bank.register_device(when, customer, self.new_device())
        if self.rng.random() < 0.7:
            amount = self.naira(60_000, 0.7)
            self.bank.at(when + timedelta(hours=self.rng.uniform(0.1, 72)),
                         lambda t: self.bank.receive(t, self.external(), customer, amount))

    def plan(self, customer):
        if customer.quiet_until and customer.quiet_until < self.bank.end:
            self.bank.at(customer.quiet_until, lambda t: self._wake(t, customer))
        first_day = max(0, ((customer.quiet_until or customer.opened_at) - self.bank.start).days + 1)
        _, rate, _, _ = SEGMENTS[customer.lives_as]
        for day in range(first_day, self.days):
            for _ in range(self._count(rate)):
                self.bank.at(self.moment(day), lambda t, c=customer: self._spend(t, c))
            self._plan_income(customer, day)
        for chance, action in ((0.10, self._new_phone), (0.20, self.big_one_off)):
            if first_day < self.days and self.rng.random() < chance:
                self.bank.at(self.moment(self.rng.randrange(first_day, self.days)),
                             lambda t, c=customer, a=action: a(t, c))

    def _count(self, rate):
        return sum(self.rng.random() < rate / 5 for _ in range(5))

    def someone(self, customer):
        if self.rng.random() < 0.5:
            other = self.rng.choice(self.bank.customers)
            unlikely = other.segment == "student" and self.rng.random() < 0.8  # few people pay students
            if other is not customer and other.opened_at < self.bank.start and not other.quiet_until and not unlikely:
                return other.account
        return self.external()

    def _plan_income(self, customer, day):
        date = self.bank.start + timedelta(days=day)
        segment = customer.lives_as
        if segment == "salaried" and date.day == 25 + int(customer.id[3:]) % 4:
            self._income(customer, day, 230_000, 0.25, "EMPLOYER")
        elif segment == "student" and self.rng.random() < 1 / 7:
            self._income(customer, day, 10_000, 0.6)
        elif segment in ("trader", "business"):
            median = 9_000 if segment == "trader" else 70_000
            for _ in range(self._count(2.2)):
                self._income(customer, day, median, 0.8)
            if self.rng.random() < 0.35:  # many payers in, fast cash out: looks like a mule
                evening = date + timedelta(hours=18, seconds=self.rng.randrange(3 * 3600))
                self.bank.at(evening, lambda t: self._sweep(t, customer))

    def _income(self, customer, day, median, spread, source="NIP"):
        payer, amount = self.external(source), self.naira(median, spread)
        self.bank.at(self.moment(day), lambda t: self.bank.receive(t, payer, customer, amount))

    def _sweep(self, when, customer):
        amount = int(self.bank.balances[customer.account] * self.rng.uniform(0.4, 0.9))
        amount -= amount % (500 * NAIRA)
        if amount > 0:
            if self.rng.random() < 0.5:
                self.bank.pay(when, customer, "CASH", amount, "CASH_OUT", "AGENT")
            else:
                self.bank.pay(when, customer, self.rng.choice(customer.payees), amount)

    def _spend(self, when, customer):
        _, _, typical, usual_balance = SEGMENTS[customer.lives_as]
        flush = self.bank.balances[customer.account] / (usual_balance * NAIRA)
        amount = self.naira(typical * max(1, flush) ** 0.8)  # people with more money spend more
        if amount > self.bank.balances[customer.account] and self.rng.random() < 0.85:
            return  # most people check their balance first; the rest leave a decline
        kind = self.rng.choices(["TRANSFER", "POS", "BILL", "CASH_OUT"], [55, 22, 13, 10])[0]
        if kind == "TRANSFER":
            known = customer.payees and self.rng.random() < 0.93
            dest = self.rng.choice(customer.payees) if known else self.someone(customer)
            self.bank.pay(when, customer, dest, amount, channel=self._channel(),
                          device=self._phone(customer))
        elif kind == "POS":
            self.bank.pay(when, customer, self.external("SHOP", 800), amount, kind, "CARD")
        elif kind == "BILL":
            self.bank.pay(when, customer, self.external("BILLER", 30), amount, kind, self._channel())
        else:
            self.bank.pay(when, customer, "CASH", amount, kind, self.rng.choice(["ATM", "AGENT"]))

    def _phone(self, customer):
        """Since July 2026 the banking app works on one phone at a time."""
        return self.rng.choice(customer.devices) if self.bank.cap is None else customer.devices[-1]

    def _channel(self):
        return "USSD" if self.rng.random() < 0.25 else "APP"

    def _new_phone(self, when, customer):
        """A real upgrade: often followed by a large payment to somebody new."""
        device = self.new_device()
        if self.rng.random() < 0.4:
            self.bank.event(when - timedelta(minutes=self.rng.uniform(2, 15)), customer, "PASSWORD_RESET", device)
        self.bank.register_device(when, customer, device)
        if self.rng.random() < 0.5:
            self.bank.at(when + timedelta(hours=self.rng.uniform(0.1, 48)),
                         lambda t: self.big_one_off(t, customer))

    def big_one_off(self, when, customer):
        """Rent, school fees, a car: genuine, large and to a new beneficiary."""
        amount = int(self.bank.balances[customer.account] * self.rng.uniform(0.4, 0.95))
        amount -= amount % (500 * NAIRA)
        if amount > 0:
            self.bank.pay(when, customer, self.someone(customer), amount)
