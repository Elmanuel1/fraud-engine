"""Asks a decision model small questions about a watched account. The rule that uses the answers is in decide().

An answer can send an account to a person. It never stops a payment.
"""
import json
import logging
import time
import urllib.error
import urllib.request

INNOCENT = {
    "family": "a family sharing one phone",
    "trader": "a trader or business collecting payments from customers",
    "returning": "a genuine customer returning to an old account",
}
KINDS = {
    "mule": "The account is used to receive stolen money and pass it on",
    **{name: f"This is {text}" for name, text in INNOCENT.items()},
    "ordinary": "An ordinary customer with one unusual payment",
    "not_sure": "The facts do not show which one it is",
}


class _NoRedirects(urllib.request.HTTPRedirectHandler):
    """A redirect would carry the key to another address."""

    def redirect_request(self, *_):
        return None


SERVICE = urllib.request.build_opener(_NoRedirects)


def questions():
    kinds = list(KINDS.items())
    ask = "Which description fits this bank account best?"
    return {
        "passes_through": {"type": "noul", "instructions": "Does money mostly pass straight through this bank account, "
                                                           "instead of being kept or spent on everyday things?"},
        "fits": {"type": "noul", "instructions": "Is this activity normal for this type of customer?"},
        **{name: {"type": "noul", "instructions": f"Do the facts show that this is {text}?"} for name, text in INNOCENT.items()},
        "kind": {"type": "choice", "instructions": ask, "criteria": dict(kinds)},
        "kind_reversed": {"type": "choice", "instructions": ask, "criteria": dict(reversed(kinds))},
    }


def ask(facts, service):
    body = json.dumps({"model": service.model, "state": facts, "questions": questions()}).encode()
    request = urllib.request.Request(service.url, body, {"Authorization": f"Bearer {service.key}", "Content-Type": "application/json"})
    for attempt in range(service.retries + 1):
        try:
            with SERVICE.open(request, timeout=service.timeout) as response:
                return json.load(response)
        except urllib.error.HTTPError as error:
            if error.code not in (429, 502, 529) or attempt == service.retries:
                raise
            time.sleep(service.pause * 2 ** attempt)


def second_opinion(service, yes_percent):
    """An `opinion` for WatchingEngine. When the model cannot be reached, the account simply stays watched."""
    def opinion(facts):
        try:
            return decide(answers_in(ask(facts, service)), yes_percent)
        except (OSError, ValueError) as error:
            logging.warning("No second opinion, so the account stays watched: %s", error)
            return False, []
    return opinion


def answers_in(reply):
    """{question: answer} of a reply, or ValueError when it is not one."""
    answers = reply.get("answers") if isinstance(reply, dict) else None
    if not isinstance(answers, dict) or not all(isinstance(answer, dict) for answer in answers.values()):
        raise ValueError("the reply has no answers")
    for name, answer in answers.items():
        if answer.get("type") == "noul" and not _is_share(answer.get("noul")):
            raise ValueError(f"the answer to {name} is not a number from 0 to 1")
    return answers


def _is_share(value):
    return type(value) in (int, float) and 0 <= value <= 1


def decide(answers, yes_percent):
    """(send to a person?, reasons). Every reason is an answer that the decision used."""
    names = ("passes_through", "fits", *INNOCENT)
    if any(answers.get(name, {}).get("type") != "noul" for name in names):
        return False, []  # the model declined a question, so the account stays watched
    value = {name: answers[name]["noul"] for name in names}
    yes = yes_percent / 100
    send = value["passes_through"] >= yes and value["fits"] < yes and all(value[name] < yes for name in INNOCENT)
    if not send:
        return False, []
    return True, ["money passes straight through", "activity does not fit this type of customer",
                  *(f"does not look like {text}" for text in INNOCENT.values())]
