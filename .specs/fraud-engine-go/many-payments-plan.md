# Plan: many payments at once

What to build for task 9 of [services.md](services.md#tasks). Requirements are in [requirements.md](requirements.md#many-payments-at-once), the reasons in [decisions.md](decisions.md#decided-by-claude-open-to-veto) (C20 to C25), and the facts behind them in [dependencies.md](dependencies.md). Nothing is built before the user agrees.

## In short

Ada and Bola pay at the same moment. Today one engine must finish Ada's payment before it starts Bola's. After task 9 it works on both at once, and each gets the answer it would have got alone.

Most of the engine is ready: what it remembers is in PostgreSQL, which already keeps several servers apart. Three things are not:

1. **The settings in use.** All payments share one copy that can change in the middle. Ada's payment could be scored with the old settings and held with the new ones.
2. **The graph used by tests and replays.** Two questions at once can mix up their accounts, or stop the program.
3. **Saving payments.** A company that pays 3,000 salaries can use up every database connection, and then Ada's check waits.

No new table, column, right or setting is needed.

**What is in memory.** Only the settings and the model (M1), as a copy. The settings themselves are in the database. Each payment reads the id of the live settings there, and the engine loads them again only when the id is new. A restart loses nothing. Which settings may go live, and after which test, is decided before that, in [services.md](services.md#the-trial-on-past-payments).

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

Files: `internal/service/{settings_in_use,services,fraud,facts,payments,reports,customers,connections,warning_signs,reviews}.go`, `go.mod`. Tests: `internal/service/{settings_in_use,cases,database}_test.go`, new `internal/service/parallel_test.go`.

A version never changes after it is made. It holds the settings, everything worked out from them, the model, and the helpers that read them:

```go
type version struct {
	liveID  int64
	learned *model.Forest // nil when the rules decide alone
	choice
	signs       *warningSigns
	connections *Connections
	finder      *factFinder
}

type inUse struct {
	live    LiveSettings
	known   repository.Repositories
	loading singleflight.Group // one load for each id
	storing sync.Mutex         // held while a new version is made from the current one
	current atomic.Pointer[version]
}
```

- `follow(ctx)` returns the version for this payment. `Check`, `CheckWithFacts` and `Record` call it once, before anything else is read, and use nothing else until they end. The other calls take `current`, without a read, as today.
- `warningSigns`, `Connections` and `factFinder` are made with their version, and their field `now` becomes a `*version`. Their code stays as it is. `NewConnections` makes a version without a model, for a replay that asks only the graph.
- The private steps of `FraudService` and `PaymentService` move to a small type for one payment, whose `now` is also a `*version`. The services themselves keep the `*inUse`.
- When the id of the live settings has changed, the first payment that sees the new id loads the settings and stores the new version. Others that see the same id wait for that one load and take its result, so approved settings count from the next payment. `singleflight` of Go's own `x/sync` does this. The engine already has the module, through pgx. The load first looks at `current` again. When another load has just stored this id, it returns that version and reads nothing.
- **An older load never replaces a newer version.** Loads of two ids can overlap. So a new version is stored in one step, under the lock `storing`: look at `current`, stop if its id is the same or higher, make the version and store it. Nothing is read from the database under this lock. A payment that has read a lower id than the one of `current` takes `current`. The id of the live settings only rises: a draft can be approved only while the settings it was based on are live, and going back writes a new row.
- A payment waits two seconds at most for reading the id and for the load together. Then it goes on with the current version. The load itself goes on for the others, also when a payment is cancelled, for two seconds at most. After that it counts as failed. The limit is fixed in the code. The later reads of the payment have no limit of their own until task 11.
- Settings that do not fit the model are refused as today (L6). The stored version then has the new id and the earlier settings, so the `ERROR` is logged once.
- When the settings cannot be read, or not in time, the payments that waited for that load all go on with the current version, with one `WARN` for the load. A payment that cannot read the id writes its own, as today. The next payment tries again. So settings that nobody can read never make payments queue one behind the other.
- Task 23 changes the model in the same way and under the same lock. A change of settings and a change of model at the same moment do not undo each other, as [its plan](training-plan.md#pull-request-23-change-models-while-running) says.

| Statement | Change |
|---|---|
| The id of the live settings | None. Each payment reads it once, as today |
| The live settings | Read once for each new id by each engine. After a failed load, again by the next payment |

Tests, with the race detector on:

- While payments are checked in parallel, the settings go back and forth between two versions. Every decision has the action that belongs to the settings it names (M13).
- A payment that must wait for a person is saved with the same settings version as its decision (M13).
- A payment that starts after an approval uses the new settings, also when 20 start together. The settings are read once.
- 20 payments start together while the settings cannot be read. All end with the earlier settings, after one attempt. A cancelled one stops waiting at once. The same holds for a load that never answers: all go on after its time limit.
- The load of an older id is held up until a newer version is stored. The newer one stays, and a payment that read the older id uses it too.
- Reading the id never answers, as when no connection is free. The payment goes on with the current settings after the limit.
- Settings that take away a fact the model reads are refused once, with one `ERROR`, by 20 payments together (L6).

## Pull request 9c: saving payments at once

Files: `internal/repository/payments.go`, `internal/service/{payments,reports,services}.go`, new `internal/service/turns.go`, `internal/postgrestest/postgrestest.go`. Tests: `internal/service/payments_test.go`, new `internal/service/turns_test.go`.

**A turn for each payer.** `Record` saves one payment at a time for each payer. Its order is: wait for the turn, take the version of the settings, and then do what it does today, with the turn kept to the end. So a waiting payment holds no connection, and it uses the settings of the moment it starts. While the graph is slow, a payer waits for its own payments only. A payer that saves 3,000 salaries then holds one connection of each engine, not all of them. `turns` is a fixed list of 256 places, chosen by a hash of the payer. Two payers with the same place wait for each other, which costs time and changes nothing else. A call that is cancelled stops waiting. The lock in PostgreSQL stays, because it is what keeps two engines apart.

**The same payment twice at once.** The bank sends TXN7 to one engine, and again to another before the first call has ended. Both find it unsaved. The second one saves nothing, and then reads what was saved instead of going by its own answer. On one engine, the turn already prevents this.

**A report while the payment is being connected.** The engine has read that TXN7 is not reported, and is about to connect Ada to Bola in the graph. Now Ada reports TXN7, and the report cuts her loose. Then the connection is written, and ties her to Bola again. So after each write to the graph, `Record` asks whether TXN7 itself was reported. If it was, it does what the report does: it cuts Ada loose, unless she is a suspect herself. When that fails, the call gives an error, and the bank repeats it. A repeat that finds its own payment reported cuts her loose too.

Only a report of the same payment counts here. Ada may have reported an earlier payment to Bola, and later pass money on to Bola with TXN9. TXN9 connects them, as today, and no decision changes.

**Cutting never removes a newer connection.** The graph has one connection for two accounts, whichever payment made it. So a repeat of TXN7, or of its report, would also cut what TXN9 connected. That is why the step that cuts, `clearVictim`, ends with one question to the database: did Ada pass money on to Bola after the newest report of any payment from her to him?

- No: they stay apart.
- Yes: `clearVictim` connects them again, and then asks once more. If a new report has come in between, the answer is now no, and it cuts again. So it ends as soon as no new report comes in.

`Record` and `Reported` share this step. No lock is needed, because every payment and every report is saved before the graph is changed. Either the question finds TXN9, or TXN9 is connected after the cut. When a step fails, the call gives an error, and a repeat does it all again. A report that is sent again keeps the time of the first one, so the connection between the accounts stays as it was.

The graph can also fail while it connects TXN9. The bank then sends TXN9 again, and `Connects` must say yes, although TXN7 was reported. So `Connects` goes by the same rule: a payment belongs in the graph when it passed money on and was made after the newest report between the two accounts. Today any report between them makes it say no.

| Statement | Change |
|---|---|
| `Connects`, whether a saved payment belongs in the graph | Compares the time of the payment with the newest report between the two accounts. Also says whether this payment itself was reported. Both come from the rows it reads already. Read once more when a second call lost to the first, and once more after each write to the graph. About 1 payment in 100 writes to it (C17) |
| The reads of `Connections.Suspicious` and `Sender`, then `ForgetPass` and `ForgetPhone` in the graph | Also by a call that finds its own payment reported, after its write or at the start of a repeat. They are the steps of `clearVictim`, as the report runs them |
| New: whether a payment between the two accounts passed money on, with a `paid_at` after the latest `seen_at` of the reports of all payments between them | One `SELECT` on `payments` and `warning_signs`, after each cut in `clearVictim` and after each connection it makes. When the answer is yes, `AddPass` in the graph |

Tests:

- With two connections, and Ada's payments held up by another server, five payments by Ada wait and Chidi's check still ends (M15).
- A cancelled payment leaves the queue, and the next one goes on (M15).
- Two engines get the same payment, and both find it unsaved before either saves. It is saved once. The engine that lost had worked out another answer, and goes by the saved one (M16).
- A graph made for the test lets a report through just before a connection is written, for a first call and for a repeat. No connection is left (M17). A suspect stays connected.
- Ada reports TXN7, and later passes money on to Bola with TXN9. TXN9 connects them. All 14 recorded banks give the same decisions.
- TXN7 is then sent again, and in another test its report. Ada and Bola are still connected at the end, also when a second engine saves TXN9 between the cut and the question (M3).
- TXN10, also from Ada to Bola, comes after TXN9 and is reported. Then TXN7 is sent again. No connection is left, also when the report of TXN10 arrives just before `clearVictim` connects them again (M17).
- TXN7 is reported. TXN9 is saved, and the graph fails. TXN9 is sent again, and connects them (M5).
- Cutting Ada loose fails at the graph. The call gives an error, and the repeat cuts her loose (M17).

## Pull request 9d: the proof and the speed

Files: `cmd/decisioncheck/{main,comparison,saved,speed,step}.go`, new `cmd/decisioncheck/copies.go`, `cmd/decisioncheck/main_test.go`, new `cmd/decisioncheck/copies_test.go`. `README.md`, and "Measured" in [plan.md](plan.md#reliability-checks).

**The proof.** `decisioncheck` gets a second argument, the number of copies. With 8, it plays eight copies of the recorded bank through one engine at the same time. Each copy has a goroutine and names of its own, so Ada becomes `1-Ada` to `8-Ada`, and so do phones, owners and payment ids. Each copy plays its payments in order. Every decision, fact, probability and case must equal the recording, as it does for one copy today.

- An empty name stays empty, because no phone means no phone. Otherwise all payments without one would share a phone. The step with the names of the facts stays as it is.
- One engine serves all copies. With one copy, the command starts a new engine for every step, as today.
- Cash is one place in the graph and has a special name there. The command's graph wrapper turns `1-CASH` back into `CASH`.
- The time spent in the graph is counted for each call on its own, in its context, because calls overlap.
- The first payment ever is read across the whole database. The copies start at the same recorded time, so it is the same.

**The speed.** The command prints the decisions a second and the time within which 99% end, with 1, 4, 8 and 16 copies of the largest recorded bank. The target is S3: with 8 at once, 99% within 100 ms, not counting the graph's part. If it is missed, the pull request says so and the user decides what to do.

Tests: the recorded bank in `testdata` plays with four copies in `make test` (M14). Renaming a step changes every name of an account, phone, owner and payment in it, and no number, empty name or name of a fact.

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
| Ada paid with a new phone and reported the payment, which cuts the phone from her account. She uses it again, and it is connected again. Then the bank repeats the payment or the report, and the phone is cut once more | A repeated report does this today. The next use of the phone connects it again |
| Two reports by Ada and Bola about each other cut neither loose | It is the careful side |
| Two "this account was quiet for long" signs instead of one | One kind counts once |
| The staff's list can show a review that was answered a moment ago | It is right after the next refresh |
| A report or watchlist entry uses the settings of the engine's latest payment | As today. An engine in use sees a payment every few milliseconds |
| All loans have the same payer, so they are saved one after another | About 40 a second once the bank has paid 200,000 loans, because the totals of such a payer take up to 22.8 ms ([measured](dependencies.md)). It gets slower as loans are added. A loan is saved after the money moved, so no customer waits |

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

**Code read twice.** The first pass was a full reading of `internal/service`, `internal/repository` and the commands. The second was two agents that did not know its result: one searched for shared memory, the other for calls that disturb each other. All three found the same two shared parts in the engine, `inUse` and `ladybug.Database`, and one in a command, `timedGraph`. The second pass added the pairs of calls in "Known and left as it is", the two repairs in 9c and the busy payer.

| Source | Result |
|---|---|
| The user's global rules | PASS. No new table, column, right or setting. No file passes 200 lines. No Docker |
| The user's standing answers | PASS. The number of connections comes from the environment, metrics without alarms, log levels by who must act |
| Project rules (`architecture`, `.golangci.yml`, README) | PASS. `service` uses only `logic`, `repository` and `model`. The proof is in a command, where time may be read |
| Memory | PASS. The store is empty |
| Diagnose before patching | FIXED. The first idea was a lock around the shared settings. The cause is that a payment has no version of its own, so it gets one |
| SQL and transactions | PASS. One new `SELECT`, in 9c, outside a transaction. The order of locks stays: the turn in memory, then the payer, then the account |
| Security | PASS. No new connection, input or credential |
| Reliability | FIXED. The busy payer was not in the task and is now 9c |
| Reuse | PASS. `Connects` and `ForgetPass` exist. The proof extends `decisioncheck` |
| Dependency documents | PASS. Every row has a page or a test |
| Earlier conversations | PASS. The transcript of the session that made the training plan and this one, `c0d10cbc`, was read for the user's statements. "Make sure that each part is extensible and deployable, scalable" (U32) and "hold only settings and the model in memory" (U33) are the ones about this task: more engines can be started, and nothing in memory is shared. The four read for [plan.md](plan.md#audit-of-this-plan) hold none that is missing here |
| Writing rules | PASS |

Not run: no Go test, race detector or speed measurement of the engine. The graph library was tried in a small program of its own.
