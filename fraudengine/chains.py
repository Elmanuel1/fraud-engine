"""Counts how many times money has moved on. Ada pays Bola: 1. Bola passes it to Chidi: 2."""
from collections import defaultdict, deque
from datetime import timedelta
from functools import partial

from .rulebook import short


class Chains:
    def __init__(self, settings):
        self._limits = settings.money_chain
        self._within = timedelta(hours=self._limits.within_hours)
        self._received = defaultdict(partial(deque, maxlen=self._limits.most_payments))  # (when, amount, length)

    def on_paid(self, payment):
        self._received[payment["dest"]].append((payment["at"], payment["amount"], self._length(payment)))

    def _arrived(self, account, now):
        return [(amount, length) for at, amount, length in self._received.get(account, ()) if now - at <= self._within]

    def _length(self, payment):
        """One more than the longest payment that this one can be passing on. The limits are inclusive."""
        least, most, sent = self._limits.least_percent, self._limits.most_percent, payment["amount"] * 100
        return 1 + max((length for amount, length in self._arrived(payment["source"], payment["at"])
                        if amount * least <= sent <= amount * most), default=0)

    def describe(self, payment):
        longest = {role: max((length for _, length in self._arrived(payment[side], payment["at"])), default=0)
                   for role, side in (("sender", "source"), ("receiver", "dest"))}
        return {"chain length": self._length(payment),
                **{f"{role} longest chain in {short(self._limits.within_hours)}": length for role, length in longest.items()}}
