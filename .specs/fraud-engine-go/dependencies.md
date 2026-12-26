# Dependencies: facts the design relies on

Status: ✅ VERIFIED (published document or our own test). Everything was read or measured on 2026-12-23. "Probe" means a test we ran; timings are from one Mac with one connection.

## PostgreSQL 17

| # | Topic | Behaviour | Evidence | Status |
|---|---|---|---|---|
| P1 | Retries | `ON CONFLICT DO NOTHING RETURNING` returns no row for a second insert of the same key. A repeated call can tell it was already done. | Probe as the `engine` user, which has only read and add. [INSERT](https://www.postgresql.org/docs/17/sql-insert.html) | ✅ |
| P2 | Edge case | Unique constraints treat empty values as different unless they say `NULLS NOT DISTINCT`. | [Constraints](https://www.postgresql.org/docs/17/ddl-constraints.html): "can be changed by adding the clause NULLS NOT DISTINCT". Probe | ✅ |
| P3 | Failure mode | `SELECT ... FOR UPDATE` needs the update right, so it fails on add-only tables. | [SELECT](https://www.postgresql.org/docs/17/sql-select.html): "requires UPDATE privilege as well (for at least one column of each table so selected)". Probe: permission denied | ✅ |
| P4 | Concurrency | `pg_advisory_xact_lock(kind, key)` needs no table right. A second holder of the same pair waits; another kind does not. | [Explicit locking](https://www.postgresql.org/docs/17/explicit-locking.html): "automatically released at the end of the transaction". Probe: the second waited until the first ended, the other kind did not | ✅ |
| P5 | Rights | With the grants in `plan.md`, the `engine` user cannot delete, truncate, drop, create a table, or update any other column. | Probe of all six tables | ✅ |
| P6 | Speed | With `ORDER BY` and `LIMIT` on an index, "the first n rows can be retrieved directly, without scanning the remainder at all". | [Indexes and ORDER BY](https://www.postgresql.org/docs/17/indexes-ordering.html) | ✅ |
| P7 | Limit | Reading from the index alone depends on the visibility map, which vacuum updates. | [Index-only scans](https://www.postgresql.org/docs/17/indexes-index-only-scans.html): "If it's not set, the heap entry must be visited". Leave autovacuum on | ✅ |
| P8 | Restart | A transaction reported as committed is kept under synchronous commit, the default. | [Asynchronous commit](https://www.postgresql.org/docs/17/wal-async-commit.html) | ✅ |
| P9 | Concurrency | A second update of one row waits for the first, then applies "to the updated version of the row". | [Transaction isolation](https://www.postgresql.org/docs/17/transaction-iso.html) | ✅ |
| P10 | Edge case | `timestamptz` is stored in UTC with a resolution of 1 microsecond. The time zone is not kept, so the hour of day needs the `time_zone` setting. | [Date and time types](https://www.postgresql.org/docs/17/datatype-datetime.html) | ✅ |
| P11 | Scale | Deleting old rows later is cheaper by dropping a partition, "far faster than a bulk operation". Nothing is deleted in this step. | [Partitioning](https://www.postgresql.org/docs/17/ddl-partitioning.html) | ✅ |

### Measured on the simulated bank (301,646 payments, 2,024 customers)

| Read | Middle | 95% | 99% | Slowest |
|---|---|---|---|---|
| Money trail, 3 round trips | 2.5 ms | 5.0 ms | 6.6 ms | 10.9 ms |
| 14 days of both accounts, 1,000 rows each way | 0.14 ms | | | 0.65 ms |
| All-time totals | 0.10 ms | | 0.42 ms | |
| Totals of an account with 200,000 sent payments | 16.9 ms | | | 22.8 ms |

- One payment takes about 440 bytes with its indexes, 9 of them for the chain length. One million payments a day is about 160 GB a year.
- The payments behind one chain fact, 200 at most, took 0.04 ms on average, among 298,291 payments. The index alone answers it.
- One decision reads 191 short lists (middle), 723 at most.
- The most payments sent by one account is 258. The most received is 25,361 (cash), then 764.
- Money received since a case opened, worked out from payments, equals Python's number in 702 of 702 cases in 4 banks.

### Do chains, loops and groups catch more fraud?

The same model as `train.py`, with facts added from a graph of every payment. Our banks: trained on 12 and judged on 12 others, with 5,152 frauds and 695,739 honest payments, averages of 5 runs. IBM's laundering data (HI-Small), without the payment type: averages of 3 runs.

| Facts added | Fraud missed (lowest to highest) | Honest stopped | IBM: laundering accounts in the 882 most suspicious |
|---|---|---|---|
| None | 116 (112 to 121) | 125 | 481 |
| Loops | 113 (109 to 117) | 128 | 481 |
| Groups | 122 (120 to 126) | 112 | 508 |
| All chain facts, one of which needs a graph walk | 111 (103 to 119) | 106 | 533 |
| **The three chain facts in this plan** | 114 (108 to 120) | 104 | 507 |

- The three facts lower the number of honest payments stopped. The change in missed fraud is within the spread between runs.
- The simulated banks move stolen money at most three times, so only IBM's data tests longer chains.
- The three facts were chosen after these results were seen, so the next table judges them on 12 other banks.

These models were judged on 24 banks that no model had seen: 12 ordinary ones, and 12 harder ones with more fraud rings and takeovers. The 12 harder ones are 6 banks, each with and without a watchlist.

| Model | 12 ordinary banks: fraud missed, of 5,167 | Honest stopped, of 695,313 | 12 harder banks: fraud missed, of 8,020 | Honest stopped, of 688,646 |
|---|---|---|---|---|
| 67 facts, without the chain facts | 81 | 140 | 240 | 152 |
| **`model.json`, 70 facts** | 77 | 126 | 224 | 126 |
| 70 facts, trained again on 24 banks of today's simulator | 81 | 108 | 237 | 121 |

The first two models learned from 24 banks of an earlier version of the simulator. Training again is not clearly better, so `model.json` stays. `train.py` with banks of today's simulator therefore gives another file.

Five runs on today's banks, which differ only in the random start, show how much is chance. They were judged on the 12 ordinary banks:

| Facts | Fraud missed: average (lowest to highest) | Honest stopped | Honest warned | Fraud neither stopped nor warned about |
|---|---|---|---|---|
| 67, without the chain facts | 86 (84 to 92) | 128 (123 to 131) | 1,818 (1,802 to 1,840) | 7 (6 to 8) |
| 70, with them | 82 (79 to 86) | 118 (106 to 128) | 1,755 (1,709 to 1,783) | 7 (6 to 8) |

- With the chain facts, the average run misses less fraud and stops fewer honest payments. The ranges overlap a little.

## pgx v5.13 (Go's PostgreSQL client)

| # | Topic | Behaviour | Evidence | Status |
|---|---|---|---|---|
| G1 | Concurrency | One connection is "not concurrency safe"; `pgxpool` is. Every repository takes a pool. | [pgx](https://pkg.go.dev/github.com/jackc/pgx/v5) | ✅ |
| G2 | Speed | A `Batch` bundles queries "to avoid unnecessary network round trips". | Same page | ✅ |
| G3 | Failure mode | Batched queries "are run in an implicit transaction unless explicit transaction control statements are executed", so one failure undoes all. | Same page | ✅ |

## scikit-learn 1.10

| # | Topic | Behaviour | Evidence | Status |
|---|---|---|---|---|
| S1 | Security | "You should never load a pickle file from an untrusted source". | [Model persistence](https://scikit-learn.org/1.10/model_persistence.html) | ✅ |
| S2 | Limit | "there are no supported ways to load a model trained with a different version of scikit-learn". A JSON file has no such tie. | Same page | ✅ |
| S3 | Edge case | Facts are "converted to dtype=np.float32" before they are compared. | [RandomForestClassifier](https://scikit-learn.org/1.10/modules/generated/sklearn.ensemble.RandomForestClassifier.html) | ✅ |
| S4 | Behaviour | The probability is the "mean predicted class probabilities of the trees in the forest". | Same page | ✅ |
| S5 | Size | `model.json` has 150 trees, 198,642 nodes and 70 facts, in 6.2 MB. No threshold is infinite or not a number. A child always comes after its parent; a leaf has -1 for both children. | Probe | ✅ |
| S6 | Behaviour | Go and plain Python gave the same probability as scikit-learn for 4,000 of 4,000 payments. Rules: round facts to float32, compare `<=` with the float64 threshold, true goes left, take the leaf's stored fraud share as it is, add the trees in order. Dividing the share by the sum of both shares changes the last digit, and so does Python's `sum()`. | Probe | ✅ |

`model.json` was trained on 24 simulated banks. On 12 ordinary banks it had not seen, it missed 77 of 5,167 frauds and stopped 126 of 695,313 honest payments. On 12 harder ones, it missed 224 of 8,020 and stopped 126 of 688,646.

## Go 1.26

| # | Topic | Behaviour | Evidence | Status |
|---|---|---|---|---|
| L1 | Edge case | "An implementation may combine multiple floating-point operations into a single fused operation", and the result can differ from Python's. `float64(x*y) + z` prevents it. | [Go specification](https://go.dev/ref/spec). Probe on this Mac: differs without, equal with | ✅ |
| L2 | Edge case | `math` "does not guarantee bit-identical results across architectures". `math.Log1p` differed from Python in 12,591 of 2,000,000 values by one last digit, and in 0 after rounding to float32. | [math](https://pkg.go.dev/math). Probe | ✅ |
| L3 | Failure mode | `encoding/json` ignores unknown names unless `DisallowUnknownFields` is set. The page does not cover missing names, so the loader checks for them. | [encoding/json](https://pkg.go.dev/encoding/json) | ✅ |

## LadybugDB, through `GraphDatabase`

The production graph service is not chosen (U4), so its limits and restarts have no rows here. The engine reaches it only through the `GraphDatabase` interface in `internal/repository/graph.go`.

| # | Topic | Behaviour | Evidence | Status |
|---|---|---|---|---|
| D1 | Speed | Without the in-memory list of connected accounts, 98,162 payments gave the same answers and took 113 s instead of 66 s, about 0.5 ms more for each payment. | Probe on bank `w9001_0.3` | ✅ |
| D2 | Retries | `MERGE` adds a node or edge only when it is missing. Every edge this plan keeps uses it. | `engine-go/internal/repository/graph.go` | ✅ |

## Compared and not used

- ONNX: [comparisons in float and double can differ](https://onnx.ai/sklearn-onnx/auto_tutorial/plot_ebegin_float_double.html), and the [Go runtime](https://github.com/yalue/onnxruntime_go) needs cgo and a shared library.
- [leaves](https://github.com/dmitryikh/leaves) reads scikit-learn's gradient boosting only, not random forests.
- [m2cgen](https://github.com/BayesWitnesses/m2cgen) writes Go code, so each new model would need a new build.

## Practice documents

- [Rules of Machine Learning](https://developers.google.com/machine-learning/guides/rules-of-ml), rules 5, 29, 32 and 37. Rule 5: "Make sure that the model in your training environment gives the same score as the model in your serving environment."
- [Grab's graph service](https://engineering.grab.com/graph-service-platform): "Historical device and account data are stored in the graph service platform."
- [Neo4j on mule accounts](https://neo4j.com/developer/industry-use-cases/whitepapers/finserv/fraud/mule-account-mitigation/): "every transaction is modelled as a node with connections."
- [Money-mule detection on Indian bank data](https://arxiv.org/pdf/2610.21314), 400 million payments: the graph model found 337 of 373 mules, and the best tree model without connections found 222. It scores accounts, not live payments.
- [Stripe Radar rules](https://docs.stripe.com/radar/rules): "review rules are evaluated after block rules."
