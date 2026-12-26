# The training module

The user approved this design, its three tables and the trainer's database user on 2026-12-25 (U20). Nothing here is built. It comes after tasks 10, 11 and 13 of [services.md](services.md).

The training module makes a new model from the bank's own payments, about every 3 days or when somebody presses "train now". It runs in the background as a separate program, so payments never wait for it. A new model is used only when it is clearly better and a person approves it.

## The story

1. Ada pays Bola. The engine decides, and saves the 70 facts it used.
2. Ten days later Ada reports the payment as fraud. From that moment Bola looks riskier to the engine. This is already built, and it is not training.
3. Runs happen every 3 days. Ada's payment is learned from once it is 44 days old, because newer payments are needed for the test.
4. The run compares the new model with the one in use, on payments neither has learned from.
5. The new model is better. For 7 days it runs side by side with the current one: both score every live payment, and only the current one decides.
6. Chidi sees the numbers of both in the admin portal and approves the new one.
7. Every copy of the engine changes to the new model within a minute. No payment waits.

## The parts

| Part | What it does |
|---|---|
| Engine | Saves each decision with its facts. Uses the approved model |
| Trainer | A new program. Picks the examples, runs `train.py`, compares the models and saves the result. Go runs the steps, and Python only trains (U6) |
| Staff API | "Train now", the list of runs, and approving, refusing or going back |

The trainer reads payments from a copy of the database, whose address is a setting. It has a database user of its own, which can change only `training_runs`.

## What it learns from

| Payment | Counts as |
|---|---|
| It went through and was reported as fraud | Fraud |
| It left an account that staff answered is a mule, with money that had just arrived (`passed_on`) | Fraud |
| Staff refused it while it was paused | Fraud |
| It went through 30 days ago or more, nobody reported it, and neither account is a known mule | Honest |
| Any other: younger than 30 days, another payment of a mule, or blocked with no answer | Left out, and counted |

- **The last point** is the day up to which the last run that trained had learned. A scheduled run is skipped when fewer than 20 frauds are new since then: their payments are from later days, or they were reported after that run. A skipped run does not move the last point. "Train now" is not skipped.
- **The training period** is the last 12 months, not only what came after the last point. A random forest is built from the beginning each time, and learning only from the newest payments would make it forget older kinds of fraud.
- `train.py` still chooses the sample and the answers (C16): every fraud, and at most 312,000 honest payments, as many as `model.json` learned from.
- The first run needs 1,000 frauds. Until then the bank keeps what it started with: the model in `FRAUD_MODEL_FILE`, or the rules alone.
- The engine makes and saves the facts for every check, also when the rules decide alone. Otherwise a bank without a model could never train one.
- The facts are those of the last check before the payment went through, or before it was refused.

**Known gap.** Nobody knows whether a blocked payment was really fraud. Google suggests letting a small share through to find out. That would cost customers money, so this design does not do it.

## One run

1. Take the waiting run. A database rule allows one active run at a time, also with two trainers.
2. Check the data. The run stops when a fact is missing or is not a number, or when no fraud at all was reported in the last 30 days, which means that reports have stopped arriving.
3. Split by time. Payments made 30 to 44 days ago are the test. The model learns only from payments before them.
4. Train with `train.py`.
5. Compare. Go gives every fraud of the test days, and at most 700,000 honest payments, to both models and applies the same decision rules as the engine, starting from the saved rules' decision. When no model is in use, the rules' decision itself takes the place of the current model's.
6. Save the model, its numbers, the examples it learned from and the version of the code. The result is `SIDE_BY_SIDE` or `NOT_BETTER`.
7. After 7 days side by side, the run is `READY` for approval.

A new model is **better** when the payments it gets right and the current one gets wrong clearly outnumber the opposite. This is counted separately for fraud and for honest payments: better in one, and not worse in the other. "Clearly" means a difference larger than twice the square root of the payments on which they disagree. So a person is asked only when there is something to gain. No other run starts while a model is side by side or waits for approval, so there is one new model to judge at a time. Refusing it makes room for the next.

The page for approval also shows how many stopped payments the new model would let go, because the test has no answer for those.

The tested model is the one that goes live, so it knows nothing of the last 44 days. Reports from those days still count in every decision, through the warning signs.

## Side by side

Every hour the trainer reads the newly saved decisions, gives their facts to the new model, and applies the same decision rules. Ada's payment is answered before this happens, so it is never slower and never treated differently.

For each day it saves, for both models: payments stopped, warned about and let go, and how often the two disagree. The approval page also lists the payments on which they disagree, so Chidi can look at some.

It continues from the last decision it read, so a restart loses nothing. Few of these payments have an answer yet: fraud is reported late. Side by side shows whether the new model behaves sensibly on today's payments. The comparison in step 5 shows whether it is right. When no model is in use, the new one runs beside the rules alone.

