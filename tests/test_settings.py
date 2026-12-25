import gc
import os
import tempfile
import unittest
import weakref
from datetime import datetime, timedelta
from pathlib import Path
from unittest import mock

from fraudengine.engine import Engine
from fraudengine.environment import opinion_service, settings_file
from fraudengine.learning import LearningEngine
from fraudengine.model import Model
from fraudengine.rulebook import Rulebook, last, rule, short, spell
from fraudengine.settings import SettingsError, default_settings, load_settings, rules_that_stop_alone, with_changes

NOON = datetime(2026, 8, 1, 12)


def paid(txn, source, dest, amount, **extra):
    return {"txn": txn, "at": NOON, "source": source, "dest": dest, "amount": amount, "kind": "TRANSFER", "device": "",
            "balance": 10_000_000_00, **extra}


def swapped(settings, days=0, amount=50_000_00):
    engine = Engine(settings=settings)
    engine.on_event({"at": NOON - timedelta(days=days), "account": "A", "kind": "SIM_SWAPPED", "device": "", "beneficiary": ""})
    return engine.decide(paid("1", "A", "B", amount))


class LoadingTest(unittest.TestCase):
    def load(self, text):
        with tempfile.TemporaryDirectory() as folder:
            path = Path(folder) / "bank.toml"
            path.write_text(text)
            return load_settings(path)

    def refused(self, text):
        with self.assertRaises(SettingsError) as caught:
            self.load(text)
        return str(caught.exception)

    def test_a_bank_writes_only_what_it_changes(self):
        settings = self.load("[decisions]\nhold_at = 70\n[rules.sim_swap]\npoints = 40\n")
        self.assertEqual((settings.decisions.hold_at, settings.decisions.block_at), (70, 90))
        self.assertEqual((settings.rules.sim_swap.points, settings.rules.sim_swap.within_hours), (40, 72))
        self.assertEqual(default_settings().decisions.hold_at, 60)

    def test_mistakes_are_refused_with_the_name_of_the_setting(self):
        for text, expected in (("[decisions]\nhold = 70", "decisions.hold is not a setting"),
                               ("[rules.sim_swop]\npoints = 1", "rules.sim_swop is not a setting"),
                               ("[decisions]\nhold_at = '70'", "decisions.hold_at must be a whole number"),
                               ("[decisions]\nhold_at = true", "decisions.hold_at must be a whole number"),
                               ("[decisions]\nhold_at = 5\nverify_at = 4", "decisions.hold_at must be from 30 to 100"),
                               ("[decisions]\nverify_at = 80", "must go up in that order"),
                               ("[review]\nstrong_signs = ['RINGS']", "'RINGS' is not a kind of sign"),
                               ("[country]\ntime_zone = 'Lagos'", "country.time_zone: 'Lagos' is not a time zone"),
                               ("[country]\ntime_zone = ''", "country.time_zone: '' is not a time zone"),
                               ("[money_chain]\nmost_percent = 99", "money_chain.most_percent must be from 100 to 200"),
                               ("[customer_types]\nbusiness = [1]", "customer_types.business must be a list of texts"),
                               ("[review]\nstrong_signs = [['REPORT']]", "review.strong_signs must be a list of texts"),
                               ("[payment_pattern]\nsteadying_amount = 0", "payment_pattern.steadying_amount must be from 1 to"),
                               ("[money_trail]\nsteps = 5", "must give at most 100,000 paths, not 9,765,625"),
                               ("rules = 5", "rules must be a section"), ("[decisions", "cannot read the settings file")):
            self.assertIn(expected, self.refused(text), text)

    def test_a_missing_file_is_refused(self):
        with self.assertRaises(SettingsError):
            load_settings("/nowhere/bank.toml")

    def test_settings_cannot_be_changed_after_loading(self):
        with self.assertRaises(AttributeError):
            default_settings().decisions.hold_at = 10
        with self.assertRaises(TypeError):
            default_settings().values["rules"]["sim_swap"]["enabled"] = False
        default_settings().read_by_model()["review.strong_signs"].clear()
        self.assertTrue(default_settings().read_by_model()["review.strong_signs"])

    def test_the_version_follows_the_values_and_is_on_every_decision(self):
        same, other = with_changes({"decisions": {"hold_at": 60}}), with_changes({"decisions": {"hold_at": 61}})
        self.assertEqual(same.version, default_settings().version)
        self.assertNotEqual(other.version, same.version)
        self.assertEqual(Engine(settings=other).decide(paid("1", "A", "B", 100)).settings, other.version)

    def test_a_rule_strong_enough_to_stop_a_payment_alone_is_named(self):
        self.assertEqual(rules_that_stop_alone(default_settings()), [])
        self.assertEqual(rules_that_stop_alone(with_changes({"rules": {"watchlist": {"points": 60}}})), ["watchlist"])


