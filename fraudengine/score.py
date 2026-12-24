"""Marks the engine's decisions against the simulator's answers. Only this file opens the answers folder."""
import csv
from collections import Counter
from pathlib import Path

from .replay import moment

STOPPED = ("HOLD", "BLOCK")
GROUPS = {
    "ACCOUNT_TAKEOVER": "Account takeover payments",
    "SCAM_PAYMENT": "Scam payments",
    "MULE_FORWARD": "Stolen money leaving mules",
    "MULE_OWN": "Mules' everyday payments",
    "PAID_A_MULE": "Honest customers paying a mule",
    "HONEST": "All other honest payments",
}


def mule_accounts(folder):
    with open(Path(folder) / "answers" / "mule_accounts.csv", newline="") as handle:
        return {r["account_id"] for r in csv.DictReader(handle)}


def known_fraud(folder):
    """payment -> True for fraud, False for honest, None when a mule was involved but the payment itself was not fraud."""
    with open(Path(folder) / "answers" / "fraud_transactions.csv", newline="") as handle:
        fraud = {r["transaction_id"] for r in csv.DictReader(handle)}
    mules = mule_accounts(folder)

    def label(payment):
        if payment["txn"] in fraud:
            return True
        return None if {payment["source"], payment["dest"]} & mules else False
    return label


def mark(folder, decisions):
    """Counts decisions per group, as {group: Counter(action)}."""
    answers = Path(folder) / "answers"
    with open(answers / "fraud_transactions.csv", newline="") as handle:
        fraud = {r["transaction_id"]: r for r in csv.DictReader(handle)}
    mules = mule_accounts(folder)
    counts = {group: Counter() for group in GROUPS}
    for payment, decision in decisions:
        label = fraud.get(payment["txn"])
        if label:
            group = label["pattern"] if label["role"] == "VICTIM_PAYMENT" else label["role"]
        elif payment["source"] in mules:
            group = "MULE_OWN"
        else:
            group = "PAID_A_MULE" if payment["dest"] in mules else "HONEST"
        counts[group][decision.action] += 1
        counts[group]["warned"] += decision.warn
    return counts


def mark_cases(folder, cases):
    """How well watching and reviewing separate mules from honest accounts, and what the wait for a second sign costs."""
    folder = Path(folder)
    mules = mule_accounts(folder)
    with open(folder / "answers" / "fraud_transactions.csv", newline="") as handle:
        leaving = {r["transaction_id"] for r in csv.DictReader(handle) if r["role"] == "MULE_FORWARD"}
    with open(folder / "customers.csv", newline="") as handle:
        accounts = {r["account_id"] for r in csv.DictReader(handle)}
    stolen, first_left = Counter(), {}
    with open(folder / "transactions.csv", newline="") as handle:
        for row in csv.DictReader(handle):
            if row["transaction_id"] in leaving and row["status"] == "SUCCESS":
                account, at = row["from_account"], moment(row["timestamp"])
                first_left.setdefault(account, at)
                case = cases.by_account.get(account)
                stage = ("before any sign" if not case or at < case.opened_at else
                         "while only watched" if not case.review_at or at < case.review_at else "after review opened")
                stolen[stage] += int(row["amount_kobo"]) // 100
    ours = {a: c for a, c in cases.by_account.items() if a in accounts}
    reviewed = {a: c for a, c in ours.items() if c.review_at}
    waits = [(c.review_at - c.opened_at).total_seconds() / 3600 for a, c in reviewed.items() if a in mules]
    return {
        "mules used": len(first_left),
        "with a sign before stolen money first left": sum(a in ours and ours[a].opened_at < t for a, t in first_left.items()),
        "reviewed mules": len(set(reviewed) & mules), "reviewed honest": len(set(reviewed) - mules),
        "only watched mules": len((set(ours) - set(reviewed)) & mules),
        "only watched honest": len(set(ours) - set(reviewed) - mules),
        "hours from first to second sign": sorted(round(w, 1) for w in waits),
        "stolen naira leaving mules": dict(stolen),
    }


def report(counts):
    warned = any(count["warned"] for count in counts.values())
    lines = [f"{'':32}{'payments':>9}{'verify':>8}{'stopped':>9}{'stopped %':>11}" + f"{'warned':>9}" * warned]
    for group, title in GROUPS.items():
        total = sum(number for action, number in counts[group].items() if action != "warned")
        stopped = sum(counts[group][action] for action in STOPPED)
        lines.append(f"{title:32}{total:>9,}{counts[group]['VERIFY']:>8,}{stopped:>9,}"
                     f"{stopped / max(1, total):>11.2%}" + f"{counts[group]['warned']:>9,}" * warned)
    return "\n".join(lines)
