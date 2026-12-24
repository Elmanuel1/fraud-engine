# 0002: Go makes the facts, Python trains, and the model is a JSON file

- Status: Accepted
- Date: 2026-12-23
- Deciders: the user; written by Claude
- Scope: `engine-go/` and `fraudengine/`

## Context

The model reads 70 facts about a payment, three of them about chains. If training and deciding work them out in different code, the model decides on numbers it did not learn from. The user chose "Go from the start". The model is a Python pickle, which Go cannot read and which can run code when opened.

## Decision

Go makes the facts for both uses. `cmd/trainingfacts` replays a bank and writes them to a file, and `train.py` trains on that file. The trained forest is saved as JSON with its fact names and the settings it learned with. Go checks the file when it starts and walks the trees itself.

## Consequences

- The facts are made in one place for training and deciding.
- Changing a fact means changing Go and training again.
- Go must match scikit-learn's arithmetic: float32 facts, float64 thresholds, trees added in order.
- Python's own fact code stays for the reference engine, so the two can be compared.

## Alternatives

ONNX, generated Go code, and a Python service beside Go. The reasons against each are in [dependencies.md](../dependencies.md#compared-and-not-used) and [decisions.md](../decisions.md#simpler-options-considered).
