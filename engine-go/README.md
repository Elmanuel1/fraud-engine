# Fraud engine in Go

Every folder in `internal` has one role, and the name says which. A request goes down the list, and the answer comes back up.

| Folder | Role | May use |
|---|---|---|
| `controller` | Receives requests. Empty until the APIs are built | `service`, `model` |
| `service` | Runs the steps: read, work out, save | `repository`, `logic`, `model` |
| `repository` | All database code: SQL for PostgreSQL, Cypher for the graph | `model` |
| `logic` | Works things out from what it is given. Never reads or saves | `logic`, `model` |
| `model` | Only holds data, such as a payment or a decision | `model` |

The linter fails the build when a folder uses one it may not. `postgrestest` starts a database for the tests.

## The services

| Service | What it does | Start with |
|---|---|---|
| `FraudService` | Says whether a payment is safe, and holds it when a person must look | `service/fraud.go` |
| `PaymentService` | Records payments that went through, and fraud reports about them | `service/payments.go` |
| `CustomerService` | Records customers, their phones, and events such as a SIM swap | `service/customers.go` |
| `ReviewService` | Shows staff the accounts to check, and saves their answers | `service/reviews.go` |
| `HeldPaymentService` | Lets a person release or refuse a held payment | `service/held_payments.go` |
| `SettingsService` | Changes and approves the bank's settings | `service/settings.go` |

`service/connections.go` is a helper they share: it asks the graph who an account is connected to.

Each repository has the same name as what it saves: `CustomerRepository`, `PaymentRepository`, `ReviewRepository`,
`HeldPaymentRepository`, `SettingsRepository` and `GraphRepository`.

## The logic

| Folder in `logic` | Question it answers | Start with |
|---|---|---|
| `rules` | Is it suspicious? | `rulebook.go`, which lists every rule |
| `scoring` | What does the bank do with the payment, and what does the learned model change? | `judge.go`, `model.go` |
| `suspicion` | Which connected accounts are suspicious, and do they form a ring? | `accounts.go` |
| `passing` | Is this money passed on, and how long is the chain? | `passing.go` |
| `cases` | Which accounts are watched, and which does a person check? | `case.go` |
| `choices` | What did the bank choose? | `defaults.toml`, which explains every value |
| `facts` | Which numbers describe the payment to the learned model? | `facts.go` |
| `learned` | How likely is fraud, going by past fraud? | `probability.go` |
| `exact` | How do two amounts compare, however large they are? | `exact.go` |
| `wording` | How is an amount written? | `thousands.go` |

