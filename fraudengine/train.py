"""Teaches the model from banks whose fraud is already known. Judge it only on banks it has not seen."""
import argparse
import random
from concurrent.futures import ProcessPoolExecutor
from functools import partial

from .environment import settings_file
from .learning import LearningEngine
from .model import Model, Tree
from .replay import replay
from .score import known_fraud
from .settings import default_settings, load_settings

HONEST_PER_BANK = 13_000
TREES = 150
SMALLEST_LEAF = 3


def examples(folder, settings_path=None, honest_per_bank=HONEST_PER_BANK):
    """(facts, is it fraud?) for one bank: every fraud, and a sample of the honest payments."""
    engine, label = LearningEngine(settings=load_settings(settings_path)), known_fraud(folder)
    fraud, honest = [], []
    for payment, _ in replay(folder, engine):
        answer = label(payment)
        if answer is not None:
            (fraud if answer else honest).append(engine.last_facts)
    honest = random.Random(1).sample(honest, min(len(honest), honest_per_bank))
    return [(facts, 1) for facts in fraud] + [(facts, 0) for facts in honest]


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
        rows = [row for bank in pool.map(read, options.data) for row in bank]
    learn(rows, load_settings(options.settings), options.trees, options.smallest_leaf).save(options.out)
    print(f"learned from {sum(answer for _, answer in rows):,} frauds and {sum(not a for _, a in rows):,} honest payments")


if __name__ == "__main__":
    main()
