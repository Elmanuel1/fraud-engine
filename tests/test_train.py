"""Go writes the facts of this bank, and its own test checks that it still writes exactly this file."""
import contextlib
import io
import json
import random
import shutil
import tempfile
import unittest
from array import array
from pathlib import Path
from unittest import mock

from fraudengine.learning import LearningEngine
from fraudengine.replay import replay
from fraudengine.score import known_fraud
from fraudengine.train import FactsError, examples, main

BANK = Path(__file__).parents[1] / "engine-go/cmd/trainingfacts/testdata/bank"


def rounded(facts):
    return dict(zip(facts, array("f", facts.values())))


class GoFactsTest(unittest.TestCase):
    def test_they_give_the_same_examples_as_pythons_own_facts(self):
        engine, label, fraud, honest = LearningEngine(), known_fraud(BANK), [], []
        for payment, _ in replay(BANK, engine):
            if (answer := label(payment)) is not None:
                (fraud if answer else honest).append(rounded(engine.last_facts))
        self.assertGreater(len(fraud), 50)
        for most in (1_000, 100_000):
            expected = random.Random(1).sample(honest, min(len(honest), most))
            got = [(rounded(facts), answer) for facts, answer in examples(BANK, honest_per_bank=most)]
            self.assertEqual(got, [(facts, 1) for facts in fraud] + [(facts, 0) for facts in expected])


class RefusedFactsTest(unittest.TestCase):
    def setUp(self):
        folder = tempfile.TemporaryDirectory()
        self.addCleanup(folder.cleanup)
        self.bank = Path(folder.name) / "bank"
        shutil.copytree(BANK, self.bank)
        self.facts = self.bank / "facts.jsonl"
        self.lines = self.facts.read_text().splitlines(keepends=True)

    def refused(self, why, **options):
        with self.assertRaisesRegex(FactsError, why):
            examples(self.bank, **options)

    def test_a_file_made_with_other_settings_names_them(self):
        chosen = self.bank / "bank.toml"
        chosen.write_text("[money_chain]\nwithin_hours = 24\n[rules.sim_swap]\npoints = 25\n")
        self.refused(r"other values of money_chain.within_hours, rules.sim_swap.points$", settings_path=chosen)

    def test_settings_the_facts_do_not_depend_on_may_differ(self):
        chosen = self.bank / "bank.toml"
        chosen.write_text("[decisions]\nhold_at = 65\n")
        self.assertEqual(examples(self.bank, chosen), examples(self.bank))

    def test_a_setting_only_one_of_them_has_is_named(self):
        head = json.loads(self.lines[0])
        head["settings"]["old.setting"] = head["settings"].pop("money_chain.within_hours")
        self.facts.write_text(json.dumps(head) + "\n" + "".join(self.lines[1:]))
        self.refused("other values of money_chain.within_hours, old.setting$")

    def test_other_payments_than_the_banks_are_refused(self):
        head, first, second, *rest = self.lines
        for lines in ([head, first, second, *rest[:-1]], [head, second, first, *rest], [*self.lines, first], [head]):
            self.facts.write_text("".join(lines))
            self.refused("does not have the payments of this bank")

    def test_a_bank_that_changed_since_is_refused(self):
        events = self.bank / "events.csv"
        events.write_text(events.read_text().replace("SIM_SWAPPED", "LIMIT_RAISED", 1))
        (self.bank / "watchlist.csv").unlink()
        self.refused("made from another events.csv, watchlist.csv. Run build/trainingfacts")

    def test_a_line_without_all_its_parts_is_refused(self):
        head, first, *rest = self.lines
        short = json.loads(first)
        short["facts"].pop()
        old = {name: part for name, part in json.loads(head).items() if name != "files"}
        empty = [json.dumps(json.loads(head) | {name: None}) + "\n" for name in ("settings", "files", "facts")]
        for lines in (*([line, first, *rest] for line in empty), [head, json.dumps(short) + "\n", *rest], [head, "{}\n", *rest], [head, "7\n", *rest], [json.dumps(old) + "\n", first, *rest]):
            self.facts.write_text("".join(lines))
            self.refused("cannot read .*facts.jsonl.*Run build/trainingfacts")

    def test_a_missing_empty_or_half_written_file_is_refused(self):
        for text in ("", "".join(self.lines)[:-40]):
            self.facts.write_text(text)
            self.refused("cannot read .*facts.jsonl.*Run build/trainingfacts")
        self.facts.unlink()
        self.refused("cannot read .*facts.jsonl.*Run build/trainingfacts")

    def test_banks_with_different_facts_are_named(self):
        head, *rest = map(json.loads, self.lines)
        fewer = [head | {"facts": head["facts"][:-1]}, *(line | {"facts": line["facts"][:-1]} for line in rest)]
        turned = [head | {"facts": head["facts"][::-1]}, *(line | {"facts": line["facts"][::-1]} for line in rest)]
        out = self.bank / "model.json"
        for lines, why in ((fewer, head["facts"][-1]), (turned, "their order")):
            self.facts.write_text("".join(json.dumps(line) + "\n" for line in lines))
            for banks in ([BANK, self.bank], [self.bank, BANK]):
                with (self.subTest(why=why, first=banks[0]), mock.patch("sys.argv", ["train", "--data", *map(str, banks), "--out", str(out)]),
                      self.assertRaisesRegex(SystemExit, f"error: {banks[1]} and {banks[0]} have different facts: {why}\\. Run")):
                    main()
        self.assertFalse(out.exists())

    def test_the_trainer_stops_without_writing_a_model(self):
        self.facts.unlink()
        out = self.bank / "model.json"
        with (mock.patch("sys.argv", ["train", "--data", str(self.bank), "--out", str(out)]), contextlib.redirect_stdout(io.StringIO()),
              self.assertRaisesRegex(SystemExit, "error: cannot read")):
            main()
        self.assertFalse(out.exists())


if __name__ == "__main__":
    unittest.main()