Training the learned model stays in Python, on [facts this engine writes](#train-the-learned-model).

## Follow one payment

Ada's SIM was swapped this morning. Now 200,000 naira leaves her account.

1. `FraudService.Check` in `service/fraud.go` gets the payment, a `Payment` from `model/payment.go`.
2. It reads what is known: Ada's history through `CustomerRepository`, warning signs through `ReviewRepository`, and
   connected accounts through `GraphRepository`. Her history holds a `SIMSwapped` event.
3. It asks the rules in `logic/rules/rulebook.go`. One is `simSwap`, in `customer.go`. It sees that the swap is recent,
   and answers with points and a reason. Both come from `[rules.sim_swap]` in `logic/choices/defaults.toml`, unless the
   bank changed them.
4. `logic/scoring` adds the points up, separately for a takeover, a mule and a scam. It takes the highest, and allows
   the payment, asks for proof, holds it or refuses it.
5. When the engine has a learned model, it can change that answer. See the next part.
6. If the money leaves, `PaymentService.Record` in `service/payments.go` saves it. Money passed on quickly also goes into
   the graph. The rules then look for warning signs on the account that received it.

## The learned model

`service.Open` is given a model, or none: then the rules decide alone. `learned.Load` reads the file. `logic/scoring/model.go`
says what the model may change. The percentages are in `[learned_model]`:

| The rules say | The model finds fraud | Then |
|---|---|---|
| Allow, or ask for proof | 55% likely or more | The payment is held |
| Hold | Less than 40% likely | The customer is asked for proof |
| Refuse | Less than 40% likely | The payment is held for a person. If a person must already look at one of the two accounts, the customer is asked for proof, and that person sees the payment in `Case.ToCheck` |

A payment that still goes ahead, with or without proof, carries a warning (`Decision.Warn`) from 15% up. The model's
percentage is in the reasons whenever it changed the action.

- The engine does not open with a broken model file, or with a model that needs a fact it cannot make.
- Approved settings that take away a fact the model reads are not used. The engine goes on with the earlier ones and logs
  one `ERROR`.
- Settings that differ from those the model learned with are used, and a `WARN` names them. Train the model again.

## The facts the model reads

`FraudService.CheckWithFacts` decides as `Check` does, and also gives 70 numbers about the payment. `Check` makes them
only when there is a model. `service/facts.go`
reads what they need after the rules have answered, and before the payment is saved. `logic/facts` works them out:

| File | Which facts |
|---|---|
| `recent.go` | The amount, and the counts and sums of recent payments |
| `trail.go` | How much money went to flagged accounts or came from them, up to three steps away |
| `pattern.go` | How money came in and left over three days |
| `chain.go` | How many times the money has moved on |
| `facts.go` | Points of the rules, days since events, account ages and the watchlist |

A fact has the same name and the same 32-bit number in Python. At most the latest 1,000 payments in each direction of an
account are read, and 25 for each further account on the trail.

## Change a setting

1. `SettingsService` in `service/settings.go` writes a draft: a change, a reset to our defaults, or one setting from an earlier version.
2. In `service/approvals.go`, somebody else approves or rejects it. A draft based on settings that are no longer in use is refused.
3. `Rollback` puts an earlier version back in use at once, because it was approved before.
4. `service/settings_in_use.go` uses the approved settings from the next payment on, without a restart. If they cannot
   be read, payments go on with the earlier ones.

Every version is kept. When none is live, our defaults are in use.

## A held payment

1. `FraudService` holds a payment when the decision says so, and `HeldPaymentService` makes it wait. The person sees the
   one with the least time left first. The table is called `paused_payments`.
2. `Release` lets it go and `Refuse` stops it. Every decision needs a name and a reason.
3. What nobody decided on within `hold_hours`, 24 unless the bank changed it, is cancelled. The money stays with the
   customer. `ExpireEvery` in `service/expire.go` asks for that, as often as the program tells it to.

## A review

1. `FraudService`, `PaymentService` and `CustomerService` find warning signs, and `service/warning_signs.go` saves them.
   With enough different kinds, the account waits for a person.
2. `ReviewService` has what the bank's staff use: the accounts to review, one account, and the answer.
3. An answer is `Mule` or `Honest`, with a name, a time and a reason. After `Honest`, only new signs count.

## The database

`make migrate` runs Flyway. It is its own step with its own database user. Give it `FLYWAY_URL`, `FLYWAY_USER`,
`FLYWAY_PASSWORD` and `FLYWAY_PLACEHOLDERS_ENGINE_ROLE`, the user the engine connects as. That user must exist already.

The engine's user can read every table, add rows, record decisions, and correct a customer's type and birth date. It
cannot delete a row, edit anything else or change a table. The tests connect as that user. `internal/postgrestest`
starts their database.

Customers, events and payments are in PostgreSQL, so they survive a restart and every server sees the same. Without the
database there is no decision, only an error. The bank can send a customer, an event or a payment again after an error:
it counts once. Each payment is saved with three facts worked out at that moment: how long the chain of passed-on money
is, whether the receiver is new to the sender, and how many times the usual amount it is.

The graph has only what ties accounts together: shared phones, shared owners and money passed on quickly. Whether an
account was reported, and its latest payments, come from PostgreSQL. The engine remembers only its settings, so it can
restart, or run on several servers, at any moment.

Warning signs and reviews are in PostgreSQL too. A payment is saved together with the signs it gives, or not at all. A
case is not saved: `logic/cases/case.go` works it out from the rows, in the order they came.

## Words

- **Node**: an account, a phone or an owner.
- **Edge**: a line between two nodes, such as an account that used a phone.
- **Connection**: how two accounts are tied together, over one edge or two. Two accounts on one phone are two edges apart.
- **Hit**: a rule's answer that adds points to a payment.
- **Sign**: a rule's answer that puts an account on watch and adds no points.

## Add something

- **A rule**: a type in the `logic/rules` file for what it looks at (`account.go`, `customer.go`, `payment.go` or
  `phone.go`), a line in `rulebook.go`, its settings in `model/settings/rules.go` and `logic/choices/defaults.toml`. A test fails if the rulebook line is missing.
- **A change to the database**: a new file in `flyway`. Never edit one that has run.
- **An event**: a type in `model/history.go`, and how it is saved in `repository/events.go`.
- **A node that accounts can share**: copy what phones do in `repository/graph_nodes.go` and `graph.go`, then add it to
  `model/connections.go` and `repository/ladybug/schema.go`.
- **Another graph database**: a type with the two functions of `GraphDatabase` in `repository/graph.go`.

## What fails the build

`make build` runs the linter and the tests, then compiles. It needs `golangci-lint`, `flyway` and PostgreSQL 17,
which the tests start for themselves and remove afterwards. The graph library in `lib` is for macOS.

| What | Where the rule is |
|---|---|
| An ignored error, dead code, an `if` inside an `if`, a function that is too complex, unformatted code | `.golangci.yml` |
| A deprecated function, or an older way of writing what Go now does better | `.golangci.yml` |
| A folder that uses one it may not, such as `logic` using the database | `.golangci.yml` |
| A file over 200 lines, an `else`, a silenced finding, a rule outside the four rule files or the rulebook | `architecture/rules_test.go` |
| Less than 80% of the code tested | `Makefile` |

## Train the learned model

`cmd/trainingfacts` plays a bank's files through the services, in the order things happened, and writes `facts.jsonl` into
the bank's folder. Each payment is decided first and recorded afterwards, so its facts never use anything that happened
later. Run it from `engine-go`, once per bank, with `POSTGRES_BIN` set. It starts a PostgreSQL of its own.

```bash
build/trainingfacts ../data
```

The first line holds the settings the model reads, a fingerprint of each file it read, and the names of the 70 facts. Then comes one line for each outgoing
payment that went through, here with its first three facts:

```json
{"payment":"TXN00000004","facts":[0,1,9.680407]}
```

`FRAUD_SETTINGS_FILE` names the bank's settings file. Give `fraudengine.train` the same file with `--settings`: it stops
when the settings or the bank's files differ. A run that fails leaves an earlier `facts.jsonl` as it was.
`internal/bankfiles` reads the bank's files.

## Check it against Python

`cmd/decisioncheck`, `cmd/rulecheck` and `cmd/graphcheck` replay recorded Python answers and count the differences.
`decisioncheck` replays a whole bank from start to finish, and compares every decision, case and fact. With `FRAUD_MODEL_FILE`, it also compares the probability,
the warnings and the payments to check. There must be none. It sends every
customer, event and payment twice, starts a new engine for each step so that nothing can depend on memory, works out
again what was saved with each payment, and shows how long decisions, with their facts, and logins took, also not counting the graph's part. It
and `graphcheck` start a PostgreSQL of their own. Run them from `engine-go`,
with `POSTGRES_BIN` set. `tests/record_bank.py` in the main folder records a bank for it.
