# The training module

The user approved the four tables and the trainer's database user on 2026-12-25 (U20, U24, U26). Nothing here is built. The pull requests, their order and the audit are in [training-plan.md](training-plan.md).

The training module makes a new model from the bank's own payments. There are two kinds of run:

| Run | When | Approval |
|---|---|---|
| Scheduled | Every 3 days, or as the bank sets | Only the schedule is approved, once, as every other setting is |
| Manual | When somebody presses "train now" | None |

It is part of this engine, and each bank has an installation of its own (U23). Ada's bank and Bola's bank never share a database, a model or a trainer. It runs in the background as a separate program, so payments never wait for it. A new model is used only when it is clearly better. Each bank chooses whether a person then presses "use this model", or whether it starts by itself.

## The story

1. Ada pays Bola. The engine decides, and saves the 70 facts it used.
2. Ten days later Ada reports the payment as fraud. From that moment Bola looks riskier to the engine. This is already built, and it is not training.
3. Runs happen every 3 days. With the starting values, Ada's payment is learned from once it is 44 days old, because newer payments are needed for the test.
4. The run compares the new model with the one in use, on payments neither has learned from.
5. The new model is better. For 7 days, which staff can change, it runs side by side with the current one: both score every live payment, and only the current one decides.
6. Chidi sees the numbers of both in the admin portal and presses "use this model". If the bank chose "by itself", nobody needs to.
7. Every copy of the engine changes to the new model within a minute. No payment waits.

## The parts

