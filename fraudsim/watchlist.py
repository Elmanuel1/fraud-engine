"""The national fraud watchlist, as the yes or no a bank gets for each account it can check."""
import random
from datetime import timedelta

CONFIRMED_HERE = 0.5  # a guess: how many mules reported by this bank's customers end up listed
WRONGLY_LISTED = 0.02  # a guess: honest accounts listed after a mistaken report
INVESTIGATION = (3, 30)  # days; the central bank allows a month


def watchlist(bank, fraud, reports, elsewhere, seed):
    """[(when, account)]. `elsewhere` is the share of mules another bank gets listed, for fraud this bank never saw.

    Uses its own random numbers, so the rest of the data is the same with or without it.
    """
    rng = random.Random(f"watchlist {seed}")
    mules = {m.account for ring in fraud.rings for m in ring.mules}
    receiver = {t[0]: t[3] for t in bank.transactions}
    first_report = {}
    for when, txn in reports:
        first_report.setdefault(receiver[txn], when)
    listed = {}
    for account, when in first_report.items():
        if rng.random() < (CONFIRMED_HERE if account in mules else WRONGLY_LISTED):
            listed[account] = when + timedelta(days=rng.uniform(*INVESTIGATION))
    cash_points = {account for ring in fraud.rings for account in ring.cash_points}
    for account in sorted(mules | cash_points):
        if rng.random() < elsewhere:
            when = bank.start + (bank.end - bank.start) * rng.random()
            listed[account] = min(when, listed.get(account, when))
    owners = {c.account: c.bvn for c in bank.customers if c.bvn}
    for account, when in list(listed.items()):
        for other, bvn in owners.items():
            if bvn == owners.get(account):
                listed[other] = min(when, listed.get(other, when))
    return sorted((when, account) for account, when in listed.items() if when < bank.end)
