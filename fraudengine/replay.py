"""Plays the bank's files through the engine in time order. Never opens the answers folder."""
import csv
import hashlib
import heapq
from datetime import UTC, datetime
from pathlib import Path


def _rows(path):
    with open(path, newline="") as handle:
        yield from csv.DictReader(handle)


def moment(text):
    """The same moment in UTC, as the engine reads every time."""
    at = datetime.fromisoformat(text)
    if at.tzinfo is None:
        raise ValueError(f"{text} does not say how far it is from UTC")
    return at.astimezone(UTC).replace(tzinfo=None)


def _stream(folder):
    """At the same second, new accounts come first, then events, reports, the watchlist (if the bank has one) and payments."""
    customers = list(_rows(folder / "customers.csv"))
    owners = {r["customer_id"]: r["account_id"] for r in customers}
    opened = sorted(((moment(r["opened_at"]), -1, n, r) for n, r in enumerate(customers)), key=lambda entry: entry[:3])
    events = ((moment(r["timestamp"]), 0, n, r) for n, r in enumerate(_rows(folder / "events.csv")))
    reports = ((moment(r["reported_at"]), 1, n, r) for n, r in enumerate(_rows(folder / "fraud_reports.csv")))
    listed = folder / "watchlist.csv"
    listings = ((moment(r["listed_at"]), 2, n, r) for n, r in enumerate(_rows(listed) if listed.exists() else ()))
    payments = ((moment(r["timestamp"]), 3, n, r) for n, r in enumerate(_rows(folder / "transactions.csv")))
    for at, kind, _, row in heapq.merge(opened, events, reports, listings, payments):
        if kind == -1:
            born = row.get("born")
            yield "customer", (row["account_id"], at, row["segment"], datetime.fromisoformat(born) if born else None, row.get("bvn") or "")
        elif kind == 0:
            yield "event", {"at": at, "account": owners[row["customer_id"]], "kind": row["event_type"],
                            "device": row["device_id"], "beneficiary": row["beneficiary"]}
        elif kind == 1:
            yield "report", (row["transaction_id"], at)
        elif kind == 2:
            yield "listing", (row["account_id"], at)
        else:
            yield "payment", {"at": at, "txn": row["transaction_id"], "source": row["from_account"],
                              "dest": row["to_account"], "amount": int(row["amount_kobo"]), "kind": row["type"],
                              "device": row["device_id"], "balance": int(row["sender_balance_before_kobo"] or 0),
                              "outgoing": row["channel"] != "INTERBANK" and row["type"] != "LOAN", "paid": row["status"] == "SUCCESS"}


def fingerprints(folder):
    """{file: SHA-256} of every file replay reads, as Go's bankfiles.Fingerprints gives them."""
    names = ("customers.csv", "events.csv", "fraud_reports.csv", "transactions.csv", "watchlist.csv")
    return {name: hashlib.sha256((Path(folder) / name).read_bytes()).hexdigest() for name in names if (Path(folder) / name).exists()}


def went_through(folder):
    """The payments that left the bank, in the order replay gives them."""
    return [item for kind, item in _stream(Path(folder)) if kind == "payment" and item["outgoing"] and item["paid"]]


def replay(folder, engine):
    """Yields (payment, decision) for payments leaving the bank. Nothing is stopped: this is shadow mode."""
    for kind, item in _stream(Path(folder)):
        if kind == "customer":
            engine.on_customer(*item)
        elif kind == "event":
            engine.on_event(item)
        elif kind == "report":
            engine.on_report(*item)
        elif kind == "listing":
            engine.on_watchlist(*item)
        else:
            paid = item.pop("paid")
            if item["outgoing"]:
                decision = engine.decide(item)
                if paid:
                    yield item, decision
            if paid:
                engine.on_paid(item)
