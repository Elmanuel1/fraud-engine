import contextlib
import io
import json
import tempfile
import unittest
from pathlib import Path
from unittest import mock

import numpy

from fraudengine.model import ModelError, load_model
from fraudengine.train import _plain, learn, main


def content(**changes):
    """One question about the fact "a": 2 or less is 10% fraud, more is 80%."""
    tree = {"left": [1, -1, -1], "right": [2, -1, -1], "fact": [0, -1, -1], "threshold": [2.0, 0.0, 0.0], "fraud": [0.5, 0.1, 0.8]}
    return {"facts": ["a"], "learned_with": {}, "trees": [tree | changes]}


class ModelFileTest(unittest.TestCase):
    def setUp(self):
        folder = tempfile.TemporaryDirectory()
        self.addCleanup(folder.cleanup)
        self.path = Path(folder.name) / "model.json"

    def load(self, value):
        self.path.write_text(value if isinstance(value, str) else json.dumps(value))
        return load_model(self.path)

    def test_the_limit_itself_goes_left(self):
        model = self.load(content())
        self.assertEqual([model.probability({"a": value}) for value in (2, 2.1)], [0.1, 0.8])

    def test_a_broken_file_is_refused(self):
        broken = {
            "no facts": content() | {"facts": []}, "a fact named twice": content() | {"facts": ["a", "a"]},
            "no trees": content() | {"trees": []}, "a part too many": content() | {"more": 1}, "a part missing": {"facts": ["a"]},
            "an empty tree": content(left=[], right=[], fact=[], threshold=[], fraud=[]), "a short list": content(fraud=[0.5]),
            "a child before its parent": content(left=[0, -1, -1]), "a child outside the tree": content(right=[3, -1, -1]),
            "half a leaf": content(left=[-1, -1, -1]), "a fact it does not name": content(fact=[1, -1, -1]),
            "half a fact": content(fact=[0.5, -1, -1]), "half a child": content(left=[1.5, -1, -1]),
            "true for a fact": content(fact=[False, -1, -1]), "more than certain": content(fraud=[0.5, 0.1, 1.5]), "no number": content(threshold=[float("nan"), 0, 0]),
            "text for a number": content(fraud=[0.5, 0.1, "x"]), "not JSON": "{", "a list": []}
        for name, value in broken.items():
            with self.subTest(name), self.assertRaisesRegex(ModelError, "model.json"):
                self.load(value)

    def test_a_missing_file_is_refused(self):
        with self.assertRaisesRegex(ModelError, "model.json"):
            load_model(self.path)


class ScikitLearnTest(unittest.TestCase):
    def test_only_frauds_or_only_honest_payments_teach_nothing(self):
        for rows in ([], [({"a": 1}, 1)] * 9, [({"a": 1}, 0)] * 9):
            with self.assertRaisesRegex(ValueError, "both frauds and honest payments"):
                learn(rows)

    def test_no_honest_payments_are_refused_before_any_bank_is_read(self):
        for number in ("0", "-1"):
            said = io.StringIO()
            with (mock.patch("sys.argv", ["train", "--data", "nowhere", "--honest-per-bank", number]),
                  contextlib.redirect_stderr(said), self.assertRaises(SystemExit)):
                main()
            self.assertIn("at least 1", said.getvalue())

    def test_the_answers_are_the_same_as_scikit_learns(self):
        from sklearn.ensemble import RandomForestClassifier
        random = numpy.random.default_rng(0)
        numbers = random.normal(size=(600, 5)).astype(numpy.float32)
        answers = (numbers[:, 0] + numbers[:, 1] * numbers[:, 2] > 0.5).astype(int)
        forest = RandomForestClassifier(30, min_samples_leaf=3, class_weight="balanced_subsample", random_state=0).fit(numbers, answers)
        names = list("abcde")
        model = learn([(dict(zip(names, row.tolist())), answer) for row, answer in zip(numbers, answers)], trees=30)
        self.assertEqual(model.trees, [_plain(tree.tree_) for tree in forest.estimators_])
        new = random.normal(size=(500, 5)).astype(numpy.float32)
        self.assertEqual([model.probability(dict(zip(names, row.tolist()))) for row in new], forest.predict_proba(new)[:, 1].tolist())


if __name__ == "__main__":
    unittest.main()
