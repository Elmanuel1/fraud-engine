# 0003: A separate program trains, and the engine puts models live

- Status: Proposed
- Date: 2026-12-25
- Deciders: the user; written by Claude
- Scope: `engine-go/`, `fraudengine/train.py` and the database

## Context

The model learned from practice banks. A bank's own payments and reports teach it more, and fraud changes. Training takes minutes and much memory, while a payment waits milliseconds. A bad model could stop honest payments or let fraud through.

## Decision

- A program of its own, the trainer, makes a new model on a schedule or when asked. The engine saves each decision with its facts, and the trainer learns from those.
- The trainer tests the new model on later payments than it learned from, and then runs it side by side with the current one. Only the current model decides.
- Each bank chooses how a better model goes live: a person presses a button, or it starts by itself. In both cases the engine does it. The trainer has no right to.
- Runs need no approval. The schedule is a setting, and is approved as every setting is.
- The process of training is a foundation that knows nothing about fraud. Each use plugs in its examples, training program, place, comparison and model. Fraud is the first use.
- Runs and models are rows in PostgreSQL. Each bank has its own installation.

## Consequences

- Training never slows a payment, and a failed run changes nothing.
- A new model knows nothing of at least the last 51 days. Reports from those days still count, through the warning signs.
- Every decision takes one more write, and about 240 GB a year at one million payments a day.
- Where a person decides, no other model is trained until they do. Where it goes by itself, a mistake that the tests miss reaches customers before a person has looked.

## Alternatives

| Option | Why not |
|---|---|
| Learn from each report at once | A random forest is built from the beginning each time, and nobody would have tested the model that decides |
| Let the new model decide on a small share of payments | The user chose side by side. Ada and Bola are then never treated differently |
| One way of going live for every bank | It is a decision for each company |
| An approval process for runs and models | The user wants none now. It can be added in front of the Staff API later |
| MLflow or another registry | One more service in each bank, for what one table holds |
| One system for many banks | The user chose this engine first. Each bank's data stays in its own installation |

The design is in [training.md](../training.md), and the facts behind it in [dependencies.md](../dependencies.md#for-the-training-module).
