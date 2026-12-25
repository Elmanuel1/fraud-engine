"""Counts of each account's recent payments, in the form the learned model reads."""
from collections import Counter, defaultdict, deque
from datetime import UTC, timedelta
from math import log1p
from zoneinfo import ZoneInfo

from .rulebook import short

DAY = timedelta(days=1)


class Side:
    """Payments in one direction for one account."""

    def __init__(self, most):
        self.recent = deque(maxlen=most)  # (when, amount, other account)
        self.count = self.total = self.largest = 0

    def add(self, at, amount, other):
        self.recent.append((at, amount, other))
        self.count += 1
        self.total += amount
        self.largest = max(self.largest, amount)

    def since(self, start):
        return [entry for entry in self.recent if entry[0] >= start]

    def forget(self, before):
        while self.recent and self.recent[0][0] < before:
            self.recent.popleft()


class History:
    def __init__(self, settings):
        self._spans, self._small_units = settings.payment_history, settings.country.small_units
        self._fast_hours = settings.passing_on.within_hours
        self._keep = max(timedelta(days=self._spans.days), timedelta(hours=self._fast_hours))
        self._zone, most = ZoneInfo(settings.country.time_zone), settings.payment_history.most_payments
        self.sent, self.received = defaultdict(lambda: Side(most)), defaultdict(lambda: Side(most))
        self.last, self.first_seen = {}, {}
        self.pair_count, self.pair_total = Counter(), Counter()

    def on_event(self, event):
        if event["device"]:
            self.first_seen.setdefault((event["account"], event["device"]), event["at"])

    def on_paid(self, payment):
        at, source, dest, amount = (payment[key] for key in ("at", "source", "dest", "amount"))
        self.sent[source].add(at, amount, dest)
        self.received[dest].add(at, amount, source)
        self.last[source] = self.last[dest] = at
        self.pair_count[source, dest] += 1
        self.pair_total[source, dest] += amount

    def days_since(self, then, now):
        longest = float(self._spans.long_ago_days)
        return longest if then is None else min(longest, (now - then) / DAY)

    def _size(self, amount):
        return log1p(max(0, amount) / self._small_units)

    def _summary(self, entries):
        return {"count": len(entries), "sum": self._size(sum(e[1] for e in entries)), "others": len({e[2] for e in entries})}

    def describe(self, payment):
        """{name: number} for one payment, from what happened before it."""
        now, source, dest, amount = (payment[key] for key in ("at", "source", "dest", "amount"))
        spans, fast, size, days = self._spans, self._fast_hours, self._size, self.days_since
        brief, longer = timedelta(hours=spans.short_window_hours), timedelta(hours=spans.long_window_hours)
        short_name, long_name = short(spans.short_window_hours), short(spans.long_window_hours)
        out, into = self.sent[source], self.received[source]
        for side in (out, into, self.sent[dest], self.received[dest]):
            side.forget(now - self._keep)
        usual = out.total / out.count if out.count else amount
        facts = {
            "amount": size(amount), "share of balance": amount / max(1, payment["balance"]),
            "times usual amount": amount / max(1, usual), "times largest amount": amount / max(1, out.largest),
            "hour of day": now.replace(tzinfo=UTC).astimezone(self._zone).hour, "is a transfer": float(payment["kind"] == "TRANSFER"),
            f"sender payments in {short(24 * spans.days)}": len(out.since(now - timedelta(days=spans.days))),
            f"sender received in {short(fast)}": size(sum(e[1] for e in into.since(now - timedelta(hours=fast)))),
            "sender days since last payment": days(self.last.get(source), now),
            "receiver days since last payment": days(self.last.get(dest), now),
            "days since phone first seen": days(self.first_seen.get((source, payment["device"])), now),
            "times paid this receiver": self.pair_count[source, dest],
            "total paid this receiver": size(self.pair_total[source, dest]),
        }
        windows = {f"sender sent in {short_name}": out.since(now - brief), f"sender sent in {long_name}": out.since(now - longer),
                   f"sender received in {long_name}": into.since(now - longer),
                   f"receiver sent in {long_name}": self.sent[dest].since(now - longer),
                   f"receiver received in {long_name}": self.received[dest].since(now - longer)}
        for name, entries in windows.items():
            facts |= {f"{name}, {measure}": value for measure, value in self._summary(entries).items()}
        return facts
