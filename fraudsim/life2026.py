"""Honest customers under the July 2026 rules: lost SIMs, raised limits, loans, second accounts and new businesses."""
from datetime import timedelta

from .genuine import NAIRA


def plan(genuine):
    bank, rng = genuine.bank, genuine.rng
    customers = list(bank.customers)
    for customer in customers:
        first_day = max(0, ((customer.quiet_until or customer.opened_at) - bank.start).days + 1)
        if first_day >= genuine.days:
            continue
        for chance, action in ((0.04, _lose_sim), (0.06, _raise_limit), (0.08, _borrow)):
            if rng.random() < chance:
                bank.at(genuine.moment(rng.randrange(first_day, genuine.days)),
                        lambda t, c=customer, a=action: a(t, c, genuine))
        if customer.segment == "business" and customer.opened_at > bank.start and rng.random() < 0.4:
            bank.at(customer.opened_at + timedelta(hours=rng.uniform(1, 72)), lambda t, c=customer: bank.receive(
                t, genuine.external(), c, genuine.naira(3_000_000, 0.7)))
    _open_second_accounts(customers, rng)


def _open_second_accounts(customers, rng):
    """Mostly pairs. A few people hold four, so many accounts is not proof of anything."""
    waiting = rng.sample(customers, len(customers) // 8)
    while len(waiting) > 1:
        held = min(len(waiting), 4 if rng.random() < 0.04 else 2)
        adults = [waiting.pop() for _ in range(held)]
        first = next((c for c in adults if c.segment != "student"), adults[0])
        for other in adults:
            if other.segment != "student":  # a birth date must still fit the student account it belongs to
                other.bvn, other.born = first.bvn, first.born


def _lose_sim(when, customer, genuine):
    bank, rng = genuine.bank, genuine.rng
    bank.event(when, customer, "SIM_SWAPPED")
    if rng.random() < 0.6:
        bank.at(when + timedelta(hours=rng.uniform(0.2, 48)),
                lambda t: bank.register_device(t, customer, genuine.new_device()))
    if rng.random() < 0.4:
        bank.at(when + timedelta(hours=rng.uniform(1, 72)), lambda t: genuine.big_one_off(t, customer))


def _raise_limit(when, customer, genuine):
    genuine.bank.event(when, customer, "LIMIT_RAISED", customer.devices[-1])
    if genuine.rng.random() < 0.7:
        genuine.bank.at(when + timedelta(hours=genuine.rng.uniform(0.1, 24)),
                        lambda t: genuine.big_one_off(t, customer))


def _borrow(when, customer, genuine):
    """Many people borrow for one bill, so honest loans leave quickly too."""
    amount = genuine.naira(50_000, 0.7)
    genuine.bank.lend(when, customer, amount)
    if genuine.rng.random() < 0.35:
        part = int(amount * genuine.rng.uniform(0.7, 1))
        part -= part % (500 * NAIRA)
        dest = genuine.someone(customer)
        if part:
            genuine.bank.at(when + timedelta(hours=genuine.rng.uniform(0.1, 5)),
                            lambda t: genuine.bank.pay(t, customer, dest, part))
