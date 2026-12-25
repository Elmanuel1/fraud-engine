"""Follows money several steps from an account, and describes the pattern of its payments."""
from collections import defaultdict, deque
from datetime import timedelta
from functools import partial
from statistics import median

from .rulebook import short

HOUR = timedelta(hours=1)


def _passed_on(arrived, sent, within):
    """How much of the money that arrived left again within this time. Money that left is matched once, oldest first."""
    left, first, passed = [entry[1] for entry in sent], 0, 0
    for at, amount, *_ in arrived:
        while first < len(sent) and (sent[first][0] <= at or not left[first]):
            first += 1
        for n in range(first, len(sent)):
            if not amount or sent[n][0] > at + within:
                break
            part = min(amount, left[n])
            left[n] -= part
            amount -= part
            passed += part
    return passed


class Trails:
    def __init__(self, suspicion, settings):
        """`suspicion(account)` is from 0 to 1: how bad the account itself is known to be."""
        self._suspicion = suspicion
        self._trail, self._look = settings.money_trail, settings.payment_pattern
        self._keep, self._lately = timedelta(days=self._trail.days), timedelta(days=self._look.days)
        self._fade = self._trail.fade_percent / 100
        self._fast_hours = settings.passing_on.within_hours
        self._steadying = self._look.steadying_amount * settings.country.small_units
        latest = partial(deque, maxlen=settings.payment_history.most_payments)
        self._sent, self._received = defaultdict(latest), defaultdict(latest)  # (when, amount, other, new?, times usual)
        self._first_paid = {}
        self._usual = defaultdict(lambda: [0, 0])

    def on_paid(self, payment):
        at, source, dest, amount = (payment[key] for key in ("at", "source", "dest", "amount"))
        count, total = self._usual[source]
        times = amount * count / total if count >= self._look.usual_after_payments and total else 1.0
        new = (source, dest) not in self._first_paid
        self._first_paid.setdefault((source, dest), at)
        self._usual[source] = [count + 1, total + amount]
        self._sent[source].append((at, amount, dest, new, times))
        self._received[dest].append((at, amount, source, new, times))

    def _recent(self, side, account, now):
        entries = side.get(account)
        if not entries:
            return ()
        while entries and entries[0][0] < now - self._keep:
            entries.popleft()
        return entries

    def _flow(self, side, account, now, steps, seen):
        """Share of the account's money that goes to (or comes from) suspicious accounts, fading with each step."""
        entries = list(self._recent(side, account, now))[-self._trail.widest:]
        total = sum(e[1] for e in entries)
        if not total:
            return 0.0
        by_other = defaultdict(int)
        for entry in entries:
            by_other[entry[2]] += entry[1]
        risk = 0.0
        for other, amount in by_other.items():
            if other in seen:
                continue
            worst = self._suspicion(other)
            if steps > 1 and worst < 1:
                worst = max(worst, self._fade * self._flow(side, other, now, steps - 1, seen | {other}))
            risk += amount / total * worst
        return risk

    def describe(self, account, now, role):
        sent, received = self._recent(self._sent, account, now), self._recent(self._received, account, now)
        steps = self._trail.steps
        facts = {f"{role} {name} flagged, share in {steps} steps": self._flow(side, account, now, steps, {account})
                 for name, side in (("sent to", self._sent), ("received from", self._received))}
        return facts | self._pattern(sent, received, now, role)

    def _pattern(self, sent, received, now, role):
        look, start, fast = self._look, now - self._lately, self._fast_hours * HOUR
        lately = [e for e in received if e[0] > start]
        before = [e for e in received if e[0] <= start]
        money = sum(e[1] for e in lately)
        out = [e for e in sent if e[0] > start]
        waits = [(left[0] - at) / HOUR for at, *_ in lately if (left := next((e for e in out if at < e[0]), None))]
        sizes = [e[1] for e in out]
        middle = median(sizes) if sizes else 0
        large = [e for e in lately if e[4] > look.far_above_usual_times]
        return {
            f"{role} new payers in {short(24 * look.days)}": len({e[2] for e in lately if e[3]}),
            f"{role} money from new payers": sum(e[1] for e in lately if e[3]) / money if money else 0,
            f"{role} money in against before": money / (sum(e[1] for e in before) * (self._lately / (self._keep - self._lately)) + self._steadying),
            f"{role} payers paying far above usual": len({e[2] for e in large}),
            f"{role} money far above payers' usual": sum(e[1] for e in large) / money if money else 0,
            f"{role} hours before money leaves": median(waits) if waits else 24.0 * look.days,
            f"{role} money gone in {short(self._fast_hours)}": _passed_on(lately, out, fast) / money if money else 0,
            f"{role} payments out of similar size": sum(abs(s - middle) <= look.similar_size_percent / 100 * middle for s in sizes) if len(sizes) > 1 else 0,
            f"{role} places money went": len({e[2] for e in out}),
        }
