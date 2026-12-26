# Plan: step 5 of the fraud engine

The Go engine uses the learned model, and remembers the bank's payments in PostgreSQL. The reasons are in [decisions.md](decisions.md), and the requirement IDs are in [requirements.md](requirements.md). Nothing is built until the user says yes, one task at a time.

## The six tables

### Example: Ada pays Bola

Ada sends Bola 50,000 naira. Chidi reported Bola last week.

| Table | What is saved | Example row |
|---|---|---|
| `customers` | Each account at the bank | Ada, opened 1 Jan 2025, student, born 1 Feb 2003 |
| `customer_events` | What happened to an account, and the first use of each phone | Ada, `SIM_SWAPPED`, 23 Dec 09:10 |
| `payments` | Each payment that went through | TXN7, Ada to Bola, 50,000 naira, 23 Dec 10:00, new payer, chain length 1 |
| `warning_signs` | Each reason to watch an account | Bola, `REPORT`, "received a payment reported as fraud", seen in TXN3 |
| `reviews` | Each time a person looked at an account, and the answer | Bola, sent 16 Dec, waiting |
| `doubted_payments` | Refused payments the model doubts, for that person to see | Bola's review, TXN8 |

### Migrations

`V5__create_the_engines_memory.sql`:

```sql
CREATE TABLE customers (
  account_id    text        PRIMARY KEY,
  opened_at     timestamptz NOT NULL,
  customer_type text        NOT NULL,
  born_on       date                      -- empty when the bank does not know it
);

CREATE TABLE customer_events (
  event_id    bigint      GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  account_id  text        NOT NULL,
  kind        text        NOT NULL,
  happened_at timestamptz NOT NULL,
  device_id   text,
  beneficiary text,
  UNIQUE NULLS NOT DISTINCT (account_id, kind, happened_at, device_id, beneficiary)
);
CREATE UNIQUE INDEX first_use_of_a_phone ON customer_events (account_id, device_id) WHERE kind = 'PHONE_SEEN';

CREATE TABLE payments (
  payment_id   text             PRIMARY KEY,
  arrival      bigint           GENERATED ALWAYS AS IDENTITY UNIQUE, -- orders payments made in the same second
  paid_at      timestamptz      NOT NULL,
  from_account text             NOT NULL,
  to_account   text             NOT NULL,
  amount       bigint           NOT NULL CHECK (amount >= 0),        -- in the small unit of the currency
  kind         text             NOT NULL,
  device_id    text,
  passed_on    boolean          NOT NULL,                            -- money that had just arrived
  new_payer    boolean          NOT NULL,                            -- the first payment between these two
  times_usual  double precision NOT NULL,                            -- compared with the payer's average before it
  chain_length integer          NOT NULL CHECK (chain_length >= 1)   -- 1, or one more than the longest payment it passes on
);
CREATE INDEX payments_sent     ON payments (from_account, paid_at, arrival) INCLUDE (amount, to_account, kind);
CREATE INDEX payments_received ON payments (to_account, paid_at, arrival) INCLUDE (amount, from_account, kind, chain_length);

CREATE TABLE warning_signs (
  sign_id    bigint      GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  account_id text        NOT NULL,
  kind       text        NOT NULL,
  standing   text        NOT NULL CHECK (standing IN ('SIGN', 'REMEMBERED', 'COUNTED')),
  reason     text        NOT NULL,
  seen_in    text,                         -- a payment or another account
  seen_at    timestamptz NOT NULL,
  UNIQUE NULLS NOT DISTINCT (account_id, kind, standing, seen_in)
);

CREATE TABLE reviews (
  review_id    bigint      GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  account_id   text        NOT NULL,
  sent_at      timestamptz,                -- empty when a person answered without being asked
  verdict      text        CHECK (verdict IN ('MULE', 'HONEST')),
  decided_by   text,
  decided_at   timestamptz,
  note         text,
  last_sign_id bigint      REFERENCES warning_signs (sign_id), -- the signs the answer covers
  CHECK (sent_at IS NOT NULL OR verdict IS NOT NULL),
  CHECK ((verdict IS NULL) = (decided_by IS NULL)),
  CHECK ((verdict IS NULL) = (decided_at IS NULL)),
  CHECK ((verdict IS NULL) = (note IS NULL)),
  CHECK (verdict IS NOT NULL OR last_sign_id IS NULL)
);
CREATE INDEX reviews_of_account ON reviews (account_id, review_id);
CREATE UNIQUE INDEX one_waiting_review ON reviews (account_id) WHERE verdict IS NULL;

CREATE TABLE doubted_payments (
  review_id  bigint      NOT NULL REFERENCES reviews (review_id),
  payment_id text        NOT NULL,         -- refused, so it is not in payments
  added_at   timestamptz NOT NULL,
  PRIMARY KEY (review_id, payment_id)
);
```

