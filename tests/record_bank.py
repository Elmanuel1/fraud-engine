"""Records a bank, what the Python engine decides about every payment that leaves it, and the facts its model reads.

With a model, also how likely it finds fraud. The Go engine then repeats it. Every time is in UTC, and the facts are rounded to 32 bits as the model rounds them.

    python tests/record_bank.py <bank folder> <file.jsonl>
    cd engine-go && build/decisioncheck <file.jsonl>

Settings come from FRAUD_SETTINGS_FILE and the model from FRAUD_MODEL_FILE, for both.
"""
import json
import sys
from array import array
from datetime import datetime
from pathlib import Path

sys.path.insert(0, str(Path(__file__).parents[1]))

from fraudengine.environment import model_file, settings_file
from fraudengine.learning import LearningEngine
from fraudengine.model import load_model
from fraudengine.replay import replay
from fraudengine.settings import load_settings


def seconds(moment):
    return None if moment is None else int((moment - datetime(1970, 1, 1)).total_seconds())


def as_line(payment):
    return {"do": "payment", "at": seconds(payment["at"]), "account": payment["source"], "dest": payment["dest"],
            **{name: payment[name] for name in ("txn", "amount", "kind", "device", "balance")}}


def rounded(facts):
    """Nine digits are enough to tell every 32-bit number apart."""
    return [float(f"{number:.9g}") for number in array("f", facts.values())]


class Recorder:
    def __init__(self, engine, model, file):
        self.engine, self.model = engine, model
        self.file = file
        self.decided = self.names = None

    def write(self, **line):
        self.file.write(json.dumps(line, separators=(",", ":")) + "\n")

    def write_unpaid(self):
        """The last decided payment was not sent if anything else happens before it is paid."""
        if self.decided:
            self.write(**self.decided, paid=False)
        self.decided = None

    def on_customer(self, account, opened_at, segment="", born=None, owner=""):
        self.write_unpaid()
        self.write(do="customer", account=account, at=seconds(opened_at), segment=segment, born=seconds(born), owner=owner)
        self.engine.on_customer(account, opened_at, segment, born, owner)

    def on_event(self, event):
        self.write_unpaid()
        self.write(do="event", at=seconds(event["at"]),
                   **{name: event[name] for name in ("account", "kind", "device", "beneficiary")})
        self.engine.on_event(event)

    def on_report(self, txn, at):
        self.write_unpaid()
        self.write(do="report", txn=txn, at=seconds(at))
        self.engine.on_report(txn, at)

    def on_watchlist(self, account, at):
        self.write_unpaid()
        self.write(do="listing", account=account, at=seconds(at))
        self.engine.on_watchlist(account, at)

    def decide(self, payment):
        self.write_unpaid()
        decision, facts = self.engine.decide(payment), self.engine.last_facts
        if not self.names:
            self.names = list(facts)
            self.write(do="names", names=self.names)
        self.decided = as_line(payment) | {"want": {
            "Action": decision.action, "Score": decision.score, "Reasons": decision.reasons,
            "Fraud": decision.fraud_type, "Settings": decision.settings, "Warn": decision.warn}, "facts": rounded(facts)}
        if self.model:
            self.decided["probability"] = self.model.probability(facts)
        return decision

    def on_paid(self, payment):
        if self.decided and self.decided["txn"] != payment["txn"]:
            self.write_unpaid()
        self.write(**(self.decided or as_line(payment)), paid=True)
        self.decided = None
        self.engine.on_paid(payment)

    def write_cases(self):
        self.write_unpaid()
        for account, case in sorted(self.engine.cases.by_account.items()):
            signs = [{"Kind": kind, "Reason": reason} for kind, reason in case.signs.items()]
            self.write(do="case", account=account, case={
                "Opened": seconds(case.opened_at), "Watched": seconds(case.watched_from) or 0,
                "Review": seconds(case.review_at) or 0, "Received": case.received, "Signs": signs,
                **({"ToCheck": case.to_check} if case.to_check else {})})


def record(bank, path):
    model = load_model(model_file()) if model_file() else None
    with open(path, "w") as file:
        recorder = Recorder(LearningEngine(model, load_settings(settings_file())), model, file)
        for _ in replay(bank, recorder):
            pass
        recorder.write_cases()


if __name__ == "__main__":
    record(Path(sys.argv[1]), Path(sys.argv[2]))