**Refusals only the new model doubts.** The rules refuse a payment, the current model agrees, and the new one does not. The engine would then ask Ada for proof when a person is about to look at one of the accounts, and otherwise pause the payment. Whether a person was about to look is not saved, so these payments are counted on a line of their own, "refused now, doubted by the new model". The comparison in step 5 does not meet this case: such a payment was refused with no answer, so it is not in the test. When the current model doubted the refusal too, the saved answer shows which of the two happened.

## Knowing what a model learned from

Each run saves the ids of the checks it learned from, in two lists: fraud and honest. Saved checks are never changed or deleted, so the same examples can be read again years later, also when new reports have changed the answers since. With the version of the code, the same model can be made again. For 10,000 frauds and 312,000 honest payments, the lists take 1 MB.

## When something goes wrong

| What happens | Result |
|---|---|
| The trainer stops halfway | It marks its run as alive every minute. After 10 minutes of silence the run starts again, at most 3 times. Nothing else has changed, so starting again is safe |
| A run fails 3 times, or its data is wrong | `FAILED`, with the reason, and one `ERROR` line. Payments go on with the current model |
| The copy of the database is unreachable or cancels a long read | The same. Each day of payments is read separately, so reads are short |
| An engine copy cannot load the approved model | It keeps the model it has, writes an `ERROR` and tries again after a minute |
| The new model turns out bad | One person puts the earlier model back, as with settings. That can also be what the bank started with |
| New settings take away a fact the model reads | Already covered: the engine refuses those settings (L6) |

## Changing the model

Each copy of the engine looks every minute for another live model, loads it beside the current one and then changes over. For up to a minute, two copies can use different models. Each saved decision names its model, so this can be seen afterwards.

A restarted copy loads the live model from the database before it takes payments. With no live model there, it uses what the bank started with: `FRAUD_MODEL_FILE`, or the rules alone when that is not set.

**Going back.** Going back adds a row with the source `ROLLBACK`, which is `LIVE` and names who did it. The row that was live becomes `REPLACED`, in the same transaction. For an earlier run, the new row holds that run's model. For what the bank started with, it holds no model, and every copy then uses `FRAUD_MODEL_FILE` or the rules alone.

## The Staff API

| Method | Address | What it does | Success |
|---|---|---|---|
| `POST` | `/training-runs` | Train now | `202` with its address, or `409` when one is active, side by side or waiting for approval. A `409` gives the address of that run |
| `GET` | `/training-runs` | Every run, and which model is in use | `200` |
| `GET` | `/training-runs/{run_id}` | One run: its state, its numbers, why it was skipped or failed | `200` |
| `POST` | `/training-runs/{run_id}/decisions` | Approve or refuse the model, with a name and a reason | `201`, repeat `200` |
| `POST` | `/training-runs/{run_id}/rollback` | Use this earlier model again. With `start` in place of the id: what the bank started with | `201`, or `200` when it is already in use |

Whoever pressed "train now" cannot approve that run's model. A scheduled run needs one person. The admin portal calls these through its own server, as for settings.

"Train now" is an exception to the rule that a repeated `POST` changes nothing. While its run is active, a repeat gets `409`. After the run ends, the same request starts another one. That costs computer time and changes no decision.

## Three new tables

`payment_checks` is the table already planned for saving every decision (U17), with the facts added. The statements below ran on PostgreSQL 17, and the rules in them refused a second active run, a new run while a model is side by side, a second live model and an approval by the person who started the run. They accepted going back to what the bank started with.