`V6__let_the_engine_use_its_memory.sql`:

```sql
GRANT SELECT, INSERT ON customers, customer_events, payments, warning_signs, reviews, doubted_payments TO ${engine_role};
GRANT UPDATE (customer_type, born_on) ON customers TO ${engine_role};
GRANT UPDATE (verdict, decided_by, decided_at, note, last_sign_id) ON reviews TO ${engine_role};
```

Both files ran on PostgreSQL 17 on 2026-12-23, with `engine` as the role. The allowed actions worked. Deleting, truncating, dropping, creating a table and updating any other column were refused.

### Who paid whom, and how far money has moved

`payments` answers who paid whom: every row has a payer and a receiver. The graph holds only the connections that point to fraud: shared phones, shared owners, and money passed on quickly.

`chain_length` counts how many times money has moved on. Ada pays Bola 50,000 naira: length 1. The next day Bola pays Chidi 48,000 of it: length 2. If Chidi sends 45,000 on, that payment has length 3.

A payment continues a chain when its payer received a payment in the last 72 hours, and it is 50% to 105% of that amount. Its length is one more than the longest such payment, and 1 when there is none. The engine looks at the payer's latest 200 received payments. These four numbers are settings (C18).

The model reads three facts from it: the length of this payment, and the longest chain among the payments each account received in the last 72 hours.

### How signs become a case

`warning_signs.standing` says how a row counts:

- `SIGN`: a reason to watch the account. The latest one sets `Case.WatchedFrom`.
- `REMEMBERED`: a background fact, such as holding many accounts. It counts only next to a strong sign.
- `COUNTED`: a background fact that did count, because a strong sign was there. Saving it keeps old cases the same when the settings change.

A background fact is saved again only when its reason changes. After an "honest" answer, only rows after `last_sign_id` count, except `REMEMBERED` ones. `seen_in` of a `COUNTED` row says what made it count: a new sign, such as `REPORT TXN3`, or the payment that brought the fact, such as `TXN9`. So the same fact can count again after an honest answer, and so can a changed one: going from four accounts to five comes with a payment of its own. A sign or a payment is considered once, so no two rows of a kind share a `seen_in`. Report counts are the `SIGN` rows of kind `REPORT`, and the watchlist is kind `WATCHLIST`. The existing `Case` code works out the case from the rows in order.

## What each call reads and writes

Reads for one decision go together in a `pgx.Batch`. No statement has a subquery.

| Call | PostgreSQL | Graph |
|---|---|---|
| `FraudService.Check` | One batch: both customers, events, totals, signs and reviews, and the first payment ever. For each group of connected accounts: one batch for their latest payments, and one read for their reports. With the facts, three batches for the money trail, each followed by one for the signs of the accounts it found; the first also reads the payments behind the chain facts. If there is a new sign: one transaction. If the model doubts a refusal: the reviews that wait for the two accounts, and one row for each. | Connections of both accounts. With the facts, also how many accounts the owner of each has |
| `PaymentService.Record` | Read whether the payment is saved, whether it passed money on, and whether a report has cut that connection. If it is new: read what the payer received in the last 72 hours, then one transaction that saves the payment, signs and review. | After the transaction, and only when money was passed on quickly: `MERGE` both accounts and `PASSED_TO`. A second call repeats it from what was saved. For a large enough transfer, it reads whether the receiver shares a phone and how many accounts the owner has |
| `PaymentService.Reported` | Read the payment. One transaction for the sign and review. | Cut the victim's connection, as today. Safe to repeat |
| `CustomerService.Listed` | One transaction for the sign and review | None |
| `CustomerService.Happened` | Add one event | None |
| `CustomerService.UsedPhone` | Add the first use | `MERGE` the phone |
| `CustomerService.Add` | Add the customer, or correct type and birth date | `MERGE` the owner |
| `ReviewService.Answer` | One transaction: update the waiting review, or add an answered one | None |
| `ReviewService.ToReview`, `Cases` | Signs, reviews, doubted payments and money received | None |

Two kinds of lock protect the transactions, each held until the transaction ends:

