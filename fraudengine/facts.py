"""A second look at each watched account some time after its first warning sign, using only what was known then."""
import csv
from collections import defaultdict, deque
from dataclasses import dataclass
from datetime import timedelta
from pathlib import Path

from .engine import Engine
from .rulebook import spell


@dataclass
class Snapshot:
    account: str
    at: object
    passed_on: int  # payments sent on soon after similar money arrived
    facts: dict  # what may be sent to a model: no account number, name or phone id


def customer_types(folder):
    with open(Path(folder) / "customers.csv", newline="") as handle:
        return {row["account_id"]: row["segment"] for row in csv.DictReader(handle)}


def _share(value):
    word = next(w for floor, w in ((0.9, "almost all"), (0.7, "most"), (0.3, "some"), (0, "little or none")) if value >= floor)
    return f"{word} of it ({value:.0%})"


class WatchingEngine(Engine):
    """The normal engine, which also looks again, after a while, at every account that is still only watched.

    `opinion` takes the facts and returns (send to a person?, reasons). It is asked only about accounts that have passed
    money on, and its answer never changes a payment's score.
    """

    def __init__(self, segments, opinion=None, settings=None):
        super().__init__(settings=settings)
        times = self.settings.second_opinion
        self._wait, self._recent = timedelta(hours=times.wait_hours), timedelta(days=times.recent_days)
        self._month = timedelta(days=times.history_days)
        self._soon = f"within {spell(self.settings.passing_on.within_hours)}"
        self._opinion = opinion
        self.snapshots, self._segments = [], segments
        self._history, self._seen, self._waiting = defaultdict(deque), set(), deque()

    def on_event(self, event):
        self._take_due(event["at"])
        super().on_event(event)

    def on_report(self, txn, at):
        self._take_due(at)
        super().on_report(txn, at)
        self._notice()

    def on_watchlist(self, account, at):
        self._take_due(at)
        super().on_watchlist(account, at)
        self._notice()

    def decide(self, payment):
        self._take_due(payment["at"])
        decision = super().decide(payment)
        self._notice()
        return decision

    def on_paid(self, payment):
        self._take_due(payment["at"])
        super().on_paid(payment)
        for account, sent in ((payment["source"], True), (payment["dest"], False)):
            if account in self._segments:
                self._history[account].append((payment["at"], sent, payment))
        self._notice()

    def _notice(self):
        for account in list(self.cases.by_account)[len(self._seen):]:
            self._seen.add(account)
            if account in self._segments:
                self._waiting.append(self.cases.by_account[account])

    def _take_due(self, now):
        while self._waiting and self._waiting[0].opened_at + self._wait <= now:
            case = self._waiting.popleft()
            if not case.review_at:
                self._look_again(self._describe(case, case.opened_at + self._wait))

    def _look_again(self, snapshot):
        self.snapshots.append(snapshot)
        if self._opinion and snapshot.passed_on:
            send, reasons = self._opinion(snapshot.facts)
            if send:
                self.cases.review_early(snapshot.account, snapshot.at,
                                        f"passed money on {self._soon}, and a model says: {', '.join(reasons)}")

    def _describe(self, case, now):
        account, receiver = case.account, self.receivers[case.account]
        history = [entry for entry in self._history[account] if entry[0] > now - self._month]
        recent = [entry for entry in history if entry[0] > now - self._recent]
        received = [p for _, sent, p in recent if not sent]
        sent = [p for _, out, p in recent if out]
        total = sum(p["amount"] for p in received)
        left = min(1, sum(p["amount"] for p in sent) / total) if total else 0
        before = {p["source"] for at, out, p in history if not out and at <= now - self._recent}
        everyday = sum(out and p["kind"] in ("POS", "BILL") for _, out, p in history)
        passes, _ = self.graph._passing(account)
        sharing = {other for device in self.graph._phones.get(account, ()) for other in self.graph._users[device]} - {account}
        times, money = self.settings.second_opinion, self.settings.country
        facts = {
            "customer type": self._segments[account],
            "account opened": f"{(now - receiver.opened_at).days} days ago",
            "why it is being watched": "; ".join(case.reasons),
            f"money received in the last {times.recent_days} days":
                f"{money.currency}{total // money.small_units:,} from {len({p['source'] for p in received})} payers, "
                f"{len({p['source'] for p in received} - before)} of whom had not paid this account in the month before",
            "how much of that has already left": _share(left),
            f"payments sent on {self._soon} of similar money arriving": passes,
            f"shop and bill payments in the last {times.history_days} days": everyday,
            f"payments in or out in the {times.history_days - times.recent_days} days before": len(history) - len(recent),
            "other customers using the same phone": len(sharing),
        }
        return Snapshot(account, now, passes, facts)
