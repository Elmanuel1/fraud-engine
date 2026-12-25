"""The engine's settings: our defaults, with the bank's own file on top. Every value is checked before anything runs."""
import hashlib
import json
import tomllib
from collections import namedtuple
from dataclasses import dataclass
from functools import cache
from pathlib import Path
from types import MappingProxyType
from zoneinfo import ZoneInfo

DEFAULTS = Path(__file__).with_name("defaults.toml")
KINDS_OF_SIGN = {"REPORT", "WATCHLIST", "RING", "CHILD_OWNER", "NEW_ACCOUNT", "DORMANT", "RISKY_PAYER"}
NOT_READ_BY_MODEL = ("decisions", "learned_model", "second_opinion")
MOST_PATHS = 100_000  # that the money trail may follow from one account, because every payment waits for it

# The safe range of a setting, from the first ending that fits its name
RANGES = [("decisions.verify_at", 10, 100), ("decisions.hold_at", 30, 100), ("decisions.block_at", 50, 100),
          ("decisions.hold_hours", 1, 72),
          ("learned_model.warn_percent", 1, 100), ("learned_model.agree_percent", 10, 100),
          ("learned_model.stop_percent", 30, 100), ("money_trail.steps", 1, 5), ("money_trail.widest", 1, 200),
          ("money_chain.most_percent", 100, 200),
          ("graph.recent_payments", 10, 1_000), ("graph.links_of_each_kind", 1, 50), ("graph.largest_ring", 2, 500),
          ("points", 0, 100), ("percent", 0, 100), ("hours", 1, 24 * 90), ("days", 1, 366), ("years", 1, 100),
          ("payment_pattern.steadying_amount", 1, 1_000_000_000), ("amount", 0, 1_000_000_000), ("", 1, 1_000)]


class SettingsError(ValueError):
    """A setting is misspelled, of the wrong type or outside its safe range."""


@dataclass(frozen=True)
class Settings:
    values: MappingProxyType
    version: str  # the same values always give the same version
    sections: tuple

    def __getattr__(self, name):
        try:
            return getattr(object.__getattribute__(self, "sections"), name)
        except AttributeError:
            raise AttributeError(f"no settings section called {name}") from None

    def read_by_model(self):
        """{name: value} of everything that changes the numbers a learned model reads."""
        return {name: list(value) if isinstance(value, tuple) else value for name, value in _flat(self.values) if name.split(".")[0] not in NOT_READ_BY_MODEL}

    def changed_since(self, earlier):
        """Names of what is different now from an earlier read_by_model()."""
        now = self.read_by_model()
        return sorted(name for name in now.keys() | earlier.keys() if now.get(name) != earlier.get(name))


def load_settings(path=None):
    """The defaults, changed by the file at `path` when one is given."""
    if not path:
        return default_settings()
    try:
        with open(path, "rb") as handle:
            return with_changes(tomllib.load(handle))
    except (OSError, tomllib.TOMLDecodeError) as error:
        raise SettingsError(f"cannot read the settings file {path}: {error}") from error


@cache
def default_settings():
    return with_changes({})


def with_changes(changes):
    with open(DEFAULTS, "rb") as handle:
        values = tomllib.load(handle)
    problems = _merge(values, changes)
    problems = problems or _out_of_range(values) + _contradictions(values)
    if problems:
        raise SettingsError("; ".join(problems))
    version = hashlib.sha256(json.dumps(values, sort_keys=True).encode()).hexdigest()[:12]
    return Settings(_read_only(values), version, _freeze("Settings", values))


def rules_that_stop_alone(settings):
    """Names of rules whose points reach the stop level without any other sign."""
    return [name for name, rule in settings.values["rules"].items() if rule["enabled"]
            and max((value for key, value in rule.items() if key in ("points", "repeat_points", "large_points")),
                    default=0) >= settings.decisions.hold_at]


def _merge(values, changes, where=""):
    problems = []
    for key, new in changes.items():
        name, old = f"{where}{key}", values.get(key)
        if old is None:
            problems.append(f"{name} is not a setting")
        elif isinstance(old, dict) and isinstance(new, dict):
            problems += _merge(old, new, f"{name}.")
        elif type(new) is not type(old) or isinstance(new, list) and any(type(item) is not str for item in new):
            problems.append(f"{name} must be {_kind(old)}, not {new!r}")
        else:
            values[key] = new
    return problems


def _kind(value):
    return {bool: "true or false", int: "a whole number", str: "text", list: "a list of texts", dict: "a section"}[type(value)]


def _flat(values, where=""):
    for key, value in values.items():
        if isinstance(value, (dict, MappingProxyType)):
            yield from _flat(value, f"{where}{key}.")
        else:
            yield f"{where}{key}", value


def _out_of_range(values):
    problems = []
    for name, value in _flat(values):
        if type(value) is int:
            _, low, high = next(limit for limit in RANGES if name.endswith(limit[0]))
            if not low <= value <= high:
                problems.append(f"{name} must be from {low:,} to {high:,}, not {value:,}")
        elif name.endswith("signs"):
            problems += [f"{name}: {sign!r} is not a kind of sign" for sign in value if sign not in KINDS_OF_SIGN]
        elif name.endswith("time_zone") and not _is_time_zone(value):
            problems.append(f"{name}: {value!r} is not a time zone")
    return problems


def _is_time_zone(name):
    try:
        ZoneInfo(name)
    except (KeyError, OSError, ValueError):
        return False
    return True


def _contradictions(values):
    """Values that are fine alone but make no sense together."""
    balance, cap = values["rules"]["share_of_balance"], values["rules"]["new_phone_after_cap"]
    in_order = [("decisions.verify_at, hold_at and block_at", [values["decisions"][k] for k in ("verify_at", "hold_at", "block_at")]),
                ("learned_model.warn_percent, agree_percent and stop_percent",
                 [values["learned_model"][k] for k in ("warn_percent", "agree_percent", "stop_percent")]),
                ("rules.share_of_balance.over_percent and large_over_percent", [balance["over_percent"], balance["large_over_percent"]]),
                ("country.new_phone_cap_hours and rules.new_phone_after_cap.within_hours",
                 [values["country"]["new_phone_cap_hours"], cap["within_hours"]]),
                ("payment_history.short_window_hours, long_window_hours and days",
                 [values["payment_history"]["short_window_hours"], values["payment_history"]["long_window_hours"],
                  24 * values["payment_history"]["days"]]),
                ("payment_pattern.days and money_trail.days", [values["payment_pattern"]["days"], values["money_trail"]["days"]]),
                ("second_opinion.recent_days and history_days",
                 [values["second_opinion"]["recent_days"], values["second_opinion"]["history_days"]])]
    problems = [f"{names} must go up in that order, not {numbers}" for names, numbers in in_order
                if any(a >= b for a, b in zip(numbers, numbers[1:]))]
    trail = values["money_trail"]
    if (paths := trail["widest"] ** trail["steps"]) > MOST_PATHS:
        problems.append(f"money_trail.widest and steps must give at most {MOST_PATHS:,} paths, not {paths:,}")
    return problems


def _read_only(values):
    return MappingProxyType({key: _read_only(value) if isinstance(value, dict) else tuple(value) if isinstance(value, list) else value
                             for key, value in values.items()})


def _freeze(name, values):
    parts = {key: _freeze(key, value) if isinstance(value, dict) else frozenset(value) if isinstance(value, list) else value
             for key, value in values.items()}
    return namedtuple(name, parts)(**parts)