1. Saving a payment locks its payer, so two payments by Ada saved at once each get the right totals. A check takes no lock, so two checks at once do not see each other's payment.
2. Adding signs or reviews locks the account they are about. Each account has a transaction of its own, so nobody holds two of these.

The payer's lock always comes first. A call that holds the second kind never waits for the first, so two calls cannot wait for each other. The graph is never called inside a transaction.

## The folders

Each folder in `engine-go/internal` has one role. The linter fails the build when a folder uses one it may not.

| Folder | Role | May use |
|---|---|---|
| `controller` | Receives requests. Comes with the APIs, tasks 9 to 16 | `service`, `model` |
| `service` | Runs the steps: read, work out, save | `repository`, `logic`, `model` |
| `repository` | All database code, for PostgreSQL and the graph | `model` |
| `logic` | Works things out from what it is given | `logic`, `model` |
| `model` | Only holds data | `model` |

The services are `FraudService`, `PaymentService`, `CustomerService`, `ReviewService`, `HeldPaymentService` and `SettingsService`. The [engine's README](../../engine-go/README.md) says what each does.

## Tasks in order

Each task leaves every existing check passing. The first six change no decision on the recorded banks.

| # | Task | Requirements | Files | Proof |
|---|---|---|---|---|
| 1, done | **Save the model as JSON.** Python writes and reads it; Go reads it and gives the probability. | L1, L2, L3 | `internal/logic/learned`, `internal/model/forest.go`. `model.py`, `learning.py`, `train.py`, `__main__.py`, `test_model.py`, `test_learning.py`, `test_settings.py` | Same probability as scikit-learn on 4,000 payments. Broken files are refused |
| 2, done | **Add the six tables.** Nothing reads them yet. | M7 | `flyway/V5`, `V6`, `flyway/memory_test.go` | A test for each allowed and refused right |
| 3, done | **Customers, events and payments come from the database.** Each payment is saved with its chain length. | M1, M3, M4, M5, M11 | `internal/logic/passing/chain.go`, `internal/repository/{customers,events,payments,totals}.go`, `internal/service/payments.go`, `cmd/decisioncheck`, `.golangci.yml` | All 14 recorded banks match. Repeated calls change nothing. Chain lengths match a plain search |
| 4, done | **Signs and reviews come from the database.** An answer needs a name and a reason. | M1, M3, M5, M6, M8, M9, M10 | `internal/logic/cases`, `internal/repository/reviews.go`, `internal/service/{reviews,warning_signs,reports}.go` | All cases match. Two servers add a sign at once |
| 5, done | **The graph's own lists go, and ordinary payments leave the graph.** Reports and latest payments come from the database, and phones and owners from the graph. | M1, M2, M12, S1 | `internal/logic/suspicion`, `internal/repository/{graph,graph_nodes,latest,reports}.go`, `internal/service/connections.go`, `cmd/graphcheck`, `cmd/decisioncheck`. `PAID` also goes from Python's `graph.py`, `test_engine.py` and `README.md` | All 14 recorded banks match with a new engine for every step. Two servers work. Speed is measured |
| 6, done | **Go makes the 70 facts**, three of them about chains. No decision uses them. | L5, S2 | `internal/logic/facts`, `internal/repository/around.go`, `internal/service/facts.go`, `internal/model/around.go`, `cmd/decisioncheck`. New settings in both `defaults.toml`. `chains.py`, `history.py`, `trails.py`, `replay.py`, `tests/record_bank.py` | Every fact matches Python as a 32-bit number on all 14 recorded banks, and no action, score, reason or case differs |
| 7, done | **The model takes part in decisions.** Warn, hold, ask for proof, and `Case.ToCheck`. | L3, L4, L6, L7, D1 to D8 | `internal/logic/scoring/{model,judge}.go`, `internal/logic/learned/{settings,probability}.go`, `internal/repository/doubted.go`, `internal/service/{fraud,services,settings_in_use,reviews}.go`, `cmd/decisioncheck`, `tests/record_bank.py` | Actions, scores, reasons, warnings and payments to check match Python on all 14 banks: 846,546 decisions and 2,097 cases, 0 different |
| 8, done | **Train from Go's facts.** Both READMEs are updated. | T1 to T3, S1 | New `cmd/trainingfacts`, `internal/bankfiles`. `train.py`, `replay.py`, `settings.py`, `model.json`, `cmd/decisioncheck`, READMEs, `test_train.py`, `test_learning.py` | Go's facts equal Python's as 32-bit numbers, and give the same training examples, on all 24 training banks. `model.json` is [compared](dependencies.md#do-chains-loops-and-groups-catch-more-fraud) with a model without the chain facts and with one trained again, on 24 banks none has seen. All 14 recorded banks match: 845,526 decisions and 2,072 cases, 0 different |

The APIs that let other systems call the engine come after task 8, as tasks 9 to 16 in [services.md](services.md).

The recorder is `tests/record_bank.py`. It records decisions, warnings, cases and facts and, with a model, the probability and the payments to check. New settings change the settings version, so the fixtures are recorded again whenever a setting is added.

Details that are easy to get wrong:

- An account already answered as a mule is not sent to a person again, so `reviews` has no new row for it.
- An answer covers the signs up to `last_sign_seen`, the last one the person saw. A sign that came while they were reading still counts. The Staff API brings this limit (task 13 in [services.md](services.md)). `ReviewService.Answer` alone covers every sign saved before it.
- Money received counts from the first sign on, by the time of the payment, and includes reported payments from before it. It is the same for an account at another bank. Each payment counts once.
- A password reset saves the first use of its phone, but adds no connection to the graph.
- "Times usual" counts every kind of payment in the facts, and transfers only in the rules. The two totals stay separate.
- Facts are made after the evidence and before the payment is saved.
- Sums run in the order payments arrived, never over a Go map. `float64(x*y) + z` stops Go from combining two operations.
- "In the last 7 days" includes the exact start; the payment pattern's "last 3 days" does not.
- `logic/cases` does not read the money received. `ReviewService` adds it to the case.
- Python's replay turns every time into UTC, and refuses one that does not say how far it is from UTC. `time_zone` is used only for the hour of day.
- Asking twice about a doubted refusal adds the payment to a waiting review once, and gives the same answer while the same reviews wait. Once a person has answered them, the payment is held instead.
- A doubted refusal locks the waiting reviews of its two accounts until it is in them, so an answer cannot close one in between.
- A payment the model holds must also be saved as held, so the model decides before `FraudService` holds the payment.
- The chain length covers every kind of payment. `PASSED_TO` keeps its own rule: 80% or more of the money, within 3 hours.
- The chain limits are inclusive: exactly 72 hours, 50% and 105% all count.
- A model file names the facts it reads, so a model that reads fewer facts than Go makes still works.
- The facts command asks about unpaid payments too, because the engine can put their accounts on watch. It writes no facts for them.
- The order of the facts changes the trees, even with the same random start. The facts file lists them by name, in alphabetical order.
- Every login asks the graph to add its phone, because the engine keeps no list of the phones it added.
- The latest 50 payments go by the time of the payment, in and out together, and only transfers and cash withdrawals. The existing indexes give them in 0.2 ms for an account with 200,000 payments. Going by arrival took 73 ms on average, and 194 ms at worst.
- An account's reports count after an honest answer too. The watchlist counts as one more, except in `Findings.Reports`.
- The commands need a temporary PostgreSQL, so the linter rule that keeps `postgrestest` to tests changes to allow them.

## What goes away

| Removed | Because |
|---|---|
| `model.pkl` and reading pickles | C6. It is trained again as `model.json` |
| Working out facts in `train.py` | U1 |
| Closing a case without a name and reason | C10 |
| Counting a repeated payment or report twice | C2 |
| `PAID`, the graph connection for every payment | C17. Nothing reads it, and `payments` has the same facts |

## Security checks

| Check | Result |
|---|---|
| Least privilege | Read and add, plus seven named columns to update. No delete. A test proves it (M7) |
| Injection | Every value is a bound parameter. No statement is built from text at run time |
| Unsafe files | JSON instead of a pickle. The loader checks names, sizes, child order and that numbers are finite |
| Personal data | Account ids, birth dates, phone ids and staff names. The BVN is not in these tables. Logs show ids only |
| Connection | This step connects only to temporary databases on `127.0.0.1`. The service program must use `sslmode=verify-full` and take its address from an environment variable |
| Storage | Encryption of the disk belongs to the deployment |
| Keeping records | Nothing is deleted. A deletion period is decided with the service program |

## Reliability checks

| Check | Result |
|---|---|
| Target | 99% of decisions in under 100 ms, not counting the graph's part |
| Measured | On one Mac, over the 63,136 decisions of the largest recorded bank, one at a time. With the learned model of 70 facts: 99% within 17.5 ms, half within 6.2 ms, the longest 99 ms. Not counting the graph's part: 99% within 14.9 ms, half within 4.7 ms, the longest 91 ms. A login: 99% within 1.3 ms. The rest was measured on another bank, of 62,612 decisions. With a model of 67 facts: 99% within 19.4 ms, half within 7.2 ms, the longest 241 ms. Not counting the graph's part: 99% within 17.3 ms, half within 5.6 ms, the longest 216 ms. With the 70 facts, but without the learned model: 99% within 18.5 ms, half within 6.9 ms, the longest 137 ms. Not counting the graph's part: 99% within 16.7 ms, half within 5.4 ms. The rules alone: 99% within 7.8 ms, and 2.3 ms not counting the graph's part. |
| Size | About 440 bytes a payment with its indexes. One million a day is 160 GB a year |
| Busy accounts | At most 1,000 payments each way. The totals of an account with 200,000 payments took 23 ms at worst |
| Database down | `FraudService.Check` returns an error and the payment does not go |
| Repeats | Every call is safe to repeat |
| Two servers | Two locks and one waiting review for each account |
| Metrics | Decision time, database time, errors and model probability. The service program exports them; alarms belong to the infrastructure |
| Going back | Unset `FRAUD_MODEL_FILE` to use the rules alone |

## The code this touches

**Facts** (task 6): `history.py`, `trails.py`, `chains.py` and `learning.py` define them, and `logic/facts` repeats them. Go's `Access` evidence is Python's `phone`. "1 day" and "3 hours" in fact names come from Python's `short`, which is `short` in `logic/facts/names.go`. Python's `.days` rounds down, also for times before the start.

## Audit of this plan, 2026-12-23

**Code read twice.** The first pass was a full reading of `engine-go`, `fraudengine` and the migrations. The second was two agents that searched the Go and Python code on their own. They agreed on the state in memory. The second pass added the double counting on repeats, the calls that need an error, the test assumptions and the stale comments.

| Source | Result |
|---|---|
| The user's global rules | PASS. The user approved the six tables. No file passes 200 lines. No Docker. Git and pull request rules do not apply: the folder is not a repository |
| The user's standing answers | PASS. Least privilege, environment variables for addresses, metrics without alarms, log levels by who must act. Rules about tenders and web apps do not apply |
| Project rules (`architecture`, `.golangci.yml`, README) | PASS. The linter says which folder may use which, and which may start a temporary database |
| Memory | PASS. The graph service is left out of the plan |
| Diagnose before patching | PASS. The cause is state held in maps, and the plan removes it instead of saving copies of it |
| SQL and transactions | FIXED. Two locks replace one, because two payments by Ada at once could use old totals. One read used a subquery and is now one statement for each account in a batch |
| Security | PASS. See the table above |
| Reliability | PASS. The whole decision with the model is far under the target |
| Industry practice | PASS, with one departure explained |
| Dependency documents | PASS. Every row has a source or a test. The Nigerian Act was read only in summaries, and nothing in this step deletes a record |
| Reuse | PASS. Each table was compared with an existing one or a simpler option in `decisions.md` |
| Earlier conversations | FIXED. See below |
| Writing rules | PASS |

**Earlier conversations.** Four transcripts were read: `16092389`, `5b5d9d88`, `5066085c` and `03746296`, with about 150 messages from the user. The last two hold no design statements. These statements shaped the plan:

| What the user said | Where it is |
|---|---|
| Settings hidden in code must move out, with sensible defaults | C12 and C18: every new number is a setting |
| Group by entity, one subject in each file | Files in the task list |
| "both has to go together. dont provide option of no graph" | U5 |
| "migration should be a different process" | U3, and V5 and V6 |
| "it adds signal if there" (the watchlist) | A bank without a watchlist has no `WATCHLIST` rows, and the facts are 0 |
| "i dont see any human review in the machine learning" | D2, D3 and `Case.ToCheck` |
| "they can still send the money once they confirm", "it should trigger a 2fa process for warning" | Was missing. Now under "Outside this step" in `decisions.md` |
| "nothing reads the payments in graph ?", "test to see if it does", "Update the plan" | C17, C18 and the measurements in `dependencies.md` |
| "we need a way to feed this against the account no?" | Outside this step |
| "can it have side by side until catchup and then homogenize" | Outside this step |

The user approved the six tables and their rights on 2026-12-23 (U9).