```sql
CREATE TABLE fact_lists (                 -- the names of the facts, in order. A new row only when the list changes
  id    bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  names text[] NOT NULL UNIQUE
);

CREATE TABLE training_runs (              -- each run, and the model it made
  id            bigint      GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  source        text        NOT NULL CHECK (source IN ('SCHEDULE', 'PERSON', 'ROLLBACK')),
  started_by    text,                     -- empty for the schedule
  status        text        NOT NULL CHECK (status IN ('WAITING', 'RUNNING', 'SKIPPED', 'FAILED', 'NOT_BETTER',
                                                       'SIDE_BY_SIDE', 'READY', 'LIVE', 'REPLACED', 'REJECTED')),
  attempts      int         NOT NULL,
  asked_at      timestamptz NOT NULL,
  alive_at      timestamptz,              -- the trainer's last sign of life
  finished_at   timestamptz,
  learned_until timestamptz,              -- the last point. Empty when it did not train
  fraud_checks  bigint[],                 -- payment_checks it learned from as fraud
  honest_checks bigint[],                 -- and as honest
  code_version  text,                     -- the commit of the trainer
  numbers       jsonb,                    -- examples used and left out, the comparison, and each day side by side
  problem       text,                     -- why it was skipped or failed
  model         text,                     -- the JSON file, about 6 MB. Empty on a LIVE row: what the bank started with
  decided_by    text,
  decided_at    timestamptz,
  note          text,
  CHECK (source <> 'PERSON' OR decided_by <> started_by)
);
CREATE UNIQUE INDEX one_active_run ON training_runs ((true)) WHERE status IN ('WAITING', 'RUNNING', 'SIDE_BY_SIDE', 'READY');
CREATE UNIQUE INDEX one_live_model ON training_runs ((true)) WHERE status = 'LIVE';

CREATE TABLE payment_checks (             -- every decision, with the facts behind it
  id             bigint      GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  payment_id     text        NOT NULL,
  checked_at     timestamptz NOT NULL,
  rules_action   text        NOT NULL,    -- before the model
  rules_score    int         NOT NULL,
  action         text        NOT NULL,    -- the answer given
  score          int         NOT NULL,
  warn           boolean     NOT NULL,
  reasons        jsonb       NOT NULL,
  fingerprint    text        NOT NULL,    -- the settings used
  model_id       bigint      REFERENCES training_runs (id), -- empty: what the bank started with
  probability    double precision,
  fact_list_id   bigint      NOT NULL REFERENCES fact_lists (id),
  facts          real[]      NOT NULL     -- 70 numbers, 304 bytes
);
CREATE INDEX checks_of_payment ON payment_checks (payment_id, id);
CREATE INDEX checks_by_time    ON payment_checks (checked_at);
```

| Database user | May |
|---|---|
| Engine | Read all three. Add to all three. In `training_runs`, change only `status`, `decided_by`, `decided_at` and `note` |
| Trainer | Read the tables it learns from. In `training_runs`, add a run and change what it produces, never `decided_by` |

Nobody can delete. Neither the facts nor the model holds a name, a BVN or an account number. The trainer's files for `train.py` are removed when the run ends.

**Cost.** Each decision writes one more row. It takes 650 bytes with its indexes, measured on 200,000 made-up rows. One million payments a day is then about 240 GB a year. A decision takes one more write to the database, and its time is measured in task 17. If the row cannot be saved, the engine returns an error and the payment does not go (C9).

## Settings and signals

Settings of the trainer: every 3 days, 20 new reports, 1,000 frauds, 30 days of waiting, 14 days of test, 12 months, 7 days side by side. All seven are starting values. Tasks 19 and 21 try them on the practice banks.

| Metric | Somebody should look when |
|---|---|
| Time since the last finished run, skipped ones included | Over 7 days |
| Runs by result | A run is `FAILED` |
| Age of the model in use | Over 90 days |
| Share of payments stopped each day, by model | Over twice or under half the average of the 7 days before |
| Time a model has waited for approval | Over 3 days. No new run starts until then |
| Fraud missed and honest payments stopped, for each run | Both get worse 3 runs in a row |
| Engine copies by model | Two models for more than 10 minutes |

## Tasks

Each needs the user's go-ahead, and is planned in detail, file by file, just before it starts. No step changes what the engine decides until a person approves a model.

