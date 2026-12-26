# Plan: many payments at once

What to build for task 9 of [services.md](services.md#tasks). Requirements are in [requirements.md](requirements.md#many-payments-at-once), the reasons in [decisions.md](decisions.md#decided-by-claude-open-to-veto) (C20 to C25), and the facts behind them in [dependencies.md](dependencies.md). Nothing is built before the user agrees.

## In short

Ada and Bola pay at the same moment. Today one engine must finish Ada's payment before it starts Bola's. After task 9 it works on both at once, and each gets the answer it would have got alone.

Most of the engine is ready: what it remembers is in PostgreSQL, which already keeps several servers apart. Three things are not:

1. **The settings in use.** All payments share one copy that can change in the middle. Ada's payment could be scored with the old settings and held with the new ones.
2. **The graph used by tests and replays.** Two questions at once can mix up their accounts, or stop the program.
3. **Saving payments.** A company that pays 3,000 salaries can use up every database connection, and then Ada's check waits.

No new table, column, right or setting is needed.

## Order

| Pull request | What changes for the bank when it is live | Size, in points | Needs |
|---|---|---|---|
| 9a The test graph and the race detector | Nothing | 1 | None |
| 9b One version of the settings for a whole payment | Nothing visible | 4 | 9a |
| 9c Saving payments at once | A busy payer no longer slows other customers | 3 | 9b |
| 9d The proof and the speed | Nothing | 3 | 9c |

The size compares the pull requests with each other, and 4 is the most one may have. Each can be live on its own. No file passes 200 lines. Paths are inside `engine-go/`.

## Pull request 9a: the test graph and the race detector

Files: `internal/repository/ladybug/database.go`, `internal/repository/graph.go`, `Makefile`, `README.md`, new `internal/repository/ladybug/database_test.go`.

- `ladybug.Database` gets a `sync.Mutex`. `Run` and `IDs` hold it from preparing the query until the last row is read.
- The comment on `GraphDatabase` says that its methods must be safe to call at the same time. The bank's own graph service has to meet this too.
- `make test` runs with `-race`. Go's race detector fails a test when two goroutines use the same memory without protection. The pull request says how long `make build` takes before and after.

Tests: eight goroutines each ask for their own account's phone while a ninth adds phones. Each gets its own answer (M14). Without the lock, the test fails.

## Pull request 9b: one version of the settings for a whole payment

Files: `internal/service/{settings_in_use,services,fraud,facts,payments,reports,customers,connections,warning_signs,reviews}.go`. Tests: `internal/service/{settings_in_use,cases,database}_test.go`, new `internal/service/parallel_test.go`.

A version never changes after it is made. It holds the settings, everything worked out from them, the model, and the helpers that read them:

```go
type version struct {
	liveID  int64
	learned *model.Forest // nil when the rules decide alone
	choice
	signs       *warningSigns
	connections *Connections
	facts       *factFinder
}

type inUse struct {
	live    LiveSettings
	known   repository.Repositories
	loading sync.Mutex // one goroutine at a time makes a new version
	current atomic.Pointer[version]
}
```

- `follow(ctx)` returns the version for this payment. `Check`, `CheckWithFacts` and `Record` call it once, at the beginning, and use nothing else until they end. The other calls take `current`, without a read, as today.
- The private steps of `FraudService` and `PaymentService` move to a small type that holds the version of one payment. Their code keeps reading `now`, which can no longer change under them.
- When the id of the live settings has changed, one goroutine takes `loading`, reads the id again, reads the settings, and stores the new version. The others that saw the change wait for it, so approved settings still count from the next payment.
- Settings that do not fit the model are refused as today (L6). The stored version then has the new id and the earlier settings, so the `ERROR` is logged once.
- When the settings cannot be read, the payment goes on with the current version and logs a `WARN`, as today.
- Task 23 changes the model in the same way: a new version, stored in one step.

| Statement | Change |
|---|---|
| The id of the live settings | Read once more, only by a payment that saw it change |
| The live settings | Read once for each change by each engine |

Tests, with the race detector on:

- While payments are checked in parallel, the settings go back and forth between two versions. Every decision has the action that belongs to the settings it names (M13).
- A payment that must wait for a person is saved with the same settings version as its decision (M13).
- A payment that starts after an approval uses the new settings, also when 20 start together. The settings are read once.
- Settings that take away a fact the model reads are refused once, with one `ERROR`, by 20 payments together (L6).

## Pull request 9c: saving payments at once

Files: `internal/service/{payments,services}.go`, new `internal/service/turns.go`, `internal/postgrestest/postgrestest.go`. Tests: `internal/service/payments_test.go`, new `internal/service/turns_test.go`.

**A turn for each payer.** `Record` saves one payment at a time for each payer, and waits for its turn before it takes a database connection. A payer that saves 3,000 salaries then holds one connection of each engine, not all of them. `turns` is a fixed list of 256 places, chosen by a hash of the payer. Two payers with the same place wait for each other, which costs time and changes nothing else. A call that is cancelled stops waiting. The lock in PostgreSQL stays, because it is what keeps two engines apart.

**The same payment twice at once.** The bank sends TXN7 again before the first call has ended. Both calls find it unsaved. The second one saves nothing, and then reads what was saved instead of going by its own answer.

**A late repeat next to a report.** `Record(TXN7)` failed at the graph, and the bank repeats it while Ada reports TXN7. The repeat reads "not reported", the report cuts Ada loose, and the repeat ties her to Bola again. So a repeat asks once more after it wrote to the graph. If a report came in between, it removes the connection, unless the payer is a suspect: a suspect stays connected, as today.

| Statement | Change |
|---|---|
| `Connects`, whether a saved payment belongs in the graph | Once more when a second call lost to the first. Once more after a repeat wrote to the graph |
| `ForgetPass` in the graph | Also by a repeat that finds a report |

Tests:

- With two connections, and Ada's payments held up by another server, five payments by Ada wait and Chidi's check still ends (M15).
- A cancelled payment leaves the queue, and the next one goes on (M15).
- 20 calls with the same payment save it once and write one connection. A call that worked out another answer goes by the saved one (M16).
- A report that comes between a repeat's first read and its write to the graph leaves no connection (M17). A suspect stays connected.

## Pull request 9d: the proof and the speed

Files: `cmd/decisioncheck/{main,comparison,saved,speed,step}.go`, new `cmd/decisioncheck/copies.go`. `README.md`, and "Measured" in [plan.md](plan.md#reliability-checks).

**The proof.** `decisioncheck` gets a second argument, the number of copies. With 8, it plays eight copies of the recorded bank through one engine at the same time. Each copy has a goroutine and names of its own, so Ada becomes `1-Ada` to `8-Ada`, and so do phones, owners and payment ids. Each copy plays its payments in order. Every decision, fact, probability and case must equal the recording, as it does for one copy today.

- One engine serves all copies. With one copy, the command starts a new engine for every step, as today.
- Cash is one place in the graph and has a special name there. The command's graph wrapper turns `1-CASH` back into `CASH`.
- The time spent in the graph is counted for each call on its own, in its context, because calls overlap.
- The first payment ever is read across the whole database. The copies start at the same recorded time, so it is the same.

**The speed.** The command prints the decisions a second and the time within which 99% end, with 1, 4, 8 and 16 copies of the largest recorded bank. The target is S3: with 8 at once, 99% within 100 ms, not counting the graph's part. If it is missed, the pull request says so and the user decides what to do.

Tests: the recorded bank in `testdata` plays with four copies in `make test` (M14). Renaming a step changes every name in it and no number.

## How much is enough

| Question | Answer |
|---|---|
| Payments a second at a bank with one million a day | 12 on average. About 120 in the busiest minutes, taken as ten times the average |
| Payments an engine works on at the same time, at 120 a second | About 1 at 6.2 ms, half of all decisions, and about 2 if all took 17.5 ms |
| What is tested | 8 at once, four times the busiest case |
| Connections a call holds | One at a time, and none while it waits for its turn or asks the graph |
| Connections of an engine | pgx's own setting in the database address, `pool_max_conns`. Without it, the larger of 4 and the number of processors |
| When it is not enough | Start another engine. Nothing in memory is shared between them |

## Known and left as it is

Each of these can already happen with two servers. None lets a payment go unchecked.

| What can happen | Why it stays |
|---|---|
| Two checks at once do not see each other's payment | Decided in [plan.md](plan.md#what-each-call-reads-and-writes). A check takes no lock |
| A check reads the database 10 to 25 times. A payment or report saved in between is seen by some reads and not by others | One view for all reads would hold a connection during the graph's part, and the graph would still have its own view |
| Chidi pays Ada, and Ada passes it on within the same milliseconds. Ada's payment can be saved as "did not pass money on" with chain length 2 | The bank must send an account's payments in order. Out of order, the answer is also wrong when they come one after another. Task 11 says so in the API |
| Ada reports Bola, and pays somebody else before the report has cut her loose. She can get a sign for standing close to suspects | The report saves Bola's sign first, because warning others matters more. With our starting settings this sign adds no points to a payment, and staff can answer "honest" |
| Ada reports TXN7 in the milliseconds between saving it and connecting it in the graph | Nobody reports a payment that fast. Sending the report again repairs it |
| Two reports by Ada and Bola about each other cut neither loose | It is the careful side |
| Two "this account was quiet for long" signs instead of one | One kind counts once |
| The staff's list can show a review that was answered a moment ago | It is right after the next refresh |
| A report or watchlist entry uses the settings of the engine's latest payment | As today. An engine in use sees a payment every few milliseconds |
| All loans have the same payer, so they are saved one after another | About 40 a second at 200,000 loans. A loan is saved after the money moved, so no customer waits |

Passed on to later tasks:

- Task 10: how many calls an engine accepts, its number of connections, and metrics for connections in use and for the time spent waiting for one.
- Task 11: a time limit on every call. Without one, a call waits for a connection for as long as it takes. When the time is up, the call returns an error and the payment does not go (C9).
- The bank's graph service: two writes that add the same account at the same moment must not make it twice. This belongs in the check of that service when it is chosen (U4).

## Industry practice

| Problem | What others do | Here |
|---|---|---|
| Settings that change while requests run | Go's documentation shows this case: a stored configuration that is replaced as a whole, and each request loads it once ([sync/atomic, "Config"](https://pkg.go.dev/sync/atomic#example-Value-Config)). Writers take a lock, readers do not ([same page, "ReadMostly"](https://pkg.go.dev/sync/atomic#example-Value-ReadMostly)). [Envoy](https://www.envoyproxy.io/docs/envoy/latest/intro/life_of_a_request) picks the route at the start of a request and keeps it | Same |
| One caller uses everything up | Separate limits, so that one part fails alone: the [Bulkhead pattern](https://learn.microsoft.com/en-us/azure/architecture/patterns/bulkhead) | Same, for each payer |
| Finding shared memory | [Go's race detector](https://go.dev/doc/articles/race_detector) in the tests | Same |
| Proving that parallel gives the same answers | No common recipe was found. Ours compares with recorded answers | Our own |

Simpler and larger options that were compared:

| Option | Why not |
|---|---|
| One engine for each request | Reads the settings and rebuilds the rules for every payment, and does not protect the graph or the connections |
| A lock around the settings during a whole payment | A new version would wait for all payments, and new payments would wait behind it |
| A pool of graph connections | The same speed as one, measured with the settings in use. The bank's graph is another service |
| Two sets of database connections, for checks and for saving | A busy payer would still stop everybody else's saving, and there would be two numbers to choose |
| Making the reads of one check run in parallel | Not needed for the target. It would use more connections for each payment |

## Audit of this plan, 2026-12-25

**Code read twice.** The first pass was a full reading of `internal/service`, `internal/repository` and the commands. The second was two agents that did not know its result: one searched for shared memory, the other for calls that disturb each other. All found the same two shared parts in the engine, `inUse` and `ladybug.Database`, and one in a command, `timedGraph`. The second pass added the pairs of calls in "Known and left as it is", the two repairs in 9c and the busy payer.

| Source | Result |
|---|---|
| The user's global rules | PASS. No new table, column, right or setting. No file passes 200 lines. No Docker |
| The user's standing answers | PASS. The number of connections comes from the environment, metrics without alarms, log levels by who must act |
| Project rules (`architecture`, `.golangci.yml`, README) | PASS. `service` uses only `logic`, `repository` and `model`. The proof is in a command, where time may be read |
| Memory | PASS. The store is empty |
| Diagnose before patching | FIXED. The first idea was a lock around the shared settings. The cause is that a payment has no version of its own, so it gets one |
| SQL and transactions | PASS. No new statement. The order of locks stays: the turn in memory, then the payer, then the account |
| Security | PASS. No new connection, input or credential |
| Reliability | FIXED. The busy payer was not in the task and is now 9c |
| Reuse | PASS. `Connects` and `ForgetPass` exist. The proof extends `decisioncheck` |
| Dependency documents | PASS. Every row has a page or a test |
| Earlier conversations | PASS. "A payment takes the model and the settings together at its beginning" is in [training-plan.md](training-plan.md), and "each part is scalable" is U32 |
| Writing rules | PASS |

Not run: no Go test, race detector or speed measurement of the engine. The graph library was tried in a small program of its own.
