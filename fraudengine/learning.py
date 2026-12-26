"""The rules together with a model that learned from past fraud. Off unless a trained model is given."""
from dataclasses import fields, replace

from .chains import Chains
from .engine import Decision, Engine
from .fraud_types import Evidence
from .history import History
from .trails import Trails

STOPPED = ("HOLD", "BLOCK")


def doubts(probability, settings):
    return probability < settings.learned_model.agree_percent / 100


def combine(decision, probability, settings, in_review):
    """The model can stop a payment the rules missed, and can turn a stop it doubts into a request for proof.

    It cannot do that to a refusal unless a person is already looking at one of the accounts. Otherwise the payment is
    paused for a person.
    A payment that still goes ahead carries a warning when the model is unsure about it.
    """
    sure, stop_at = settings.learned_model, settings.decisions.hold_at
    note = f"learned model: {probability:.0%} likely to be fraud"
    if probability >= sure.stop_percent / 100 and decision.action not in STOPPED:
        return Decision("HOLD", max(stop_at, decision.score), [note, *decision.reasons], decision.fraud_type or "UNUSUAL")
    if doubts(probability, settings) and decision.action == "BLOCK" and not in_review:
        score = min(decision.score, settings.decisions.block_at - 1)
        return Decision("HOLD", score, [*decision.reasons, note], decision.fraud_type)
    if doubts(probability, settings) and decision.action in STOPPED:
        decision = Decision("VERIFY", stop_at - 1, [*decision.reasons, note], decision.fraud_type)
    if probability >= sure.warn_percent / 100 and decision.action not in STOPPED:
        return replace(decision, warn=True)
    return decision


class LearningEngine(Engine):
    """The normal engine, whose decisions are checked by a model. Without a model it only works out the facts, to compare with Go's."""

    def __init__(self, model=None, settings=None):
        super().__init__(settings=settings)
        self._model, self._history, self.last_facts = model, History(self.settings), None
        self._trails, self._chains = Trails(self._suspicion, self.settings), Chains(self.settings)
        if model:
            model.check(self.settings)

    def _suspicion(self, account):
        """0 to 1: reported for fraud, in the review queue, watched, or nothing known."""
        if account in self.graph.reports:
            return 1.0
        case = self.cases.by_account.get(account)
        if not case or not case.signs:
            return 0.0
        trail = self.settings.money_trail
        return (trail.in_review_percent if case.review_at else trail.watched_percent) / 100

    def on_event(self, event):
        super().on_event(event)
        self._history.on_event(event)

    def on_paid(self, payment):
        super().on_paid(payment)
        self._history.on_paid(payment)
        self._trails.on_paid(payment)
        self._chains.on_paid(payment)

    def _decide(self, payment):
        evidence = self._evidence(payment)
        decision = self._judge(evidence)
        self.last_facts = self._facts(payment, evidence)
        if not self._model:
            return decision
        probability = self._model.probability(self.last_facts)
        in_review = decision.action == "BLOCK" and doubts(probability, self.settings) and self.cases.show_payment(
            (payment["source"], payment["dest"]), payment["txn"])
        return combine(decision, probability, self.settings, in_review)

    def _facts(self, payment, evidence):
        now, source, dest = payment["at"], payment["source"], payment["dest"]
        sender, receiver = self._sender(source), self.receivers.get(dest)
        days = lambda then: self._history.days_since(then, now)
        facts = self._history.describe(payment) | self._chains.describe(payment)
        facts |= self._trails.describe(dest, now, "receiver") | self._trails.describe(source, now, "sender")
        for field in fields(Evidence):
            facts[f"points: {field.name}"] = sum(points for points, _ in getattr(evidence, field.name))
        return facts | {
            "days since password reset": days(sender.password_reset), "days since SIM swap": days(sender.sim_swapped),
            "days since limit raised": days(sender.limit_raised),
            "days since beneficiary added": days(sender.beneficiaries.get(dest)),
            "sender account age": (now - self.receivers[source].opened_at).days if source in self.receivers else -1,
            "receiver account age": (now - receiver.opened_at).days if receiver else -1,
            "accounts held by sender": self.graph.accounts_held(source),
            "accounts held by receiver": self.graph.accounts_held(dest),
            "sender on watchlist": float(source in self.graph.listed),
            "receiver on watchlist": float(dest in self.graph.listed),
        }
