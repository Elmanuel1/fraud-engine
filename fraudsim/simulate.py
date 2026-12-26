"""Runs the simulation and writes the CSV files."""
import csv
import random
from datetime import datetime, timedelta, timezone
from pathlib import Path

from . import life2026
from .ages import Ages
from .bank import Bank
from .fraud import Fraud
from .fraud2026 import Fraud2026
from .genuine import NAIRA, Genuine
from .watchlist import watchlist

LAGOS = timezone(timedelta(hours=1))
FIRST_DAY_CAP = 20_000 * NAIRA


def simulate(customers=2_000, days=90, seed=1, rings=6, takeovers=40, scams=80, inflows=40,
             start="2026-01-01", graduates=0.0, rules_2026=False):
    first = datetime.fromisoformat(start).replace(tzinfo=LAGOS)
    bank = Bank(random.Random(seed), first, first + timedelta(days=days),
                FIRST_DAY_CAP if rules_2026 else None)
    genuine = Genuine(bank, Ages(seed, first, graduates))
    genuine.populate(customers)
    if rules_2026:
        life2026.plan(genuine)
    fraud = (Fraud2026 if rules_2026 else Fraud)(bank, genuine)
    fraud.plan(rings, takeovers, scams, inflows)
    bank.run()
    return bank, fraud


def fraud_reports(bank):
    """What the bank hears from customers: the reported frauds, plus some honest payments reported by mistake."""
    paid_at = {t[0]: t[1] for t in bank.transactions}
    reports = [(paid_at[txn] + x.reported_after, txn) for txn, x in bank.labels if x.role != "MULE_FORWARD" and x.reported_after]
    fraudulent = {txn for txn, _ in bank.labels}
    honest = [t for t in bank.transactions if t[5] == "TRANSFER" and t[8] == "SUCCESS"
              and t[2] in bank.by_account and t[0] not in fraudulent]
    for t in bank.rng.sample(honest, min(len(honest), len(reports) // 5)):
        reports.append((t[1] + bank.time_to_report(), t[0]))
    return sorted((when, txn) for when, txn in reports if when < bank.end)


def _stamp(when):
    return when.isoformat(timespec="seconds") if when else ""


def write(bank, fraud, folder, listed_elsewhere=None, seed=1):
    """Writes a watchlist only when `listed_elsewhere` is given: not every bank can supply one."""
    folder = Path(folder)
    truth = folder / "answers"
    truth.mkdir(parents=True, exist_ok=True)
    paid_at = {t[0]: t[1] for t in bank.transactions}
    _csv(folder / "customers.csv", "customer_id account_id segment city opened_at opening_balance_kobo born bvn",
         ((c.id, c.account, c.segment, c.city, _stamp(c.opened_at), c.opening_balance,
           c.born.date().isoformat() if c.born else "", c.bvn)
          for c in sorted(bank.customers, key=lambda c: c.id)))
    _csv(folder / "events.csv", "event_id timestamp customer_id event_type device_id beneficiary",
         ((f"EVT{i:08d}", _stamp(e[0]), *e[1:])
          for i, e in enumerate(sorted(bank.events, key=lambda e: e[0]), 1)))
    _csv(folder / "transactions.csv",
         "transaction_id timestamp from_account to_account amount_kobo type channel device_id status "
         "sender_balance_before_kobo",
         ((t[0], _stamp(t[1]), *t[2:]) for t in bank.transactions))
    reports = fraud_reports(bank)
    _csv(folder / "fraud_reports.csv", "reported_at transaction_id",
         ((_stamp(when), txn) for when, txn in reports))
    (folder / "watchlist.csv").unlink(missing_ok=True)
    if listed_elsewhere is not None:
        _csv(folder / "watchlist.csv", "listed_at account_id",
             ((_stamp(when), account) for when, account in watchlist(bank, fraud, reports, listed_elsewhere, seed)))
    _csv(truth / "fraud_transactions.csv", "transaction_id incident_id pattern role reported_at",
         ((txn, x.incident_id, x.pattern, x.role, _stamp(x.reported_after and paid_at[txn] + x.reported_after))
          for txn, x in bank.labels))
    _csv(truth / "mule_accounts.csv", "account_id ring_id",
         sorted((m.account, ring.id) for ring in fraud.rings for m in ring.mules))


def _csv(path, header, rows):
    with open(path, "w", newline="") as handle:
        writer = csv.writer(handle)
        writer.writerow(header.split())
        writer.writerows(rows)