| # | Task | Proof |
|---|---|---|
| 17 | **Save every decision with its facts.** Replaces the open question for task 11 in [services.md](services.md#to-decide-before-building) | The saved facts equal those of `trainingfacts` on a practice bank. Speed is measured |
| 18 | **The table for runs, and the trainer's database user** | A test for each allowed and refused right. A second active run is refused |
| 19 | **Pick the examples and train from the database** | On a practice bank, the examples are those the table above names. No payment from the test days is learned from |
| 20 | **The comparison** | The same model against itself gives `NOT_BETTER`. A model trained on wrong answers does too. It works with no model in use |
| 21 | **The trainer runs by itself**: schedule, skipping, starting again, metrics | It is stopped at each step and finishes after a restart. Two trainers do one run |
| 22 | **Side by side** | The current model beside itself never disagrees. Decisions and their speed are unchanged. A restart counts no payment twice. A refusal only the new model doubts is on its own line |
| 23 | **The engine changes models while it runs** | Payments go on during the change. A broken model is refused. A restart keeps the live one. Going back to the start works with a file and with the rules alone |
| 24 | **The Staff API's five calls** | The person who started a run cannot approve it. A repeated decision or going back changes nothing. A repeated "train now" gets `409` while a run is active |

## Decided by Claude, open to veto

| # | Decision | Reason |
|---|---|---|
| TR1 | A person approves each model | A model decides about people's money, as settings do |
| TR2 | Honest means 30 days without a report | The card fraud study below uses the same idea, with "e.g. one month" |
| TR3 | Runs and models share one table | One run makes at most one model |
| TR4 | The model is kept in PostgreSQL | It is 6 MB. A file store would be one more service to run |
| TR5 | The tested model goes live, not one trained again on all days | What a person approves is what was tested. The price is 44 days of delay |
| TR6 | The names of the facts are saved once | With the names, each row's facts would take 2,387 bytes instead of 304 |
| TR7 | `settings_versions` is not reused for models | Its rows must hold settings, and a run has states that settings do not |
| TR8 | The trainer also uses the engine's database, with fewer rights | Sending millions of rows through the engine would slow payments |
| TR9 | Side by side reads saved facts, not the live request | It gives the same probabilities, and cannot slow a payment |
| TR10 | No small share of traffic first | The user chose side by side. Ada and Bola are then never treated differently |
| TR11 | A refusal only the new model doubts is counted on its own line | Saving whether a person was about to look takes one more read for each refused payment and one more column |
| TR12 | "Train now" has no key to recognise a repeat | A key takes one more column. A second run harms nothing |

## Requirements

| ID | Requirement | Task |
|---|---|---|
| R1 | When the engine checks a payment, the engine shall save the decision, the facts, and which settings and model it used. | 17 |
| R2 | If the decision cannot be saved, then the engine shall return an error. | 17 |
| R3 | While a run is waiting, running, side by side or ready for approval, the Staff API shall refuse to start another. | 18, 24 |
| R4 | The trainer shall learn only from payments made before the test days. | 19 |
| R5 | When a scheduled run finds fewer than 20 new frauds, the trainer shall skip it and save why. | 21 |
| R6 | If the trainer stops during a run, then the trainer shall start that run again, at most 3 times. | 21 |
| R7 | When the new model is not clearly better, the trainer shall save the run as `NOT_BETTER`. | 20 |
| R8 | If the person who started a run approves its model, then the Staff API shall refuse. | 24 |
| R9 | When a model is approved, each copy of the engine shall use it within a minute, without delaying a payment. | 23 |
| R10 | If an approved model cannot be loaded, then the engine shall keep its current model and log an `ERROR`. | 23 |
| R11 | When a new model is better, the trainer shall score each live payment with it for 7 days, without changing or delaying a decision. | 22 |
| R12 | When a run trains a model, the trainer shall save which checks it learned from and the version of its code. | 19 |
| R13 | While no model is in use, the trainer shall compare a new model with the rules' decisions. | 20, 22 |
| R14 | When a person goes back to what the bank started with, each copy of the engine shall use `FRAUD_MODEL_FILE`, or the rules alone, within a minute. | 23, 24 |

## Industry practice

- **When to train.** [Google Cloud](https://docs.cloud.google.com/architecture/mlops-continuous-delivery-and-automation-pipelines-in-machine-learning) lists: when asked, on a schedule, with new data, and when results get worse. This design uses the first two, and new data decides whether to skip.
- **Before and after training.** The same guide stops the run when the data is wrong, compares the new model with the current one, and keeps the previous one to go back to. This design does all three.
- **Save the facts when deciding.** [Google's rules 29 and 32](https://developers.google.com/machine-learning/guides/rules-of-ml).
- **Test on later days than those learned from.** Rule 33: with data until January 5th, "test the model on the data from January 6th and after."
- **Late reports.** [A study of 75 million card payments](https://boracchi.faculty.polimi.it/docs/2017_FraudsTNNLS.pdf) treats payments nobody disputed as genuine after a waiting time, uses random forests, and trains each day.
- **Side by side, and records.** [Uber](https://www.uber.com/blog/michelangelo-machine-learning-platform/) compares models with "side-by-side A/B testing", and keeps with each model a "reference to training and test data sets". Google's guide keeps the versions of the code that ran. Uber's test may let both models decide. Here only the current one does.

Two departures. The study trains each day, and this design about every 3, as the user asked. The study also found better alerts with one model for the investigators' answers and another for late reports. This design has one model, because staff answers are few at first. Try two when there are enough.

## Facts it relies on

Read on 2026-12-25.

| Topic | Fact | Source |
|---|---|---|
| Training from the beginning | `RandomForestClassifier` is not among the models that learn step by step | [scikit-learn](https://scikit-learn.org/stable/computing/scaling_strategies.html) |
| Taking a run | With `SKIP LOCKED`, rows that another program has locked are skipped | [SELECT](https://www.postgresql.org/docs/17/sql-select.html) |
| Reading from a copy | A read that holds up the copy for too long is cancelled | [Hot standby](https://www.postgresql.org/docs/17/hot-standby.html) |
| Size of the facts | `real` takes 4 bytes. The declared size of an array is not enforced, so the engine checks the count | [Numbers](https://www.postgresql.org/docs/17/datatype-numeric.html), [arrays](https://www.postgresql.org/docs/17/arrays.html) |
| Size of the model | One value can hold up to 1 GB. `model.json` is 6.2 MB | [TOAST](https://www.postgresql.org/docs/17/storage-toast.html) |
