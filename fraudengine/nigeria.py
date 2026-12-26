"""Warning signs from how fraud works in Nigeria: SIM swaps, raised limits, the 24-hour cap, loans and borrowed identities."""
from datetime import timedelta

from .rulebook import last, rule, within

YEAR = timedelta(days=365.25)


@rule("control", "sim_swap", at_least="smallest_payment_amount")
def sim_swap(payment, sender, own):
    if within(sender.sim_swapped, payment["at"], own.within_hours):
        return own.points, f"SIM was swapped in the last {last(own.within_hours)}"


@rule("control", "limit_raised", at_least="smallest_payment_amount")
def limit_raised(payment, sender, own):
    if within(sender.limit_raised, payment["at"], own.within_hours):
        return own.points, f"transfer limit was raised in the last {last(own.within_hours)}"


@rule("control", "new_phone_after_cap", at_least="smallest_payment_amount")
def new_phone_after_cap(payment, sender, own):
    added, cap = sender.new_devices.get(payment["device"]), own.country.new_phone_cap_hours
    if (within(added, payment["at"], own.within_hours) and not within(added, payment["at"], cap)
            and payment["amount"] > own.over_balance_percent / 100 * payment["balance"]):
        return own.points, f"large payment soon after a new phone's {cap}-hour cap ended"


@rule("control", "loan_sent_out", at_least="smallest_payment_amount")
def loan_sent_out(payment, sender, own):
    if sender.loan:
        borrowed_at, borrowed = sender.loan
        if within(borrowed_at, payment["at"], own.within_hours) and payment["amount"] * 100 >= borrowed * own.loan_percent:
            return own.points, f"sends out a loan taken in the last {last(own.within_hours)}"


@rule("incoming", "new_account_large_payment", at_least="smallest_incoming_amount")
def new_account_large_payment(payment, receiver, shares_phone, records_start, own):
    if (payment["amount"] >= own.from_amount * own.country.small_units
            and payment["at"] - receiver.opened_at < timedelta(days=own.newer_than_days)):
        return "NEW_ACCOUNT", f"received over {own.country.currency}{_brief(own.from_amount)} within {_span(own.newer_than_days)} of opening"


@rule("incoming", "child_owner", at_least="smallest_incoming_amount")
def child_owner(payment, receiver, shares_phone, records_start, own):
    adult = own.country.adult_years
    if receiver.segment in own.customer_types.business and receiver.born and payment["at"] - receiver.born < adult * YEAR:
        return "CHILD_OWNER", f"business account whose owner is under {adult}"


@rule("background", "many_accounts", at_least="smallest_incoming_amount")
def many_accounts(payment, receiver, accounts_held, own):
    if accounts_held >= own.from_accounts:
        return "MANY_ACCOUNTS", f"owner holds {accounts_held} accounts here"


@rule("background", "outgrown_student", at_least="smallest_incoming_amount")
def outgrown_student(payment, receiver, accounts_held, own):
    if receiver.segment not in own.customer_types.student:
        return None
    since, years = (receiver.born, own.finished_by_years) if receiver.born else (receiver.opened_at, own.account_years)
    if payment["at"] - since > years * YEAR:
        return "OUTGROWN", "student account whose owner should have finished studying"


def _brief(amount):
    return f"{amount // 1_000_000}m" if amount % 1_000_000 == 0 and amount else f"{amount:,}"


def _span(days):
    return "a week" if days == 7 else "a day" if days == 1 else f"{days} days"
