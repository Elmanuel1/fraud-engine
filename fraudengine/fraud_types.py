"""A separate score for each kind of fraud, so weak signs of different kinds cannot add up to a stopped payment."""
from dataclasses import dataclass, field


@dataclass
class Evidence:
    """Everything known about one payment, as lists of (points, reason)."""
    phone: list = field(default_factory=list)  # a new phone or password
    control: list = field(default_factory=list)  # signs from nigeria.py that somebody else controls the account
    reported_phone: list = field(default_factory=list)
    spending: list = field(default_factory=list)  # new beneficiary, large share of the balance
    amount: list = field(default_factory=list)  # far above the usual amount; a mule's amounts have no "usual"
    receiver: list = field(default_factory=list)
    sender: list = field(default_factory=list)


def _points(hits):
    return sum(points for points, _ in hits)


def _takeover_score(evidence, hits, settings):
    """People really do swap SIMs and raise limits, so one such sign can ask for proof but not stop a payment.

    Enough of them can, and so can one when the graph ties the payment to a suspicious account.
    """
    score = _points(hits)
    if 0 < len(evidence.control) < settings.combining.control_signs_to_stop and not (evidence.receiver or evidence.reported_phone):
        return max(score - _points(evidence.control), min(score, settings.decisions.hold_at - 1))
    return score


def fraud_scores(evidence, settings):
    """{kind of fraud: (score, the hits behind it)}, only for kinds with a sign of their own."""
    e, scores = evidence, {}
    unusual = e.spending + e.amount + e.receiver
    if e.phone or e.control or e.reported_phone:
        hits = e.phone + e.control + e.reported_phone + unusual
        scores["TAKEOVER"] = _takeover_score(e, hits, settings), hits
    if e.sender:
        hits = e.sender + e.spending + e.receiver
        scores["MULE"] = _points(hits), hits
    if unusual:
        scores["SCAM"] = _points(unusual), unusual
    return {kind: (min(100, score), hits) for kind, (score, hits) in scores.items()}
