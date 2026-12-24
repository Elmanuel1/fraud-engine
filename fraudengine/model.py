"""The trained model: a forest of small decision trees, kept as plain JSON that Go reads too."""
import json
import logging
import math
from array import array
from collections import namedtuple

# One list for each question, with one entry for each node. A leaf has no left or right (-1) and no fact (-1).
Tree = namedtuple("Tree", "left right fact threshold fraud")
PARTS = {"facts", "learned_with", "trees"}


class ModelError(ValueError):
    """A model file is missing, broken or not a model."""


class Model:
    """The names of the numbers the trees read, in order, the trees, and the settings those numbers were made with."""

    def __init__(self, names, trees, learned_with):
        self.names, self.trees, self.learned_with = names, trees, learned_with

    def probability(self, facts):
        if missing := [name for name in self.names if name not in facts]:
            raise ValueError(f"train the model again: these settings no longer give it {', '.join(missing)}")
        numbers, total = array("f", [facts[name] for name in self.names]), 0.0  # "f": scikit-learn learned from 32-bit numbers
        for tree in self.trees:  # not sum(), which rounds in another way than scikit-learn and Go
            total += _answer(tree, numbers)
        return total / len(self.trees)

    def check(self, settings):
        """Other settings make other numbers. The model still works, but nobody has tested how well."""
        now = settings.read_by_model()
        changed = sorted(name for name in now.keys() | self.learned_with.keys() if now.get(name) != self.learned_with.get(name))
        if changed:
            logging.warning("Train the model again: it learned with other values of %s", ", ".join(changed))

    def save(self, path):
        content = {"facts": self.names, "learned_with": self.learned_with, "trees": [tree._asdict() for tree in self.trees]}
        with open(path, "w", encoding="utf-8") as handle:
            json.dump(content, handle, allow_nan=False, separators=(",", ":"))


def load_model(path):
    try:
        with open(path, encoding="utf-8") as handle:
            content = json.load(handle)
        if set(content) != PARTS:
            raise ValueError(f"it must have {', '.join(sorted(PARTS))} and nothing else")
        model = Model(content["facts"], [Tree(**tree) for tree in content["trees"]], content["learned_with"])
        _check(model)
    except (OSError, TypeError, ValueError) as error:
        raise ModelError(f"cannot use the model file {path}: {error}") from error
    return model


def _answer(tree, numbers):
    node = 0
    while tree.left[node] > 0:
        node = tree.left[node] if numbers[tree.fact[node]] <= tree.threshold[node] else tree.right[node]
    return tree.fraud[node]


def _check(model):
    if not model.names or len(set(model.names)) != len(model.names):
        raise ValueError("the facts must have names, each used once")
    if not model.trees:
        raise ValueError("it has no trees")
    for number, tree in enumerate(model.trees, 1):
        if not tree.left or len({len(part) for part in tree}) != 1:
            raise ValueError(f"tree {number} is incomplete")
        for node, parts in enumerate(zip(*tree)):
            if not _sound(node, len(tree.left), len(model.names), *parts):
                raise ValueError(f"tree {number} is broken at node {node}")


def _sound(node, nodes, facts, left, right, fact, threshold, fraud):
    """Children come after their parent, so a walk down the tree always ends."""
    if any(type(number) is not int for number in (left, right, fact)):
        return False
    numbers = math.isfinite(threshold) and 0 <= fraud <= 1
    if left == right == fact == -1:
        return numbers
    return numbers and node < left < nodes and node < right < nodes and 0 <= fact < facts
