"""Teaches the model from banks whose fraud is already known. Judge it only on banks it has not seen.

Go works out the facts. For each bank, first run in engine-go: build/trainingfacts <bank folder>
"""
import argparse
import json
import random
from concurrent.futures import ProcessPoolExecutor
from functools import partial
from pathlib import Path

from .environment import settings_file
from .model import Model, Tree
from .replay import fingerprints, went_through
from .score import known_fraud
from .settings import default_settings, load_settings

FACTS_FILE = "facts.jsonl"
HONEST_PER_BANK = 13_000
TREES = 150
SMALLEST_LEAF = 3


class FactsError(ValueError):
    """A bank's facts are missing, incomplete, or made with other settings."""


def examples(folder, settings_path=None, honest_per_bank=HONEST_PER_BANK):
    """(facts, is it fraud?) for one bank: every fraud, and a sample of the honest payments."""
    label, fraud, honest = known_fraud(folder), [], []
    for payment, facts in _with_facts(Path(folder), load_settings(settings_path)):
        answer = label(payment)
        if answer is not None:
            (fraud if answer else honest).append(facts)
    honest = random.Random(1).sample(honest, min(len(honest), honest_per_bank))
    return [(facts, 1) for facts in fraud] + [(facts, 0) for facts in honest]


def _with_facts(folder, settings):
    path, again = folder / FACTS_FILE, f"Run build/trainingfacts {folder} in engine-go"
    try:
        with open(path, encoding="utf-8") as handle:
            head, *lines = map(json.loads, handle)
        learned_with, files, names = dict(head["settings"]), dict(head["files"]), head["facts"]
        rows = [(line["payment"], dict(zip(names, line["facts"], strict=True))) for line in lines]
    except (OSError, KeyError, TypeError, ValueError) as error:
        raise FactsError(f"cannot read {path}: {type(error).__name__} {error}. {again}") from error
    if changed := settings.changed_since(learned_with):
        raise FactsError(f"{path} was made with other values of {', '.join(changed)}")
    now = fingerprints(folder)
    if changed := sorted(name for name in now.keys() | files.keys() if now.get(name) != files.get(name)):
        raise FactsError(f"{path} was made from another {', '.join(changed)}. {again}")
    payments = went_through(folder)
    if [payment for payment, _ in rows] != [payment["txn"] for payment in payments]:
        raise FactsError(f"{path} does not have the payments of this bank. {again}")
    return [(payment, facts) for payment, (_, facts) in zip(payments, rows)]


def _together(folders, banks):
    """Every bank's examples in one list. The model reads the facts by name and order, so all banks must have the same ones."""
    names = {folder: list(rows[0][0]) for folder, rows in zip(folders, banks) if rows}
    first = next(iter(names), None)
    for folder, here in names.items():
        if here != names[first]:
            differ = ", ".join(sorted(set(here) ^ set(names[first]))) or "their order"
            raise FactsError(f"{folder} and {first} have different facts: {differ}. Run build/trainingfacts again for both in engine-go")
    return [row for rows in banks for row in rows]


def learn(rows, settings=None, trees=TREES, smallest_leaf=SMALLEST_LEAF):
    from sklearn.ensemble import RandomForestClassifier
    if {answer for _, answer in rows} != {0, 1}:
        raise ValueError("the model needs both frauds and honest payments to learn from")
    names = list(rows[0][0])
    forest = RandomForestClassifier(trees, min_samples_leaf=smallest_leaf, class_weight="balanced_subsample", n_jobs=4, random_state=0)
    forest.fit([[facts[name] for name in names] for facts, _ in rows], [answer for _, answer in rows])
    return Model(names, [_plain(tree.tree_) for tree in forest.estimators_], (settings or default_settings()).read_by_model())


def _plain(tree):
    """scikit-learn's tree as lists. It writes -2 where a leaf has no fact or threshold."""
    leaf = tree.children_left == -1
    return Tree(tree.children_left.tolist(), tree.children_right.tolist(), [-1 if end else fact for end, fact in zip(leaf, tree.feature.tolist())],
                [0.0 if end else value for end, value in zip(leaf, tree.threshold.tolist())], tree.value[:, 0, 1].tolist())


def main():
    parser = argparse.ArgumentParser(prog="fraudengine.train", description=__doc__)
    parser.add_argument("--data", nargs="+", required=True, help="one folder for each bank")
    parser.add_argument("--out", default="model.json")
    parser.add_argument("--settings", default=settings_file(), help="your settings file")
    parser.add_argument("--honest-per-bank", type=int, default=HONEST_PER_BANK, help="honest payments to learn from")
    parser.add_argument("--trees", type=int, default=TREES)
    parser.add_argument("--smallest-leaf", type=int, default=SMALLEST_LEAF, help="fewest payments behind any answer")
    parser.add_argument("--at-once", type=int, default=5, help="how many banks to read at the same time")
    options = parser.parse_args()
    if options.honest_per_bank < 1:
        parser.error("--honest-per-bank must be at least 1")
    read = partial(examples, settings_path=options.settings, honest_per_bank=options.honest_per_bank)
    with ProcessPoolExecutor(options.at_once) as pool:
        try:
            rows = _together(options.data, list(pool.map(read, options.data)))
        except FactsError as error:
            raise SystemExit(f"error: {error}") from error
    learn(rows, load_settings(options.settings), options.trees, options.smallest_leaf).save(options.out)
    print(f"learned from {sum(answer for _, answer in rows):,} frauds and {sum(not a for _, a in rows):,} honest payments")


if __name__ == "__main__":
    main()
