"""Where rules are registered and switched on. A new rule is a function with `@rule` and a section in defaults.toml."""
from datetime import timedelta
from types import SimpleNamespace

_REGISTERED = {}  # {name: (group, function, name of the smallest amount it applies to)}
NUMBERS = ("no", "one", "two", "three", "four", "five", "six", "seven", "eight", "nine", "ten", "eleven", "twelve")


def rule(group, name, at_least=None):
    """The rule is called with what its group knows, then its own settings, which include the country's. It returns a pair, or None when it does not apply.

    The pair is (points, reason) for a group that scores, and (kind of sign, reason) for a group that watches.
    `at_least` names the amount in [amounts] below which a payment, given first, is ignored.
    """
    def register(function):
        if name in _REGISTERED:
            raise ValueError(f"two rules are called {name}")
        _REGISTERED[name] = group, function, at_least
        return function
    return register


class Rulebook:
    """The rules that are switched on, each with its own settings."""

    def __init__(self, settings):
        if missing := _REGISTERED.keys() ^ settings.values["rules"].keys():
            raise ValueError(f"these need both a rule and a settings section: {', '.join(sorted(missing))}")
        self._groups = {}
        for name, (group, function, at_least) in _REGISTERED.items():
            if settings.values["rules"][name]["enabled"]:
                own = SimpleNamespace(**getattr(settings.rules, name)._asdict(), country=settings.country,
                                      customer_types=settings.customer_types)
                smallest = getattr(settings.amounts, at_least) * settings.country.small_units if at_least else None
                self._groups.setdefault(group, []).append((function, own, smallest))

    def ask(self, group, *known):
        """What every rule of the group says about this case."""
        return [answer for function, own, smallest in self._groups.get(group, ())
                if (smallest is None or known[0]["amount"] >= smallest) and (answer := function(*known, own))]


def within(then, now, hours):
    return then is not None and now - then < timedelta(hours=hours)


def words(number):
    return NUMBERS[number] if number < len(NUMBERS) else f"{number:,}"


def last(hours):
    """24 is "day", 72 is "three days", 5 is "five hours"."""
    if hours % 24:
        return "hour" if hours == 1 else f"{words(hours)} hours"
    return "day" if hours == 24 else f"{words(hours // 24)} days"


def spell(hours):
    """1 is "one hour", 3 is "three hours", 24 is "one day"."""
    number, unit = (hours, "hour") if hours % 24 else (hours // 24, "day")
    return f"{words(number)} {unit}{'' if number == 1 else 's'}"


def short(hours):
    """24 is "1 day", 72 is "3 days", 5 is "5 hours"."""
    number, unit = (hours, "hour") if hours % 24 else (hours // 24, "day")
    return f"{number} {unit}{'' if number == 1 else 's'}"