| Part | What it does |
|---|---|
| Engine | Saves each decision with its facts. Uses the live model |
| Trainer | A new program in Go, on [a foundation that other uses can share](#one-foundation-for-any-kind-of-model). Picks the examples and their answers, gives them to `train.py`, compares the models and saves the result. Python only trains (U6) |
| Staff API | "Train now", the list of runs, using or refusing a model, going back, and the [training settings](#settings-staff-can-change) |

The trainer has two database addresses. It reads payments from a copy, and takes and saves its runs in the main database, because a copy cannot be written to. Both can be the same address. It has a database user of its own, which can change only `training_runs`.

## One foundation for any kind of model

The process is the same whatever is trained: pick the examples, train, compare, run side by side, go live, go back. That process is the foundation, and it knows nothing about fraud (U31). Each use plugs its own work into the steps. Fraud is the first use. The last column is an example and is not built.

| Step | The foundation does | A use plugs in | Fraud | Example: teaching a language model on GPUs |
|---|---|---|---|---|
| Pick the examples | Starts runs by schedule or by hand. Saves what was learned from | Which examples, and whether there are enough good ones | The bank's payments and reports | Questions with good answers |
| Train | Starts the training, watches it, stops it, tries again. Saves the model | The training program, the place where it runs, and the text to save for the model | `train.py`, on the trainer's machine | A GPU program, on a cluster of many machines |
| Compare | Runs the comparison with the live model, and saves the result | The test, and what "better" means | Clearly better for fraud or for honest payments, and not worse for the other | A higher score on questions kept apart |
| Side by side | Counts each day once, for the days set | What to count for a day | Payments stopped, warned about and let go | Both models' answers to yesterday's questions |
| Go live, go back | One live model, by a person or by itself | How the running program loads a model | The engine reads the JSON file | The program that answers loads the files from their address |

### The architecture

Three drawings, each closer than the one before, as in the [C4 model](https://c4model.com). Each arrow says what it carries.

**1. Overview: who uses the system**

```mermaid
flowchart LR
  ada["Ada<br/>customer"] -->|"pays Bola"| bank["The bank's app"]
  bank -->|"payment"| system["Fraud system<br/>decides, and trains its model"]
  system -->|"allow, warn or stop"| bank
  chidi["Chidi<br/>bank staff"] -->|"answers, settings, train now, use a model"| portal["Admin portal"]
  portal -->|"the same, through its own server"| system
  system -->|"numbers of each model"| portal
  system -->|"metrics"| metrics["The bank's metrics collector"]
```

**2. Programs: two uses of the same code**

The middle is the code that both uses share. They are two installations, and each runs its own copy of the middle with a database of its own. The language model is an example that is not built.

```mermaid
flowchart TD
  subgraph ml["Classic ML: fraud"]
    engine["Fraud engine"]
    facts[("Decisions, facts,<br/>reports, answers")]
    graphs["Graph service"]
    fraud["Fraud plug-in"]
    machine["One machine<br/>runs the training program"]
  end
  subgraph shared["Shared code"]
    calls["Training calls<br/>of the Staff API"]
    runs[("Runs and<br/>the live model")]
    trainer["Trainer"]
  end
  subgraph llm["LLM: example, not built"]
    assistant["Assistant"]
    questions[("Questions and<br/>good answers")]
    language["Language plug-in"]
    cluster["GPU cluster<br/>runs the training program"]
    files[("File store<br/>model files")]
  end
  engine -->|"each decision"| facts
  engine <-->|"shared phones and accounts"| graphs
  facts -->|"past payments"| fraud
  fraud -->|"examples, what better means"| trainer
  calls <-->|"train now, use, go back"| runs
  trainer <-->|"take a run, save its result"| runs
  runs -->|"live model"| engine
  trainer <-->|"job, new model"| machine
  assistant -->|"each question"| questions
  questions -->|"past questions"| language
  language -->|"examples, what better means"| trainer
  runs -->|"address of the live model"| assistant
  trainer <-->|"job, address of the new model"| cluster
  cluster -->|"new model"| files
  files -->|"live model"| assistant
```

**3. Inside the trainer**

Another use swaps the parts marked "swap". The rest stays the same, except that a use whose "better" is a score does not need the counting.

```mermaid
flowchart TD
  main[("Main database")]
  copy[("Database copy")]
  subgraph trainer["Trainer"]
    store["Run store"]
    settings["Settings"]
    control["Run control<br/>when to start, try again, stop"]
    steps["Steps<br/>pick, train, compare"]
    days["Side by side<br/>one day at a time"]
    plugin["Swap: fraud plug-in<br/>examples, what better means"]
    counting["Counting<br/>right and wrong"]
    place["Swap: place<br/>this machine"]
    signals["Metrics"]
  end
  program["Swap: training program"]
  collector["The bank's metrics collector"]
  main <-->|"runs and models"| store
  main -->|"values that staff chose"| settings
  copy -->|"payments and answers"| plugin
  settings -->|"schedule and limits"| control
  store <-->|"take, save"| control
  control -->|"start a run"| steps
  control -->|"check a day"| days
  steps <-->|"examples, comparison"| plugin
  days <-->|"payments of a day"| plugin
  plugin <-->|"answers of both models"| counting
  steps <-->|"job, state"| place
  place <-->|"examples in, model out"| program
  control -->|"results and times"| signals
  signals -->|"OTLP"| collector
```

| Part | Its one job |
|---|---|
| Run control | Decides when a run starts, is tried again, or stops |
| Steps | Does one run in order: pick, train, compare |
| Run store | Reads and saves runs and models |
| Settings | Reads the values that staff chose |
| Fraud plug-in | Picks the examples, and says what "better" means |
| Counting | Counts right and wrong answers |
| Place | Starts, watches and stops the training |
| Side by side | Checks the new model on each day's payments |
| Metrics | Reports how it is going |

**The training program.** It can be in any language. It finds the examples and its settings in one folder, and leaves the model in another. Exit code 0 means that it worked. Otherwise it leaves the reason in a file. Amazon SageMaker runs its customers' training programs in the same way.

**The place.** A place can do three things: start a training, say how it is going, and stop it. The first one built runs the program on the trainer's own machine. A place that uses many machines or GPUs is another plug-in, and changes nothing else. A restarted trainer finds a job on a cluster again and does not start it twice. A job that failed is started anew, and one that nobody needs is stopped. A place gets the examples, so for a bank it must be on the bank's own servers.

**The model.** The run saves a text that only the use understands. For fraud it is the whole model, 6 MB. A model of many gigabytes stays in a file store, and the text is its address. Files at that address must never change.

- The linter fails the build when the foundation uses anything about fraud. Two made-up uses prove the foundation: loans, and a large model that trains somewhere else, is judged by a score and is saved as an address.
- A use has settings of its own. Only three belong to the foundation: `goes_live`, the days between runs and the days side by side. The use also says where settings are saved. For fraud, that is the engine's settings with their approval.
- The counting of right and wrong answers knows nothing of fraud either, so another use with "yes" or "no" answers, such as loans, can take it as it is.
- One installation trains one kind of model. Another use is another program on the same foundation, with a database of its own.

## Each part on its own

Each part can be extended, deployed and scaled without the others (U32).

| Part | Extend | Deploy | Scale |
|---|---|---|---|
| Engine | Another kind of model is loaded by the use's own part | On its own, one copy after another. Payments go on | More copies. They share the database and the graph, so more than one copy needs the graph service that is not chosen yet (U4) |
| Staff API's training calls | Another use has the same calls | With the Staff API | More copies. They keep nothing in memory |
| Trainer | Another use, training program or place | On its own. Payments do not need it | A second copy takes over when the first stops. The training itself scales in its place: a bigger machine, or many |
| Database | New tables and columns are added. None is changed or removed while a program uses it | First, as a step of its own (U3) | Copies for reading. `payment_checks` can later be divided by month (P23) |

- **New versions.** The database changes first, then the engine, then the trainer. During the change, each new version works with the earlier version of the other parts.
- **Stopping the trainer.** When it is told to stop, it gives its run back, and this does not count as an attempt. A training on its own machine stops. One on a cluster goes on, and the next trainer finds it.
- **Fraud needs one machine.** A run learns from at most 312,000 honest payments and the frauds, however large the bank is. If that ever becomes too slow, the 150 trees can be trained on several machines and put together, because no tree needs another. That is another place, and is not built.

## What it learns from

| Payment | Counts as |
|---|---|
| It went through and was reported as fraud, whether a transfer or a withdrawal | Fraud |
| It left an account that staff answered is a mule, with money that had just arrived (`passed_on`) | Fraud |
| Staff refused it while it was paused | Fraud |
| It went through 30 days ago or more, nobody reported it, and neither account is a known mule | Honest |
| Any other: younger than 30 days, another payment of a mule, or blocked with no answer | Left out, and counted |

- **Reports** come from `fraud_reports`, which holds every report on a payment that went through. Without it, only reports on transfers are kept, and a thief's withdrawal from Ada's account would be learned as honest.
- **New frauds** are those the run may learn from, and the last run that trained did not. A scheduled run is skipped when there are fewer than 20. "Train now" is not.
- **The training period** is the last 12 months, not only what came after the last run. A random forest is built from the beginning each time, and learning only from the newest payments would make it forget older kinds of fraud.
- The trainer takes every fraud, and at most 312,000 honest payments, the most that `model.json` could learn from. It spreads the honest ones evenly over the days and picks them by random ids, so it never reads all the payments of a year.
- It uses only checks with the same list of facts as the newest one, and counts the others as left out. Staff can change settings during those 12 months. The saved facts are still the ones the engine saw, so they are used, and the run lists which settings they came from.
- The first run needs 1,000 frauds, also after "train now". Until then the bank keeps what it started with: the model in `FRAUD_MODEL_FILE`, or the rules alone.
- The engine makes and saves the facts for every check, also when the rules decide alone. Otherwise a bank without a model could never train one.
- The facts are those of the last check before the payment went through, or before it was refused.

**Known gap.** Nobody knows whether a blocked payment was really fraud. Google suggests letting a small share through to find out. That would cost customers money, so this design does not do it.

## One run

1. Take the waiting run. A database rule allows one active run at a time, also with two trainers.
2. Save the settings the run starts with. Then check the data, in this order. No model was trained yet and there are fewer than 1,000 frauds: skipped. No fraud at all was reported in the last 30 days, so reports have stopped arriving, or a fact is missing or is not a number: failed. A scheduled run with fewer than 20 new frauds: skipped.
3. Split by time. Payments made 30 to 44 days ago are the test. The model learns only from payments before them.
4. Save which examples it learns from, and the version of the code. Then train with `train.py`, giving it the examples in the order of their ids.
5. Compare. Go gives every fraud of the test days, and at most 700,000 honest payments, to both models and applies the same decision rules as the engine, starting from the saved rules' decision. The current model is the live run's, or else the one in `FRAUD_MODEL_FILE`, which the trainer is given too. With neither, the rules' decision itself takes its place.
6. Save the model and its numbers. If somebody went back to another model since step 1, compare again with that one first. The result is `SIDE_BY_SIDE` or `NOT_BETTER`.
7. After 7 days side by side, the run is `READY`. A person can use it, or it goes live by itself.

A new model is **better** when the payments it gets right and the current one gets wrong clearly outnumber the opposite. This is counted separately for fraud and for honest payments: better in one, and not worse in the other. "Clearly" means a difference larger than twice the square root of the payments on which they disagree. So a model goes further only when there is something to gain.

**One new model at a time.** No other run starts while a model is side by side or ready. The next one starts on the first day of the schedule after that. Chidi can refuse a model before its 7 days are over, which makes room for the next.

**Groups.** A model can be better overall and worse for students. The page of a run shows the comparison for each customer type of the sender, and for each way the fraud was known: reported, passed on by a mule, or refused by staff. It marks a group that got clearly worse, by the same rule. The mark stops nothing (U27). The saved data does not say whether a reported fraud was a scam or a stolen account, so the page cannot split by that.

The page also shows how many stopped payments the new model would let go, because the test has no answer for those.

The tested model is the one that goes live. It knows nothing of the 44 days before its run, and by the time it goes live that is at least 51. Reports from those days still count in every decision, through the warning signs.

## Side by side

An hour after each day ends, the trainer reads that day's saved decisions, gives their facts to the new model, and applies the same decision rules. When it reads from a copy, it first waits until the copy holds the whole day. Ada's payment is answered before this happens, so it is never slower and never treated differently.

For each day it saves, for both models: payments stopped, warned about and let go, and how often the two disagree. The page also lists up to 100 payments a day on which they disagree, so Chidi can look at some.

A day is counted as a whole and saved once. After a restart, a day that was not saved is counted again from its beginning, so nothing is missed or counted twice. With two trainers, only the first to save a day counts. Few of these payments have an answer yet: fraud is reported late. Side by side shows whether the new model behaves sensibly on today's payments. The comparison in step 5 shows whether it is right. When no model is in use, the new one runs beside the rules alone.

**Refusals only the new model doubts.** The rules refuse a payment, the current model agrees, and the new one does not. The engine would then ask Ada for proof when a person is about to look at one of the accounts, and otherwise pause the payment. The engine saves with each refusal whether a person was about to look (`in_review`), so the new model is judged exactly as the engine would decide.

## Knowing what a model learned from

Each run saves the ids of the checks it learned from, in two lists: fraud and honest. Saved checks are never changed or deleted, so the same examples can be read again years later, also when new reports have changed the answers since. The code also fixes the versions of Python, scikit-learn and numpy. With the examples in the same order, the same model can be made again. Task 19 tests this. For 10,000 frauds and 312,000 honest payments, the lists take about 5 MB. That is an estimate, and task 19 measures it.

## When something goes wrong

| What happens | Result |
|---|---|
| The trainer stops halfway | It marks its run as alive every minute. After 10 minutes of silence another trainer takes the run. A run gets 3 attempts in all. An attempt does not count when the trainer was told to stop, or when the training still goes on in another place. Nothing else has changed, so starting again is safe |
| The third attempt fails, or the data is wrong | `FAILED`, with the reason, and one `ERROR` line. Payments go on with the current model |
| The copy of the database is unreachable or cancels a long read | The same. Each day of payments is read separately, so reads are short |
| The place gives no answer | The trainer asks again each minute. After a day the run is `FAILED`, and the reason names the job |
| The model cannot be loaded, or needs a fact the engine does not make | It does not go live. The engine loads it before it changes anything |
| An engine copy still cannot load the live model | It keeps the model it has, writes an `ERROR` and tries again after a minute |
| The new model turns out bad | One person puts the earlier model back, as with settings. That can also be what the bank started with |
| New settings take away a fact the model reads | The engine keeps the earlier settings (L6) |

## Changing the model

Each copy of the engine looks every minute for another live model, loads it beside the current one and then changes over. For up to a minute, two copies can use different models. Each saved decision names its model, so this can be seen afterwards.

A payment uses one model and one set of settings from beginning to end, also when a change happens halfway.

A restarted copy loads the live model from the database before it takes payments. With no live model there, it uses what the bank started with: `FRAUD_MODEL_FILE`, or the rules alone when that is not set.

**Who puts it live.** The engine does, never the trainer. The setting `goes_live` says how (U29):

| Setting | What happens when a run is `READY` |
|---|---|
| `person`, the starting value | It waits until one person presses "use this model", with a name and a reason |
| `by_itself` | The engine puts it live within a minute, and saves `SETTING` as the one who decided |

With `by_itself`, a mistake that the test and the side by side do not show reaches customers before a person has looked. Going back takes one call.

**Going back.** One person can go back to a model that was live before, or to what the bank started with, and to no other. Going back adds a row with the source `ROLLBACK`, which is `LIVE` and names who did it. The row that was live becomes `REPLACED`, in the same transaction. For an earlier run, the new row holds that run's model. For what the bank started with, it holds no model, and every copy then uses `FRAUD_MODEL_FILE` or the rules alone.

A new model that is side by side or ready at that moment was compared with the model that is now gone. The same transaction refuses it, with that reason, and the next run compares with the right one.

## The Staff API

| Method | Address | What it does | Success |
|---|---|---|---|
| `POST` | `/training-runs` | Train now | `202` with its address, or `409` when one is active, side by side or ready. A `409` gives the address of that run |
| `GET` | `/training-runs` | Every run, and which model is in use | `200` |
| `GET` | `/training-runs/{run_id}` | One run: its state, its numbers, why it was skipped or failed | `200` |
| `POST` | `/training-runs/{run_id}/decisions` | Use or refuse the model, with a name and a reason | `201`, repeat `200` |
| `POST` | `/training-runs/{run_id}/rollback` | Use this earlier model again. With `start` in place of the id: what the bank started with | `201`, or `200` when it is already in use |

No call here needs a second person. A bank that wants more approval can add it later in front of these calls (U28). The admin portal calls these through its own server, as for settings.

"Train now" is an exception to the rule that a repeated `POST` changes nothing. While its run is active, a repeat gets `409`. After the run ends, the same request starts another one. That costs computer time and changes no decision.

## Four new tables

`payment_checks` is the table already planned for saving every decision (U17), with the facts added. The statements below have not run yet. The tests of task 17 try each rule in them on PostgreSQL 17.

```sql
CREATE TABLE fraud_reports (              -- every report on a payment that went through, of any kind
  payment_id  text        PRIMARY KEY,
  reported_at timestamptz NOT NULL
);

CREATE TABLE fact_lists (                 -- the names of the facts, in order. A new row only when the list changes
  id    bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  names text[] NOT NULL UNIQUE
);

CREATE TABLE training_runs (              -- each run, and the model it made
  id            bigint      GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  source        text        NOT NULL CHECK (source IN ('SCHEDULE', 'PERSON', 'ROLLBACK')),
  started_by    text,                     -- empty for the schedule only
  status        text        NOT NULL CHECK (status IN ('WAITING', 'RUNNING', 'SKIPPED', 'FAILED', 'NOT_BETTER',
                                                       'SIDE_BY_SIDE', 'READY', 'LIVE', 'REPLACED', 'REJECTED')),
  attempts      int         NOT NULL,
  asked_at      timestamptz NOT NULL,
  alive_at      timestamptz,              -- the trainer's last sign of life
  finished_at   timestamptz,
  learned_until timestamptz,              -- the last day it learned from. Empty until the examples are picked
  learned_from  jsonb,                    -- what it learned from. For fraud: the ids of the saved decisions, as fraud and as honest
  code_version  text,                     -- the commit of the trainer
  numbers       jsonb,                    -- the run's settings, its failures and failed trainings, examples used and left out, the comparison, each day side by side
  problem       text,                     -- why it was skipped or failed
  model         text,                     -- for fraud the JSON file, about 6 MB. Empty on a LIVE row: what the bank started with
  decided_by    text,                     -- a person, or SETTING when it goes live by itself
  decided_at    timestamptz,
  note          text,
  CHECK ((source = 'SCHEDULE') = (started_by IS NULL)),
  CHECK ((decided_by IS NULL) = (decided_at IS NULL)),
  CHECK ((decided_by IS NULL) = (note IS NULL)),
  CHECK ((status IN ('LIVE', 'REPLACED', 'REJECTED')) = (decided_by IS NOT NULL)), -- a live model says who decided
  CHECK (status NOT IN ('SIDE_BY_SIDE', 'READY', 'LIVE') OR source = 'ROLLBACK' OR model IS NOT NULL)
);
CREATE UNIQUE INDEX one_active_run ON training_runs ((true)) WHERE status IN ('WAITING', 'RUNNING', 'SIDE_BY_SIDE', 'READY');
CREATE UNIQUE INDEX one_live_model ON training_runs ((true)) WHERE status = 'LIVE';

CREATE TABLE payment_checks (             -- every decision, with the facts behind it
  id             bigint      GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  payment_id     text        NOT NULL,
  checked_at     timestamptz NOT NULL,
  rules_action   text        NOT NULL,    -- before the model
  rules_score    int         NOT NULL,
  in_review      boolean,                 -- for a refusal by the rules: was a person about to look at an account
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
| Engine | Read and add in all four. In `training_runs`, change only `status`, `decided_by`, `decided_at` and `note` |
| Trainer | Read the four tables, `payments` and `settings_versions`. Read only the columns it needs of `reviews`, `paused_payments` and `customers`. In `training_runs`, add a scheduled run, and change what it produces in runs that nobody has decided on |

The trainer cannot fill in `decided_by`, and the table refuses a live model without one. So the trainer cannot put a model live. A row rule of PostgreSQL also keeps it from changing a run that is decided, so it cannot replace the text of a live model. The exact rights are in [training-plan.md](training-plan.md#pull-request-17-the-tables-and-the-rights).

Nobody can delete. Neither the facts nor the model holds a name, a BVN or an account number. The trainer's files for `train.py` are removed when the run ends.

**Cost.** Each decision writes one more row. It takes about 650 bytes with its indexes, measured on 200,000 made-up rows without `in_review`. One million payments a day is then about 240 GB a year. A decision takes one more write to the database. A refusal takes one more read, for `in_review`. A bank without a model also starts reading what the facts need: on one Mac, 99% of decisions by the rules alone went from 7.8 ms to 18.5 ms with the facts. Task 18 measures all of it together. If the row cannot be saved, the engine returns an error and the payment does not go (C9).

## Settings staff can change

The choices about training are a new section, `training`, in the settings the bank already has (U25). Staff change them in the staff app. One person writes the change and another approves it, as for every other setting. That is the approval of the schedule, and nothing is built for it. As today, one person can go back to an earlier approved version of the settings. Its training settings, `goes_live` too, come back with it.

**First-time setup.** When a bank sets up the engine, the staff app shows these choices, already filled in with the starting values (U30). Ngozi can keep them, change them, or skip the page and come back later. Training works in all three cases. The page uses the same calls as any later change, so the engine needs nothing extra for it.

| Setting | Starts at | Lowest | Highest |
|---|---|---|---|
| `goes_live` | `person` | Or `by_itself` | |
| Days between runs | 3 | 0: only manual runs | 90 |
| Days side by side | 7 | 1 | 30 |
| New frauds needed for a scheduled run | 20 | 1 | 10,000 |
| Frauds needed for the first run | 1,000 | 100 | 100,000 |
| Days without a report before a payment counts as honest | 30 | 7 | 60 |
| Days of test | 14 | 7 | 30 |
| Months to learn from | 12 | 6 | 36 |

For example, Ngozi asks for a run each week, and Chidi approves the new schedule:

```json
{ "changes": { "training": { "days_between_runs": 7 } }, "by": "Ngozi", "reason": "one new model a week is enough" }
```

- A run keeps the settings it started with, also after a restart. A change counts from the next run. `goes_live` counts at once.
- Side by side can be shortened to one day, but not switched off (U21).
- These settings change no decision, so a change asks nobody to train again.
- Both screens, first-time setup and settings, belong to the staff app, which is not in this repository. The engine gives them the values, the limits and the calls.
- The starting values are tried on the practice banks in tasks 19 and 21.

## Signals

| Metric | Somebody should look when | From | Task |
|---|---|---|---|
| How late the next scheduled run is, not counting days when a model is side by side or ready | Over 1 day | Trainer | 21 |
| Runs by result | A run is `FAILED` | Trainer | 21 |
| Age of the model in use | Over 90 days | Trainer | 21 |
| Share of payments stopped each day, by model | Over twice or under half the average of the 7 days before | Engine | 23 |
| Time a model has been `READY` | Over 3 days. No new run starts until then | Trainer | 21 |
| Fraud missed and honest payments stopped, for each run | Both get worse 3 runs in a row | Trainer | 21 |
| Engine copies by model | Two models for more than 10 minutes | Engine | 23 |
| Connections that failed on the password or the certificate | Any | Trainer | 21 |

## Tasks

Each needs the user's go-ahead. [training-plan.md](training-plan.md) has the files, statements and tests of each. No step changes what the engine decides until a model goes live.

| # | Task | Proof |
|---|---|---|
| 17 | **The four tables, and the trainer's database user** | A test for each allowed and refused right. A second active run is refused, and so is a live model that does not say who decided |
| 18 | **Save every decision with its facts, and every report** | The saved facts equal those of `trainingfacts` on a practice bank. A reported withdrawal is saved. Speed is measured |
| 19 | **Pick the examples and train from the database** | On a practice bank, the examples are those the table above names. No payment from the test days is learned from. The same examples give the same model twice |
| 20 | **The comparison** | The same model against itself gives `NOT_BETTER`. A model trained on wrong answers does too. It works with no model in use. A model made worse for students only is marked |
| 21 | **The foundation, and the trainer that runs by itself**: schedule, the settings staff change, skipping, starting again, metrics | It is stopped at each step and finishes after a restart. Two trainers do one run. Two made-up uses run on the same foundation. A changed setting counts from the next run |
| 22 | **Side by side** | The current model beside itself never disagrees. Decisions and their speed are unchanged. A restart or a second trainer counts no payment twice. A refusal only the new model doubts gets the decision the engine would give |
| 23 | **The engine changes models while it runs** | Payments go on during the change. A broken model is refused. A restart keeps the live one. Going back to the start works with a file and with the rules alone |
| 24 | **The Staff API's five calls, and going live by itself** | With `person`, nothing goes live until somebody presses the button. With `by_itself`, it does so once, with many engine copies. A repeated decision or going back changes nothing. A repeated "train now" gets `409` while a run is active. Going back refuses a model that is side by side |

## Decided by Claude, open to veto

| # | Decision | Reason |
|---|---|---|
| TR1 | `goes_live` starts as `person` | A model decides about people's money. A bank that wants the other way chooses it |
| TR2 | Honest means 30 days without a report | The card fraud study below uses the same idea, with "e.g. one month" |
| TR3 | Runs and models share one table | One run makes at most one model |
| TR4 | The model is kept in PostgreSQL | It is 6 MB. A file store would be one more service to run |
| TR5 | The tested model goes live, not one trained again on all days | What goes live is what was tested. The price is that a new model knows nothing of at least the last 51 days |
| TR6 | The names of the facts are saved once | With the names, each row's facts would take 2,387 bytes instead of 304 |
| TR7 | `settings_versions` is not reused for models | Its rows must hold settings, and a run has states that settings do not |
| TR8 | The trainer also uses the engine's database, with fewer rights | Sending millions of rows through the engine would slow payments |
| TR9 | Side by side reads saved facts, not the live request | It gives the same probabilities, and cannot slow a payment |
| TR10 | No small share of traffic first | The user chose side by side. Ada and Bola are then never treated differently |
| TR11 | Side by side counts whole days, an hour after they end | Two decisions can be saved in another order than their ids, so continuing from the last id could miss one |
| TR12 | "Train now" has no key to recognise a repeat | A key takes one more column. A second run harms nothing |
| TR13 | One new model at a time | If a newer one took its place, the 7 days would start again each time and might never end |
| TR14 | All the numbers can be changed by staff, within limits | They follow the rules the other settings have. The limits keep a mistake from switching off the test |
| TR15 | Go picks the examples and answers from the database. For the practice banks, `train.py` picks (C16) | The answers are in tables, and everything but training is in Go (U6) |
| TR16 | Facts made under older settings are used | Rules 29 and 32 of Google's guide: learn from what the engine saw. Throwing them away after each change of settings would leave too few frauds |
| TR17 | `payment_checks` is one table, not one for each month | A table for each month needs somebody to add the next one. PostgreSQL can take the whole table in later as one part of a divided table |
| TR18 | No MLflow or other model registry | Its version names, notes and approval are the columns of `training_runs`. It would be one more service with a database of its own in each bank |
| TR19 | The foundation is a set of folders in this repository, not a library of its own | Nobody else uses it yet. Moving it out is easy later, because it uses nothing of fraud |
| TR20 | Only the fraud use and a place on the trainer's own machine are built. No GPU use | Nobody needs one yet. The two made-up uses show that it fits |
| TR21 | The foundation is not Kubeflow or SageMaker | Kubeflow needs Kubernetes in each bank, and SageMaker runs at Amazon. Either can be a place later |
| TR22 | What a run learned from is one `jsonb` column, not a list of frauds and a list of honest payments | Another use has other examples. It is one column fewer, and about twice the size |

## Requirements

| ID | Requirement | Task |
|---|---|---|
| R1 | When the engine checks a payment, the engine shall save the decision, the facts, and which settings and model it used. | 18 |
| R2 | If the decision cannot be saved, then the engine shall return an error. | 18 |
| R3 | While a run is waiting, running, side by side or ready, the Staff API shall refuse to start another. | 17, 24 |
| R4 | The trainer shall learn only from payments made before the test days. | 19 |
| R5 | While the data passes the checks of R26, when a scheduled run finds fewer new frauds than the settings ask for, the trainer shall skip it and save why. | 21 |
| R6 | If the trainer stops during a run, then the trainer shall start that run again, up to 3 attempts that count. | 21 |
| R7 | When the new model is not clearly better, the trainer shall save the run as `NOT_BETTER`. | 20 |
| R8 | While `goes_live` is `by_itself`, the engine shall put a ready model live within a minute and save `SETTING` as the one who decided. | 24 |
| R9 | When a model goes live, each copy of the engine shall use it within a minute, without delaying a payment. | 23 |
| R10 | If the live model cannot be loaded, then the engine shall keep its current model and log an `ERROR`. | 23 |
| R11 | When a new model is better, the trainer shall score each live payment with it for the days side by side that the settings give, without changing or delaying a decision. | 22 |
| R12 | Before a run trains a model, the trainer shall save which checks it learns from and the version of its code. | 21 |
| R13 | While no model is in use, the trainer shall compare a new model with the rules' decisions. | 20, 22 |
| R14 | When a person goes back to what the bank started with, each copy of the engine shall use `FRAUD_MODEL_FILE`, or the rules alone, within a minute. | 23, 24 |
| R15 | When a payment that went through is reported as fraud, the engine shall save its id and the time of the report, for every kind of payment. | 18 |
| R16 | When the rules refuse a payment, the engine shall save whether a person was about to look at either account. | 18 |
| R17 | When a second person approves a change of the training settings, the trainer shall use it from the next run on. | 21, 22 |
| R18 | If a training setting is outside its limits, then the engine shall refuse the change. | 21 |
| R19 | When a new model was compared, the Staff API shall give the comparison for each customer type and each way the fraud was known, and name the groups that got clearly worse. | 20, 24 |
| R20 | When a person goes back to another model while a new one is side by side or ready, the engine shall refuse the new one in the same transaction. | 24 |
| R21 | If a run is decided, then the database shall let the trainer change nothing in it. | 17 |
| R22 | If a model cannot be loaded with the settings in use, then the engine shall not put it live. | 24 |
| R23 | The database shall refuse a live model that does not say who decided. | 17 |
| R24 | While the days between runs are more than 0, when that many days have passed since the last run, the trainer shall start a scheduled run. | 21 |
| R25 | While no model was trained and there are fewer frauds than the first run needs, the trainer shall skip each run and save why. | 21 |
| R26 | While there are enough frauds for a first run, or a model was trained, if a fact is missing or is not a number, or no fraud was reported in the last 30 days, then the trainer shall save the run as `FAILED` and why. | 21 |
| R27 | If somebody asks to go back to a model that was never live, then the Staff API shall refuse. | 24 |
| R28 | While `goes_live` is `person`, the engine shall put a model live only when a person asks for it. | 24 |
| R29 | While a bank has set no training setting, the engine and the trainer shall use the starting values. | 21 |
| R30 | If the foundation uses anything about fraud, then the build shall fail. | 21 |
| R31 | When another use plugs in its own examples, training program, place, comparison and model, the foundation shall run it without a change. | 21, 22, 24 |
| R32 | When the trainer is told to stop, it shall give its run back without counting the attempt. | 21 |
| R33 | When a trainer takes over a run whose training goes on in another place, it shall follow that training and not start a second one. | 21 |

## Industry practice

- **When to train.** [Google Cloud](https://docs.cloud.google.com/architecture/mlops-continuous-delivery-and-automation-pipelines-in-machine-learning) lists: when asked, on a schedule, with new data, and when results get worse. This design uses the first two, and new data decides whether to skip.
- **Before and after training.** The same guide stops the run when the data is wrong, compares the new model with the current one, also on "various segments of the data", and keeps the previous one to go back to. This design does all four.
- **Save the facts when deciding.** [Google's rules 29 and 32](https://developers.google.com/machine-learning/guides/rules-of-ml).
- **Test on later days than those learned from.** Rule 33: with data until January 5th, "test the model on the data from January 6th and after."
- **Late reports.** [A study of 75 million card payments](https://boracchi.faculty.polimi.it/docs/2017_FraudsTNNLS.pdf) treats payments nobody disputed as genuine after a waiting time, uses random forests, and trains each day.
- **Side by side, and records.** [Uber](https://www.uber.com/blog/michelangelo-machine-learning-platform/) compares models with "side-by-side A/B testing", and keeps with each model a "reference to training and test data sets". Google's guide keeps the versions of the code that ran. Uber's test may let both models decide. Here only the current one does.
- **Only the current model answers.** With [Amazon SageMaker's shadow tests](https://docs.aws.amazon.com/sagemaker/latest/dg/shadow-tests.html), "only the responses of the production variant are returned". [The default is 7 days, and the most is 30](https://docs.aws.amazon.com/sagemaker/latest/dg/shadow-tests-create.html), as here.
- **One process, many kinds of training.** With [Amazon SageMaker](https://docs.aws.amazon.com/sagemaker/latest/dg/your-algorithms-training-algo-output.md), any training program reads from one folder and writes "all final model artifacts" to another. Its [exit code](https://docs.aws.amazon.com/sagemaker/latest/dg/your-algorithms-training-signal-success-failure.md) says whether it worked, and a file says why not. With [TFX](https://www.tensorflow.org/tfx/guide/evaluator), the user chooses the measures by which a new model is better. [Kubeflow Trainer](https://www.kubeflow.org/docs/components/trainer/overview/) runs many kinds of training, also of language models, over many machines.
- **By a person or by itself: both exist.** [Databricks](https://docs.databricks.com/aws/en/mlflow/deployment-job) can put a better model in use by itself, or wait until "an approver can approve the model version in the UI by clicking Approve". [Thoughtworks](https://www.thoughtworks.com/en-us/insights/blog/using-cd-machine-learning-models-tackle-fraud) describes a card fraud system where new models run in shadow, and a "final governance evaluation" comes before one takes over.

Two departures. The study trains each day, and this design about every 3, as the user asked. The study also found better alerts with one model for the investigators' answers and another for late reports. This design has one model, because staff answers are few at first. Try two when there are enough.

## Facts it relies on

Read on 2026-12-25.

| Topic | Fact | Source |
|---|---|---|
| Training from the beginning | `RandomForestClassifier` is not among the models that learn step by step | [scikit-learn](https://scikit-learn.org/stable/computing/scaling_strategies.html) |
| Splitting a forest | Its trees can be trained at the same time | [scikit-learn](https://scikit-learn.org/stable/modules/ensemble.html) |
| Taking a run | With `SKIP LOCKED`, rows that another program has locked are skipped | [SELECT](https://www.postgresql.org/docs/17/sql-select.html) |
| Reading from a copy | A read that holds up the copy for too long is cancelled | [Hot standby](https://www.postgresql.org/docs/17/hot-standby.html) |
| Size of the facts | `real` takes 4 bytes. The declared size of an array is not enforced, so the engine checks the count | [Numbers](https://www.postgresql.org/docs/17/datatype-numeric.html), [arrays](https://www.postgresql.org/docs/17/arrays.html) |
| Size of the model | One value can hold up to 1 GB. `model.json` is 6.2 MB | [TOAST](https://www.postgresql.org/docs/17/storage-toast.html) |

## Who sells this

Read on 2026-12-25, on the vendors' own pages unless the row says otherwise. These are the vendors' claims. "No" means that the pages we read do not say it, not that the product lacks it.

| Product | Decides live | Trains again on the bank's reports | New model beside the live one | A person approves | Goes back | Records data and code | In the bank's own servers |
|---|---|---|---|---|---|---|---|
| **This design** | Yes | Yes, on a schedule | Yes | The bank chooses | Yes | Yes | Yes |
| [IBM Safer Payments](https://www.ibm.com/products/safer-payments) | Yes | No | Partly: tests models on live data | No | [Named in a course](https://trainocate.com/courses/ibm/6a330g) by a training partner | No | Yes |
| [Feedzai](https://www.feedzai.com/riskops/) | Yes | Partly: "faster model re-training" | Partly: "challenger testing" | No | No | Partly: "audit trails, and model governance" | No |
| [Sardine](https://docs.sardine.ai/guides/public/getting-started/what-powers-sardine) | Yes | No | For rules only | For rules only | No | No | No |
| [Unit21](https://unit21.ai/solutions/fraud-detection) | Yes, with rules | No | For rules only | No | No | No | No |
| Hawk, from [a press report](https://thepaypers.com/fraud-and-fincrime/news/hawks-analytics-studio-brings-ai-lifecycle-control-to-fraud-teams) | No | Partly, as a service | No | No | No | Partly: "version control, and documentation" | No |
| [Databricks](https://docs.databricks.com/aws/en/machine-learning/mlops/mlops-workflow) with [MLflow](https://mlflow.org/docs/latest/ml/model-registry) | A toolbox, not a fraud product | Yes, scheduled | A/B test or gradual rollout | Yes | Yes | Yes | Not checked |

No page showed all seven. IBM comes closest among the fraud products, and Databricks among the toolboxes. Featurespace's pages gave no answer: they describe models that learn by themselves in general words only. Hawk's own site could not be read.