class EffectTest(unittest.TestCase):
    def test_points_time_and_the_wording_follow_the_settings(self):
        settings = with_changes({"rules": {"sim_swap": {"points": 45, "within_hours": 120}}})
        decision = swapped(settings, days=4)
        self.assertEqual((decision.score, decision.reasons), (45, ["SIM was swapped in the last five days"]))
        self.assertEqual(swapped(default_settings(), days=4).score, 0)

    def test_a_rule_can_be_switched_off(self):
        self.assertEqual(swapped(default_settings()).score, 20)
        self.assertEqual(swapped(with_changes({"rules": {"sim_swap": {"enabled": False}}})).score, 0)

    def test_every_rule_can_be_switched_off(self):
        everything = with_changes({"rules": {name: {"enabled": False} for name in default_settings().values["rules"]}})
        engine = Engine(settings=everything)
        engine.on_customer("B", NOON - timedelta(days=1), "business", NOON - timedelta(days=4000), "1")
        engine.on_watchlist("B", NOON)
        engine.on_paid(paid("1", "A", "B", 5_000_000_00))
        self.assertEqual((engine.decide(paid("2", "A", "B", 5_000_000_00)).score, engine.cases.by_account), (0, {}))

    def test_the_decision_levels_follow_the_settings(self):
        levels = with_changes({"decisions": {"verify_at": 15}})
        self.assertEqual([swapped(s).action for s in (default_settings(), levels)], ["ALLOW", "VERIFY"])

    def test_the_two_smallest_amounts_are_separate(self):
        settings = with_changes({"amounts": {"smallest_payment_amount": 60_000}})
        self.assertEqual((swapped(settings).score, settings.amounts.smallest_incoming_amount), (0, 20_000))

    def test_another_currency(self):
        settings = with_changes({"country": {"currency": "KD ", "small_units": 1000}, "rules": {"new_account_large_payment": {"from_amount": 50_000}}})
        engine = Engine(settings=settings)
        engine.on_customer("B", NOON - timedelta(days=1))
        engine.on_paid(paid("1", "A", "B", 49_999_000))
        self.assertEqual(engine.cases.by_account, {})
        engine.on_paid(paid("2", "C", "B", 50_000_000))
        self.assertEqual(engine.cases.by_account["B"].reasons, ["received over KD 50,000 within a week of opening"])

    def test_what_the_bank_calls_a_business_account(self):
        engine = Engine(settings=with_changes({"customer_types": {"business": ["SME"]}}))
        engine.on_customer("B", NOON - timedelta(days=90), "SME", NOON - timedelta(days=4000))
        engine.on_paid(paid("1", "A", "B", 50_000_00))
        self.assertIn("CHILD_OWNER", engine.cases.by_account["B"].signs)

    def test_how_many_signs_send_an_account_to_a_person(self):
        engine = Engine(settings=with_changes({"review": {"signs_needed": 1}}))
        engine.on_watchlist("B", NOON)
        self.assertEqual(len(engine.cases.review_queue()), 1)


class MemoryTest(unittest.TestCase):
    def test_a_finished_graph_is_released_at_once(self):
        gc.disable()
        self.addCleanup(gc.enable)
        engine = Engine()
        graph = weakref.ref(engine.graph)
        del engine
        self.assertIsNone(graph())


