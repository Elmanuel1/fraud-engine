# Plan: the training module

What to build for [training.md](training.md), one pull request at a time. Requirements R1 to R33 are [there](training.md#requirements), and the reasons are in [decisions.md](decisions.md) and [training.md](training.md#decided-by-claude-open-to-veto). Nothing starts without the user's go-ahead, one task at a time.

## Order

Tasks 9 to 16 are in [services.md](services.md#tasks).

1. Tasks 9 and 10: the engine takes many requests at once, and runs as a service.
2. Tasks 17 and 18: the tables, then saving decisions and reports. They come before task 11, which reads saved decisions. From this day the bank collects the examples that training needs.
3. Tasks 11 to 13: the Payments API and the Staff API.
4. Tasks 19 to 24, in the order below.

| Pull request | What changes for the bank when it is live | Size, in points | Needs |
|---|---|---|---|
| 17 Tables and rights | Nothing | 3 | 10 |
| 18a Save every report | Nothing visible | 2 | 17 |
| 18b Save every decision | Each decision is kept. It takes a little longer | 4 | 17 |
| 19a `train.py` learns from given examples | Nothing | 2 | None |
| 19b Pick the examples | Nothing | 4 | 18a, 18b, 19a |
| 20 The comparison | Nothing | 4 | 19b |
| 21a The training settings | Staff can see and change them. Nothing reads them yet | 3 | 13 |
| 21b The foundation | Nothing | 4 | 17, 21a |
| 21c The fraud trainer | Nothing. The bank starts it when 24 is live | 2 | 20, 21b |
| 22 Side by side | Nothing, for the same reason | 3 | 21c |
| 23 Change models while running | Nothing, until a model goes live | 4 | 9b, 21c |
| 24 The Staff API's five calls, and going live | Training runs on its schedule. Staff can train now, use or refuse a model, and go back | 4 | 13, 21c, 22, 23 |

The size compares the pull requests with each other, and 4 is the most one may have. Each pull request can be live on its own. File names follow [the folders](plan.md#the-folders), and no file passes 200 lines. Paths are inside `engine-go/` unless they start with `fraudengine/`. Tasks 9 to 13 change the code first, so the file list is checked again when a task starts.

**Foundation and fraud.** [The foundation](training.md#one-foundation-for-any-kind-of-model) is in the folders `internal/{model,service,repository,controller}/training`. Everything else here is about fraud or belongs to the engine, except `internal/logic/comparison`, which counts "yes" and "no" answers and knows nothing of fraud.

`service/training` has four interfaces, and the commands put them together:

| Interface | What it gives |
|---|---|
| `Use` | The examples and whether there are enough. The training program. The text to save, made from the folder the program left. The comparison. From 22, a day side by side. From 23, whether a model can be loaded |
| `Place` | Start a job. Its state: going on, done with its folder, failed with a reason, or not known, which means that the place has no such job. Stop it |
| `Runs` | The database |
| `Settings` | The foundation's three settings, and the use's own |

A new linter rule lets the four folders use only each other, as [the folders](plan.md#the-folders) allow, and the shared error format of the Staff API. `repository/training` may also use PostgreSQL.

## Pull request 17: the tables and the rights

Files: `flyway/V7__create_the_training_tables.sql`, `flyway/V8__let_the_engine_and_the_trainer_use_them.sql`, `flyway/training_test.go`, `internal/postgrestest/postgrestest.go` (a second user), `Makefile` (its name). If other migrations come first, the numbers move up.

V7 is the SQL in [training.md](training.md#four-new-tables). V8:

```sql
GRANT SELECT, INSERT ON fraud_reports, fact_lists, payment_checks TO ${engine_role};
GRANT SELECT ON training_runs TO ${engine_role};
GRANT INSERT (source, started_by, status, attempts, asked_at, finished_at, numbers, model, decided_by, decided_at, note)
  ON training_runs TO ${engine_role};
GRANT UPDATE (status, decided_by, decided_at, note) ON training_runs TO ${engine_role};

GRANT SELECT ON fraud_reports, fact_lists, payment_checks, payments, settings_versions, training_runs TO ${trainer_role};
GRANT SELECT (review_id, account_id, verdict, decided_at)  ON reviews         TO ${trainer_role};
GRANT SELECT (payment_id, account_id, status, decided_at)  ON paused_payments TO ${trainer_role};
GRANT SELECT (account_id, customer_type)                   ON customers       TO ${trainer_role};
GRANT INSERT (source, status, attempts, asked_at) ON training_runs TO ${trainer_role};
GRANT UPDATE (status, attempts, alive_at, finished_at, learned_until, learned_from, code_version,
              numbers, problem, model) ON training_runs TO ${trainer_role};

ALTER TABLE training_runs ENABLE ROW LEVEL SECURITY;
CREATE POLICY engine_all      ON training_runs            TO ${engine_role}  USING (true);
CREATE POLICY trainer_reads   ON training_runs FOR SELECT TO ${trainer_role} USING (true);
CREATE POLICY trainer_adds    ON training_runs FOR INSERT TO ${trainer_role} WITH CHECK (decided_by IS NULL);
CREATE POLICY trainer_changes ON training_runs FOR UPDATE TO ${trainer_role} USING (decided_by IS NULL);
```

Tests, each as the user it is about:

- Each right above works. Every other change, delete and table change is refused, for both users.
- Refused by the tables: a second active run, a second live model, a live model that does not say who decided, a decision without a reason (R3, R23).
- The trainer's change of a decided run, also of its `model`, changes no row (R21).
- `TestTheEngineCanUpdateOnlySevenColumns` in `flyway/memory_test.go` gets the four columns of `training_runs`.

## Pull request 18a: save every report

Files: `internal/repository/{fraud_reports,repository}.go`, `internal/service/{reports,payments,services}.go`, their tests.

`PaymentService.Reported` saves the report for every kind of payment the engine knows. What it does for transfers stays the same.

| Step | Statement |
|---|---|
| Read the payment | As today |
| Save the report | `INSERT INTO fraud_reports ... ON CONFLICT DO NOTHING` |
| A transfer only: the sign, and the victim's connection | As today |

Tests: a reported withdrawal is saved and adds no sign (R15). A second report changes nothing. All 14 recorded banks give the same decisions.

## Pull request 18b: save every decision

Files: `internal/repository/{payment_checks,reviews,repository}.go`, `internal/service/{fraud,checks_kept,services}.go`, `internal/model/payment_check.go`, their tests, `cmd/decisioncheck` (speed).

`FraudService.Check` makes the facts also when no model is loaded. It saves the row before it answers. When saving fails, it returns an error, and the payment does not go (C9). Saving gets one minute at most, and `checked_at` is the database's own clock when the `INSERT` starts. So a decision is in the database within a minute of its time, or never.

| Step | Statement |
|---|---|
| The rules refuse and the model agrees, or there is no model: is a review waiting | One `SELECT` on `reviews` for both accounts, by `one_waiting_review` |
| The model doubts a refusal | As today. `ShowDoubted` already answers this |
| The list of facts, once for each start and each new list | `INSERT INTO fact_lists ... ON CONFLICT DO NOTHING`, then `SELECT` |
| Save the decision | One `INSERT INTO payment_checks` |

Tests: the saved facts equal those of `cmd/trainingfacts` on a practice bank. The rules' decision, the answer and `in_review` give the same action, score and warning again through `WithModel` (R1, R16). A failed save gives an error (R2), and so does one that takes longer than its minute. 99% of decisions stay under 100 ms, not counting the graph (S1).

## Pull request 19a: `train.py` learns from given examples

Files: `fraudengine/train.py`, `fraudengine/given.py`, `tests/test_given.py`.

This is the fraud use's training program, so it may know about fraud.

- `--data` stays as it is, for the practice banks. `--examples FOLDER` is a second way in, for the trainer. A call names exactly one of the two. With `--examples`, `--out FOLDER` gets the model, or the file `failure` with the reason. In the file of examples, the first line has the names of the facts and the settings in use. Each other line has the facts of one payment and whether it was fraud.
- It uses `learn` as it is, so the practice banks train as before.
- `requirements.txt` also fixes the version of numpy, and a new file `.python-version` that of Python.

Tests: a practice bank given as examples makes the same `model.json` as `--data` does. The same file gives the same model twice. A file with a missing or broken fact is refused, and so is a call with both ways in, or none.

## Pull request 19b: pick the examples

Files: `internal/logic/examples/{answers,days}.go`, `internal/repository/{answers,checks_of_a_day}.go`, `internal/service/fraud_examples.go`, their tests.

`logic/examples` says what a payment counts as, by the [table](training.md#what-it-learns-from), and which days are for training and for the test. All reads go to the copy of the database:

| Read | Statement | How often |
|---|---|---|
| Reports with their payments | `SELECT` from `fraud_reports` joined to `payments` | Once for each month |
| Accounts answered as a mule | `SELECT` on `reviews`. The latest answer counts | Once |
| Money those accounts passed on | `SELECT` on `payments` by `payments_sent`, where `passed_on` | Once for each 1,000 accounts |
| Refused by staff | `SELECT` on `paused_payments` with `REFUSED` | Once |
| First and last id of a day | Two reads by `checks_by_time` | Each day |
| Honest candidates | `SELECT` on `payment_checks` by random ids between those two | Each day, until it has its share or every id of the day was tried |
| Did it go through, was it reported | `SELECT` on `payments` and `fraud_reports` for those payment ids | Each day |
| The last check of each payment | `SELECT DISTINCT ON (payment_id)` by `checks_of_payment` | Each day |
| The customer type of the accounts in the test | `SELECT` on `customers` by `account_id` | Once for each 1,000 accounts |

About 1,000 honest payments a day are needed for training, and 50,000 a day for the test. So a run reads a small part of the table, also at one million payments a day. The share is the most a day gives. No id is tried twice, so a quiet day gives the honest payments it has, and the reading ends.

Tests, on a practice bank: the examples are exactly those the table names (R4). A reported withdrawal is fraud. A payment of a mule that did not pass money on is left out and counted. Each test payment has the customer type of the account that sent it. The same run picks the same examples again. A day with fewer honest payments than its share gives all of them, and a day with none gives none.

## Pull request 20: the comparison

Files: `internal/logic/comparison/{counts,better,groups}.go`, `internal/service/fraud_comparison.go`, `internal/logic/learned/file.go` (also reads from memory), their tests.

This is what "better" means for fraud. It gives the facts of each test payment to both models, then calls `WithModel` with the saved rules' decision and `in_review`. The current model is the live run's, or the one in `FRAUD_MODEL_FILE`. With neither, the rules' decision stands in for the current model's (R13). It counts right and wrong for fraud and for honest payments, for all and for each group. No new statement: the facts and the customer types come from 19b.

Tests: a model against itself is `NOT_BETTER`. So is one trained on wrong answers (R7). It works against a live run, against the file and against the rules alone (R13). A model made worse for students only is marked for students (R19). `WithModel` is the engine's own, and nothing is written while comparing.

## Pull request 21a: the training settings

Files: `internal/model/training/settings.go`, `internal/logic/choices/{training.toml,load.go,change.go,model.go,checks.go}`, `internal/model/settings/settings.go`, `fraudengine/{training.toml,settings.py}`, `tests/test_settings.py`, the recorded banks.

- The three settings of the foundation keep their type in `internal/model/training`, and the engine's settings include it. The others are about fraud.
- The new section is `training`, with the settings and [their limits](training.md#settings-staff-can-change). It has a file of its own, because `defaults.toml` is over 200 lines. The limits always leave at least 3 months to learn from.
- The bank may change it. The model does not read it, so a change does not say "train again".
- A new setting changes the version of the settings, so the 14 banks are recorded again. No decision may differ.

Tests: a value outside its limits is refused, and so is any `goes_live` but the two (R18). A bank that has set nothing gets the starting values (R29). A changed training setting changes no fact and no decision.

## Pull request 21b: the foundation

Files: `internal/model/training/run.go`, `internal/service/training/{interfaces,runs,steps,metrics}.go`, `internal/repository/training/runs.go`, `internal/service/training/this_machine.go` (the first place), `.golangci.yml`, their tests.

| Step | Statement on the main database |
|---|---|
| Is a run due, by the days between runs | `SELECT` the newest runs, and the settings in use |
| Add a scheduled run | `INSERT ... ON CONFLICT DO NOTHING`, on `one_active_run` |
| Take a `WAITING` run, or a `RUNNING` one that is silent for 10 minutes | `SELECT ... FOR UPDATE SKIP LOCKED`, then `UPDATE` to `RUNNING` with the next attempt number and `alive_at` set to now, in one transaction. The first time, it also saves the settings in use in `numbers`. Later steps read them from there |
| What the last run that trained learned from, and the live model | `SELECT learned_from` of the newest run with a model that is not a `ROLLBACK`. `SELECT model` of the live run |
| Save the examples, before the training starts | `UPDATE learned_from` and `learned_until`, and the days of the test in `numbers`. A run that already has them keeps them, so nothing is picked twice |
| Before each new job starts | `UPDATE code_version`. A trainer that follows a job, or uses a finished one, leaves it as it is |
| Sign of life, each minute | `UPDATE alive_at` |
| Too few frauds, or wrong data | `UPDATE` to `SKIPPED` or `FAILED` with the reason, at once |
| An attempt fails | `UPDATE` to `WAITING` with the reason and one more failure in `numbers`, or to `FAILED` on the third failure. When it was the training that failed, also one more failed training |
| Told to stop | `UPDATE` to `WAITING`. It is not a failure |
| Finish | In one transaction: `SELECT` its own run `FOR UPDATE`. `SELECT` the id of the live run. If that is the one it compared with, `UPDATE` with the result. Otherwise compare again |

**Late trainers.** Once a trainer has taken a run, each statement that changes the run does so only while it is still `RUNNING` with the trainer's own attempt number. That number only goes up. A trainer that changes no row stops working on the run, and starts no job.

**A job started too late.** A trainer can stand still between its last `UPDATE` and the start of the job, and wake up after another trainer took the run. The place cannot see that, because it knows nothing of the database. So the trainer gives a sign of life right after it starts a job. When that changes no row, it reads the run. If the run is over or its job now has another name, nobody follows the job just started, and the trainer stops it. If the name is the same, the other trainer follows that job, and it is left alone. On the trainer's own machine nobody else can follow it, so there the trainer always stops it.

The other trainer may be about to save that this job failed. So each time a trainer's save of a failed training or `FAILED` changed the row, it then stops the job with the earlier name. Stopping a job that is not there does nothing. So either the late trainer sees what was saved and stops its job, or the other trainer stops it. A job can still be left when a trainer is killed before it can stop it, or when the place does not answer the stop. Such a job ends by itself, and costs computing time only.

**What counts as a failure.** Any step fails, also picking the examples when the copy of the database cannot be reached. A trainer that takes over a silent one asks the place first:

| The place says | What the trainer does |
|---|---|
| Going on | Follows the job. Nothing is counted |
| Done | Goes on from the job's folder. Counts one failure, because a later step may have stopped the trainer before |
| Failed, or not known | Counts one failure, and one failed training if the examples were already saved |
| No answer | Asks again each minute, and counts nothing. After a day the run is `FAILED`, and the reason names the job, so that a person can stop it |

**Stopping a job.** A training on the trainer's own machine stops when the trainer is told to stop. A trainer that is killed cannot stop anything: its training then ends by itself later, or with the machine. It costs computing time only, because the next attempt gets a new name and a folder of its own. In another place, a job is stopped only when its run becomes `FAILED`, when its training was saved as failed, or when it was started too late. The trainer stops the job of a failed run or a failed training only after its own save changed the row. When the save changes no row, or the database cannot be reached, the run may belong to another trainer, and the job is left alone. After a first or second failure of another step the job goes on, and the next attempt follows it.

**The job's name** is the run's id and the number of failed trainings, which is in `numbers`. A failure of another step does not change the name, so a finished training is not done again while the place still has its folder. Starting a job that the place already has gives that job. So a trainer that takes over finds it, and a training that failed gets a new job.

**The training program** gets one folder with the examples and its settings, and leaves the model in another. Exit code 0 means that it worked. Otherwise the file `failure` holds the reason.

Tests, with two made-up uses and no fraud part in the program (R31): loans, trained on this machine, and a large model that trains in a made-up other place, is judged by a score and is saved as an address.

- It is stopped at each step and finishes after a restart (R6). A trainer that comes back after its run was given to another one changes nothing. Two trainers do one run, also when the second looks right after the first took it. A trainer that crashes in its first minute does not block the run.
- Told to stop, it gives its run back. When a newer version then trains again, the run names the newer one (R12). Three such stops do not fail the run (R32). Told to stop when its run is already side by side, it changes nothing. A save that comes after the stop changes nothing.
- The next trainer follows a training in the other place and starts no second one, also when three trainers went silent meanwhile (R33). The run keeps the examples it started with, also when a new answer arrived in between.
- A training that failed in the other place gets a new job. No job is left running when the run becomes `FAILED` and the place answers. When another step fails, the job goes on, and one failure is counted. A late trainer that wakes up before its last `UPDATE` starts no job. One that wakes up after it, when the run has already failed or has a job with another name, stops the job it started. When the name is still the same, it leaves a job in another place alone, and stops one on its own machine. When it starts the job just before the other trainer saves the failure, the other trainer stops it. A late trainer whose step fails does not stop the job that another one follows. A training that worked is not done again when the comparison fails, or when the trainer was silent while the job finished. A place that gives no answer for some minutes counts as nothing.
- A run starts when the days between runs have passed, and never with 0 (R24). Going back during a run makes it compare again. A setting changed during a run counts from the next one, also when the trainer restarts in between (R17).
- A training on this machine that ends with another exit code is tried again, and the third time gives `FAILED` with its reason. After a trainer is killed, a training it left behind changes nothing in the next attempt. The temporary folders stay until the run ends, and are then gone, after success and after failure.
- A planted use of a fraud part, in each of the four folders, fails the build (R30).
- A wrong password and a wrong certificate are each counted. Five of the trainer's [signals](training.md#signals) have the right value after a run that failed, was skipped and is ready.

## Pull request 21c: the fraud trainer

Files: `cmd/trainer/main.go`, `internal/service/{fraud_use,enough_fraud}.go`, their tests, `README.md`.

It plugs the fraud part into the foundation, with `train.py` as the training program. Its statements are those of 19b and 21b.

It reads its settings from environment variables: both database addresses, `FRAUD_MODEL_FILE` as the engine has it, the folder for temporary files and the command for Python. It has no address of its own that others can call. It is packaged as task 10 packages the engine, with Python and the fixed libraries added.

Tests: too few new frauds gives `SKIPPED` (R5), also before the first model (R25). No reports for 30 days, or a missing fact, gives `FAILED` (R26), also when there are too few new frauds. The run holds its examples and code version (R12). The signal for missed frauds and stopped honest payments has the right value. A practice bank gets its first model from the database, from beginning to end.

## Pull request 22: side by side

Files: `internal/service/training/{interfaces,steps,side_by_side}.go`, `internal/repository/training/runs.go`, `internal/logic/comparison/days.go`, and for fraud `internal/repository/checks_of_a_day.go`, `internal/service/{fraud_use,fraud_day}.go`, their tests.

The first day is the first whole day after the run became `SIDE_BY_SIDE`. The run saves that date when it finishes training.

| Step | Statement |
|---|---|
| Does the copy hold the whole day | `SELECT pg_last_xact_replay_timestamp()` where payments are read. It must be at least a minute after the end of the day, because a decision is saved within a minute (18b). Empty means that this is not a copy, so nothing has to be waited for |
| The day's decisions | `SELECT` on `payment_checks` by `checks_by_time`, read in parts of 10,000 |
| Save the day | One `UPDATE` that adds the day to `numbers`, where the run is still `SIDE_BY_SIDE` and this is the next day: the first day when none is saved, or else the day after the last saved one. Otherwise it changes no row, and the trainer reads the run again |
| The last day is done | One `UPDATE` to `READY`, where the run is still `SIDE_BY_SIDE` and has all its days |

Tests: the current model beside itself never disagrees. Stopped halfway through a day, it counts no payment twice and misses none (R11). Two trainers that save days at the same time, also the first day, lose none and add none twice. Both made-up uses run side by side too (R31). A run refused in the meantime stays refused. The number of days is the one the run started with (R17). A refusal only the new model doubts gets the decision the engine would give. It also runs beside the rules alone (R13). A copy that is behind makes it wait, and so does one that is less than a minute past the end of the day, and one address for both does not. Decisions and their speed stay the same.

## Pull request 23: change models while running

Files: `internal/service/training/{interfaces,live_model}.go` (watches for another live run), `internal/service/fraud_use.go`, the engine's command of task 10, `internal/service/{settings_in_use,model_in_use,services}.go`, `internal/repository/training/runs.go`, the metrics file of task 10, their tests.

- Every minute, each copy reads the id of the live run. When it is another one, it loads the model in the background, and then changes over as below.
- A payment takes the model and the settings together at its beginning and keeps them to its end. Task 9 makes this safe for many payments at once. The change is made under the lock of 9b, and an older run never replaces a newer one. The id of the live run only rises, because going back adds a row.
- The checks that new settings get from the model (L6), a new model gets from the settings.
- **The newest settings and the newest model are tried together first.** A version also remembers the newest settings and the newest model that were loaded, even when they are not in use. When either changes, the engine tries three things in this order, under the lock, and takes the first that fits: the newest settings with the newest model, then the one that has just come with the other one in use, then what is in use already. When the newest two are not both in use, it writes one `ERROR` for that change. Until the next change, two copies can then use different pairs, because each keeps what it had.
- For example, settings 7 go live and do not fit the model in use, so the engine stays on settings 6. Then the model that learned with 7 goes live. It does not fit 6, but the two new ones fit each other, so both are used from the next payment on. It works the same when the model comes first.

| Step | Statement |
|---|---|
| Which model is live, each minute | `SELECT id` where `LIVE`, by `one_live_model` |
| Load it | `SELECT model` by id |

Tests: payments go on during the change, and each uses one model (R9). Settings and a model that change at the same moment, and fit each other, are both in use afterwards, in either order. That holds too when each fits only the other, and not what was in use before. A broken model leaves the current one in use, with one `ERROR` (R10). A restart keeps the live one. Going back to the start works with a file and with the rules alone (R14). The metrics name the model in use, and the share of payments stopped for each model.

## Pull request 24: the Staff API's five calls, and going live

Files: the commands of the engine and the Staff API, `internal/controller/training/runs.go`, `internal/service/training/{going_live,requests}.go`, `internal/model/training/errors.go`, `internal/repository/training/decisions.go`, their tests, `.specs/fraud-engine-go/api-formats.md`.

| Call | Statements, in one transaction each |
|---|---|
| Train now | `INSERT ... ON CONFLICT DO NOTHING` of a `WAITING` run, on `one_active_run`. When it adds no row, `SELECT` the id of the active run for the `409` |
| A repeat, before each decision and each going back | `SELECT` this run, or the live run. The same decision already saved, or that model already in use, gives `200` and changes nothing |
| List, and one run | One `SELECT`, without the model's text |
| Use it | The model is loaded and checked first, with the settings that are live in the database, also when this copy could not use them yet. Then `SELECT` this run `FOR UPDATE` where it is `READY`, `UPDATE` the live run to `REPLACED`, and `UPDATE` this one to `LIVE` |
| By itself, each minute, when the setting says so | `SELECT` a `READY` run. Then the same, with `SETTING` as `decided_by`, the time, and a fixed note |
| Refuse | `UPDATE` to `REJECTED` where it is `SIDE_BY_SIDE` or `READY` |
| Go back, to a `REPLACED` run or the start | The earlier model is checked in the same way first (R22). `SELECT` the active run `FOR UPDATE`, and `UPDATE` it to `REJECTED` when it is side by side or ready. `UPDATE` the live run to `REPLACED`. `INSERT` the `ROLLBACK` run as `LIVE`, with the id of the run it came from in `numbers` |

Every transaction takes the active run first and the live run second, so two of them never wait for each other. When a call is not a repeat and the run is not in the expected state, nothing changes. The call reads the run once more, so that the same decision sent twice at once still gets `200`, and otherwise answers `409`.

Tests: "train now" gets `409` with the address of the active run, in each of its four states (R3). With `person`, a ready model waits (R28). With `by_itself`, three engine copies put it live once (R8). Two people who use and refuse it at once get one result. A model that cannot be loaded, or does not fit the live settings, does not go live, also when going back (R22). Going back refuses the new model that is ready (R20). Going back to a run that was refused, not better or ready is refused (R27). Nobody can give the name `SETTING`. The groups are in the answer (R19). A repeated decision or going back gives `200`, also when both arrive at once, and the opposite decision gives `409`. The model of each made-up use goes live and back (R31).

## What goes away

Nothing a bank uses today. Two things change:

- A bank without a model waits longer for each decision, because its facts are made too (18b). Training needs them.
- `FRAUD_MODEL_FILE` counts only while no trained model is live.

## Security checks

The ids are the rows of the security checklist.

| Connection | Encryption | Who is trusted | How it signs in |
|---|---|---|---|
| Trainer to the main database, and to the copy | TLS 1.2 or newer, `sslmode=verify-full`, which also checks the host name | The bank's certificate authority only | The trainer's own user. The password comes from an environment variable |
| Trainer to the bank's metrics collector, over OTLP | TLS 1.2 or newer, with the host name checked | The bank's certificate authority only | A token from an environment variable, when the collector asks for one |

| Check | Result |
|---|---|
| Connections (T1 to T6, T8, P3) | PASS, as above |
| Secrets (A1 to A3) | PASS. Only in environment variables, and never in a log line |
| Least privilege (A7) | PASS. A database user of its own. It reads named columns only of the tables with people's answers and types. It cannot put a model live, change a decided run, or delete. The engine puts models live |
| Injection (I2, I3) | PASS. Every value is a bound parameter. `train.py` is started with a list of arguments and no shell |
| Unsafe files (I4) | PASS. The model is JSON, and the loader checks it as today. No pickle is written or read |
| Two people | PASS. A second person approves every new value of the training settings, also of the schedule and of `goes_live`. One person can go back to an earlier approved version, as today. Using a model takes one person or none, as the bank chose |
| Personal data (PII5) | PASS. The examples hold numbers only: no name, BVN or account number. The temporary folder can be read only by the trainer, and is emptied when a run ends |
| Logs (L2, PII3) | PASS. Ids and counts only. The list of facts of a payment is not logged |
| Failed sign-ins and certificate checks (L4) | PASS. The trainer counts them in a metric (21b) |
| What comes in (I1) | PASS. The Staff API checks the id, the decision, the name and the reason before anything else (24) |
| What errors say (I6) | PASS. A code and a general message, by the Staff API's own [format](api-formats.md). The reason a run failed holds no SQL, path or password |
| Libraries (D1, D2) | PASS. Versions are fixed in `go.mod` and `requirements.txt` |
| How long records stay (PII7) | Not met for now, as for every other table: nothing is deleted ([C5](decisions.md)) |
| Encryption of the disk (P1) | Not applicable here: the bank runs the database |
| Uploads and outside addresses (F1 to F12, O1 to O6) | Not applicable: none |

## Reliability checks

| Check | Result |
|---|---|
| Payments | They need nothing from the trainer. When it is down for a week, payments go on with the current model |
| Speed | 99% of decisions in under 100 ms, not counting the graph (S1). 18b measures it before it goes live |
| Size | At one million payments a day, `payment_checks` grows about 240 GB a year. A run reads about 1,000 payments for each day it learns from, and side by side reads each day once |
| Stopping | Each step can be done again. A day or a run is saved once, as a whole. A trainer that is told to stop gives its run back |
| Deploying and scaling | [Each part on its own](training.md#each-part-on-its-own) |
| Two copies | One takes the run. The attempt number keeps a late one from saving |
| Going back | One call. Each copy of the engine changes within a minute |
| Signals | In [training.md](training.md#signals). The alarms belong to the infrastructure |

## The most likely ways it fails

1. **Few reports.** A small bank may need years for 1,000 frauds. It keeps the model it started with, and staff can lower the number to 100.
2. **Nobody presses the button.** A ready model waits, and no other is trained. A signal shows it after 3 days. The bank can choose `by_itself`.
3. **Wrong answers from staff.** An honest account answered as a mule teaches the model a mistake. The comparison uses the same answers, so it cannot see this. The latest answer counts, so a corrected one is learned from in the next run.
4. **A model goes live by itself and is bad.** The share of payments stopped is a signal for each model, and the [safety limit](services.md#the-safety-limit) keeps it from stopping everybody. One call goes back.

## Audit of this plan

Done on 2026-12-25.

| Check | Result |
|---|---|
| The code it touches | Two readers listed it, and a third counted it alone: 26 existing files or sets of data. The plan names all of them |
| A second reader of the whole plan | 14 certain and 5 possible findings, all fixed |
| Review before the pull request | The rounds and their findings are in the pull request |
| The user's words | Read from the sessions about this change, those since 2026-12-24 in full and the earlier ones by searching. Each statement on training is a decision in [decisions.md](decisions.md) |
| Repository rules | Files under 200 lines, one migration for tables and one for rights, no more tables or columns than the user approved |
| Security and reliability | The tables above |
| The SQL | Not run. The tests of task 17 run it on PostgreSQL 17 |

**Still open.** Whether a saved decision keeps the suspected kind of fraud. It belongs to task 11, and is listed in [services.md](services.md#to-decide-before-building).
