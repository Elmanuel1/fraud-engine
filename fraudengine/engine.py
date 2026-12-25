"""Scores each payment before it leaves, using only what the bank knew at that moment."""
from dataclasses import dataclass, replace

from . import nigeria, rules  # noqa: F401  importing them registers their rules
from .cases import Cases
from .customers import Receiver, Sender
from .fraud_types import Evidence, fraud_scores
from .graph import Graph
from .rulebook import Rulebook, within
from .settings import default_settings


BEHAVIOUR = ("phone", "control", "spending", "amount")


@dataclass
class Decision:
    action: str
    score: int
    reasons: list
    fraud_type: str = ""  # TAKEOVER, SCAM or MULE, when the payment is not simply allowed
    warn: bool = False  # ask the customer whether somebody told them to send this money
    settings: str = ""  # the version of the settings that decided


class Engine:
    """Every payment is checked against the live graph."""

    def __init__(self, settings=None):
        self.settings = settings or default_settings()
        self._rules = Rulebook(self.settings)
        self.graph = Graph(self.settings)
        self.cases = Cases(self.settings.review)
        self.senders, self.receivers, self._payments = {}, {}, {}
        self._records_start = None

    def on_customer(self, account, opened_at, segment="", born=None, owner=""):
        self.receivers[account] = Receiver(opened_at, segment, born)
        if owner:
            self.graph.add_owner(account, owner)

    def on_event(self, event):
        sender, kind = self._sender(event["account"]), event["kind"]
        if kind == "DEVICE_REGISTERED":
            sender.new_devices[event["device"]] = event["at"]
        elif kind == "PASSWORD_RESET":
            sender.password_reset = event["at"]
        elif kind == "SIM_SWAPPED":
            sender.sim_swapped = event["at"]
        elif kind == "LIMIT_RAISED":
            sender.limit_raised = event["at"]
        elif kind == "BENEFICIARY_ADDED":
            sender.beneficiaries[event["beneficiary"]] = event["at"]
        if event["device"] and kind != "PASSWORD_RESET":
            self.graph.add_device_use(event["account"], event["device"])

    def on_report(self, txn, at):
        """A customer says this payment was fraud."""
        if txn not in self._payments:
            return
        payment = self._payments[txn]
        known = self.cases.by_account.get(payment["dest"])
        if known and txn in known.evidence:
            return
        self.cases.add(payment["dest"], at, "REPORT", "received a payment reported as fraud", {txn}).count(payment)
        self.graph.add_report(payment["dest"])
        self._clear_victim(payment)

    def on_watchlist(self, account, at):
        """The bank checked this account's owner against the national fraud watchlist, and the answer was yes."""
        if not self.settings.rules.watchlist.enabled:
            return
        self.cases.add(account, at, "WATCHLIST", "is on the national fraud watchlist", {("WATCHLIST", account)})
        self.graph.add_listed(account)

    def _clear_victim(self, payment):
        """Suspects cannot clear their own links by reporting a payment."""
        victim = payment["source"]
        if victim in self.graph.reports or self.graph.moves_money_fast(victim):
            return
        added = self._sender(victim).new_devices.get(payment["device"])
        new_phone = within(added, payment["at"], self.settings.rules.new_phone.within_hours)
        self.graph.clear_victim(victim, payment["dest"], stolen_with=payment["device"] if new_phone else None)

    def decide(self, payment):
        return replace(self._decide(payment), settings=self.settings.version)

    def _decide(self, payment):
        return self._judge(self._evidence(payment))

    def _evidence(self, payment):
        sender = self._sender(payment["source"])
        evidence = Evidence(**{group: self._rules.ask(group, payment, sender) for group in BEHAVIOUR})
        evidence.sender = self._rules.ask("watched", payment, self.cases.by_account.get(payment["source"]))
        self._add_graph_evidence(payment, evidence)
        return evidence

    def _judge(self, evidence):
        scores = fraud_scores(evidence, self.settings)
        if not scores:
            return Decision("ALLOW", 0, [])
        kind = max(scores, key=lambda kind: scores[kind][0])
        score, hits = scores[kind]
        action = self._action(score)
        return Decision(action, score, [reason for _, reason in sorted(hits, reverse=True)],
                        "" if action == "ALLOW" else kind)

    def _action(self, score):
        levels = self.settings.decisions
        return ("BLOCK" if score >= levels.block_at else "HOLD" if score >= levels.hold_at
                else "VERIFY" if score >= levels.verify_at else "ALLOW")

    def _add_graph_evidence(self, payment, evidence):
        receiver = self.graph.links(payment["dest"]) if payment["kind"] == "TRANSFER" else {}
        sender = self.graph.links(payment["source"])
        for account, links in ((payment["dest"], receiver), (payment["source"], sender)):
            for kind, reason in self._rules.ask("ring", links):
                self.cases.add(account, payment["at"], kind, reason, links["ring"][0])
        evidence.receiver = [(points, f"receiver {reason}") for points, reason in self._rules.ask("account", receiver)]
        users = payment["device"] and self.graph.reported_users(payment["device"], besides=payment["source"])
        evidence.reported_phone = self._rules.ask("reported_phone", users)
        if evidence.reported_phone:
            sender.pop("phone_with_reported", None)  # the same shared phone must not count twice
        evidence.sender += [(points, f"sender {reason}") for points, reason in self._rules.ask("account", sender)]

    def on_paid(self, payment):
        """A payment went through: learn from it."""
        self._records_start = self._records_start or payment["at"]
        if payment["kind"] == "TRANSFER":
            sender = self._sender(payment["source"])
            if payment["source"] in self.receivers and payment["dest"] in self.receivers:
                for kind, reason in self._rules.ask("payer", payment, self._behaviour_points(payment, sender)):
                    self.cases.add(payment["dest"], payment["at"], kind, reason, {(kind, payment["txn"])})
            sender.payments += 1
            sender.total += payment["amount"]
            self._payments[payment["txn"]] = payment
            if payment["dest"] in self.receivers:
                self._check_incoming(payment, self.receivers[payment["dest"]])
            if payment["dest"] in self.cases.by_account:
                self.cases.by_account[payment["dest"]].count(payment)
        elif payment["kind"] == "LOAN":
            self._sender(payment["dest"]).loan = payment["at"], payment["amount"]
        for account in (payment["source"], payment["dest"]):
            if account in self.receivers:
                self.receivers[account].last_payment = payment["at"]
        if payment["kind"] in ("TRANSFER", "CASH_OUT"):
            self.graph.add_payment(*(payment[key] for key in ("at", "source", "dest", "amount")))

    def _behaviour_points(self, payment, sender):
        hits = {group: self._rules.ask(group, payment, sender) for group in BEHAVIOUR}
        if len(hits["control"]) < self.settings.combining.control_signs_to_stop:
            hits["control"] = []
        return sum(points for group in hits.values() for points, _ in group)

    def _check_incoming(self, payment, receiver):
        """Money always arrives. A warning puts the account on watch."""
        shares_phone = self.graph.shares_phone(payment["dest"])
        signs = {} if payment["source"] in receiver.payers else dict(
            self._rules.ask("incoming", payment, receiver, shares_phone, self._records_start))
        for kind, reason in signs.items():
            self.cases.add(payment["dest"], payment["at"], kind, reason, {(kind, payment["txn"])})
        accounts_held = self.graph.accounts_held(payment["dest"])
        if facts := dict(self._rules.ask("background", payment, receiver, accounts_held)):
            self.cases.add_background(payment["dest"], payment["at"], facts)
        receiver.payers.add(payment["source"])

    def _sender(self, account):
        return self.senders.setdefault(account, Sender())
