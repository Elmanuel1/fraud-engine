"""The rules that hold in any country. Each is small, and its points and limits come from its settings."""
from datetime import timedelta

from .rulebook import last, rule, spell, within, words


@rule("phone", "new_phone")
def new_phone(payment, sender, own):
    if within(sender.new_devices.get(payment["device"]), payment["at"], own.within_hours):
        return own.points, f"phone was added in the last {last(own.within_hours)}"


@rule("phone", "password_reset")
def password_reset(payment, sender, own):
    if within(sender.password_reset, payment["at"], own.within_hours):
        return own.points, f"password was reset in the last {last(own.within_hours)}"


@rule("spending", "new_beneficiary", at_least="smallest_payment_amount")
def new_beneficiary(payment, sender, own):
    if within(sender.beneficiaries.get(payment["dest"]), payment["at"], own.within_hours):
        return own.points, "beneficiary was just added"


@rule("spending", "share_of_balance", at_least="smallest_payment_amount")
def share_of_balance(payment, sender, own):
    share = payment["amount"] / max(1, payment["balance"])
    if share > own.over_percent / 100:
        points = own.large_points if share > own.large_over_percent / 100 else own.points
        return points, f"sends {min(share, 1):.0%} of the balance"


@rule("amount", "unusual_amount", at_least="smallest_payment_amount")
def unusual_amount(payment, sender, own):
    if sender.payments >= own.after_payments and payment["amount"] > own.times_usual * sender.total / sender.payments:
        return own.points, f"more than {words(own.times_usual)} times the usual amount"


@rule("account", "reported")
def reported(links, own):
    if reports := links.get("reports", 0):
        points = own.repeat_points if reports >= own.repeat_from else own.points
        return points, f"received {reports} payment(s) reported as fraud"


@rule("account", "watchlist")
def watchlist(links, own):
    if links.get("watchlisted"):
        return own.points, "is on the national fraud watchlist"


@rule("account", "phone_with_reported")
def phone_with_reported(links, own):
    if others := links.get("phone_with_reported"):
        return own.points, f"shares a phone with {others} reported account(s)"


@rule("account", "owner_with_reported")
def owner_with_reported(links, own):
    if others := links.get("owner_with_reported"):
        return own.points, f"has the same owner as {others} reported account(s)"


@rule("account", "money_from_reported")
def money_from_reported(links, own):
    if others := links.get("money_from_reported"):
        return own.points, f"was passed money by {others} reported account(s)"


@rule("account", "destination_with_reported")
def destination_with_reported(links, own):
    if others := links.get("destination_with_reported"):
        return own.points, f"sends money on to the same place as {others} reported account(s)"


@rule("account", "moves_money_fast")
def moves_money_fast(links, own):
    if hours := links.get("moves_money_fast"):
        return own.points, f"most money leaves within {spell(hours)} of arriving"


@rule("reported_phone", "reported_phone")
def reported_phone(users, own):
    if users:
        return own.points, "phone is also used by a reported account"


@rule("watched", "watched_sender")
def watched_sender(payment, case, own):
    """Extra care with money leaving soon after a warning sign."""
    if case and own.signs & case.signs.keys() and within(case.watched_from, payment["at"], own.within_hours):
        return own.points, f"sender had a warning sign in the last {last(own.within_hours)}"


@rule("ring", "ring")
def ring(links, own):
    """A ring never adds to a score."""
    members, kinds = links.get("ring", ((), ()))
    if len(members) >= own.least_members and len(kinds) >= own.least_kinds_of_link:
        return "RING", f"tied to {len(members)} other suspicious accounts by {' and '.join(sorted(kinds))}"


@rule("incoming", "new_account_shares_phone", at_least="smallest_incoming_amount")
def new_account_shares_phone(payment, receiver, shares_phone, records_start, own):
    if shares_phone and payment["at"] - receiver.opened_at < timedelta(days=own.newer_than_days):
        return "NEW_ACCOUNT", "new account shares a phone and received a large payment"


@rule("incoming", "dormant", at_least="smallest_incoming_amount")
def dormant(payment, receiver, shares_phone, records_start, own):
    quiet_since = receiver.last_payment or max(receiver.opened_at, records_start)
    if payment["at"] - quiet_since >= timedelta(days=own.quiet_days):
        return "DORMANT", "dormant account received a large payment"


@rule("payer", "risky_payer", at_least="smallest_payment_amount")
def risky_payer(payment, points, own):
    """A payment that is unusual for the customer making it is a warning about the account it goes to.

    The points are for the sender's behaviour only: what the graph knows about the receiver is a separate sign.
    """
    if points >= own.from_points:
        return "RISKY_PAYER", "received a payment that was unusual for its sender"