class RulebookTest(unittest.TestCase):
    def test_a_new_rule_needs_only_a_function_and_its_settings(self):
        with mock.patch.dict("fraudengine.rulebook._REGISTERED"):
            @rule("amount", "round_amount")
            def round_amount(payment, sender, own):
                return (own.points, "round amount") if payment["amount"] % 100_000_00 == 0 else None

            with self.assertRaisesRegex(ValueError, "round_amount"):
                Rulebook(default_settings())
            settings = with_rule("round_amount", {"enabled": True, "points": 12})
            decision = Engine(settings=settings).decide(paid("1", "A", "B", 100_000_00))
            self.assertEqual((decision.score, decision.reasons), (12, ["round amount"]))

    def test_time_in_words(self):
        self.assertEqual([last(h) for h in (1, 3, 24, 72, 36)], ["hour", "three hours", "day", "three days", "36 hours"])
        self.assertEqual([spell(h) for h in (1, 3, 24)], ["one hour", "three hours", "one day"])
        self.assertEqual([short(h) for h in (1, 3, 24, 168)], ["1 hour", "3 hours", "1 day", "7 days"])


def with_rule(name, own):
    """Settings as they would be if defaults.toml had one more section."""
    text = "\n".join(f"{key} = {str(value).lower()}" for key, value in own.items())
    with tempfile.TemporaryDirectory() as folder:
        path = Path(folder) / "defaults.toml"
        path.write_text(Path(__import__("fraudengine.settings").settings.DEFAULTS).read_text() + f"\n[rules.{name}]\n{text}\n")
        with mock.patch("fraudengine.settings.DEFAULTS", path):
            return with_changes({})


class ModelTest(unittest.TestCase):
    def model(self, names=()):
        return Model(list(names), [], default_settings().read_by_model())

    def test_a_model_warns_when_it_learned_with_other_points_but_not_other_levels(self):
        with self.assertNoLogs():
            LearningEngine(self.model(), with_changes({"decisions": {"hold_at": 70}}))
        with self.assertLogs() as logs:
            LearningEngine(self.model(), with_changes({"rules": {"sim_swap": {"points": 25}}}))
        self.assertIn("rules.sim_swap.points", logs.output[0])

    def test_a_model_never_reads_a_number_made_over_another_time(self):
        engine = LearningEngine(settings=with_changes({"payment_pattern": {"days": 5}}))
        engine.decide(paid("1", "A", "B", 100))
        with self.assertRaisesRegex(ValueError, "new payers in 3 days"):
            self.model(["receiver new payers in 3 days"]).probability(engine.last_facts)


class EnvironmentTest(unittest.TestCase):
    def service(self, **variables):
        with mock.patch.dict(os.environ, variables, clear=True):
            return opinion_service()

    def test_missing_and_empty_variables_give_the_defaults(self):
        self.assertEqual(self.service(), self.service(FRAUD_OPINION_RETRIES="", FRAUD_OPINION_URL=""))
        self.assertEqual((self.service().retries, self.service().timeout), (4, 30))
        with mock.patch.dict(os.environ, {"FRAUD_SETTINGS_FILE": ""}):
            self.assertIsNone(settings_file())

    def test_values_are_used_and_mistakes_refused(self):
        self.assertEqual(self.service(FRAUD_OPINION_RETRIES="2", FRAUD_OPINION_URL="http://localhost:9").retries, 2)
        for name, value in (("RETRIES", "abc"), ("RETRIES", "99"), ("TIMEOUT", "0"), ("TIMEOUT", "nan"), ("URL", "http://example.com")):
            with self.assertRaisesRegex(ValueError, f"FRAUD_OPINION_{name}"):
                self.service(**{f"FRAUD_OPINION_{name}": value})

    def test_the_key_is_never_printed(self):
        self.assertNotIn("SECRET", repr(self.service(OPENROUTER_API_KEY="SECRET")))


if __name__ == "__main__":
    unittest.main()
