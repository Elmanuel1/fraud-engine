"""Accounts with warning signs. A few kinds of sign are watched by the engine; more go to a person.

Neither stops a payment.
"""
from dataclasses import dataclass, field
from datetime import datetime


@dataclass
class Case:
    account: str
    opened_at: datetime
    signs: dict = field(default_factory=dict)  # {kind of sign: reason}
    evidence: set = field(default_factory=set)  # payments and accounts already considered, even after closing
    watched_from: datetime | None = None
    review_at: datetime | None = None
    received: int = 0  # the reported payments, and everything since the first sign
    counted: set = field(default_factory=set)  # the payments in `received`
    verdict: str | None = None
    to_check: list = field(default_factory=list)  # payments the rules refused and the model doubted, for the person to see

    def count(self, payment):
        if payment["txn"] not in self.counted:
            self.counted.add(payment["txn"])
            self.received += payment["amount"]

    @property
    def waiting(self):
        """For a person's answer."""
        return bool(self.review_at) and not self.verdict

    @property
    def reasons(self):
        return list(self.signs.values())


class Cases:
    def __init__(self, review):
        self._needed, self._strong = review.signs_needed, review.strong_signs
        self.by_account = {}
        self.background = {}  # {account: {kind: reason}}, facts that only back up a strong sign

    def add(self, account, at, kind, reason, evidence):
        """Evidence that was already considered changes nothing, so a cleared account needs something new."""
        case = self.by_account.setdefault(account, Case(account, at))
        if set(evidence) <= case.evidence:
            return case
        case.evidence |= set(evidence)
        case.signs[kind] = reason
        if self._strong & case.signs.keys():
            case.signs |= self.background.get(account, {})
        case.watched_from = at
        if case.verdict == "honest":
            case.verdict = None
        if len(case.signs) >= self._needed and not case.review_at:
            case.review_at = at
        return case

    def add_background(self, account, at, facts):
        """Remembers facts that mean nothing alone, and counts them once the account has a strong sign."""
        self.background.setdefault(account, {}).update(facts)
        case = self.by_account.get(account)
        if case and self._strong & case.signs.keys():
            case.signs |= facts
            if len(case.signs) >= self._needed and not case.review_at:
                case.review_at = at

    def review_early(self, account, at, reason):
        """Sends a watched account to a person before its second sign. The watch on its payments does not change."""
        case = self.by_account[account]
        case.signs["SECOND_OPINION"] = reason
        case.review_at = case.review_at or at

    def show_payment(self, accounts, txn):
        """Adds the payment to the cases of these accounts that wait for a person. False when none of them does."""
        waiting = [case for account in accounts if (case := self.by_account.get(account)) and case.waiting]
        for case in waiting:
            if txn not in case.to_check:
                case.to_check.append(txn)
        return bool(waiting)

    def close(self, account, verdict):
        """An investigator's answer: "mule" or "honest"."""
        if verdict not in ("mule", "honest"):
            raise ValueError(f"unknown verdict: {verdict}")
        case = self.by_account[account]
        case.verdict, case.to_check = verdict, []
        if verdict == "honest":
            case.signs, case.watched_from, case.review_at = {}, None, None

    def review_queue(self):
        """Cases waiting for a person, most money first."""
        waiting = [case for case in self.by_account.values() if case.waiting]
        return sorted(waiting, key=lambda case: (-case.received, case.account))
