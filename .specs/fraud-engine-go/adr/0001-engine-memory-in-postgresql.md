# 0001: The engine's memory is in PostgreSQL

- Status: Accepted
- Date: 2026-12-23
- Deciders: the user; written by Claude
- Scope: `engine-go/`

## Context

The Go engine holds customers, payments, signs and reviews in Go maps. A restart forgets them, and two servers would each know half. The user decided "it should not be held in memory". The graph database is an external service that the engine reaches through one interface.

## Decision

PostgreSQL holds what happened, in six tables. Rows are added once. The engine works out totals, counts and open cases from them when a payment arrives. The graph holds only shared phones, shared owners and money passed on quickly. Who paid whom, and how far money has moved, are in `payments`. Settings and the model stay in memory, because they rarely change.

`PaymentService.Record` saves the payment, whether it passed money on, its signs and any review in one PostgreSQL transaction. When money was passed on quickly, it then writes that connection to the graph with `MERGE`. If either fails, the bank calls again and nothing is counted twice. The second call goes by the saved answer, so the graph always matches PostgreSQL, whatever arrived in between.

## Consequences

- A restart loses nothing, and several servers see the same facts.
- Every decision reads the database. The money trail, the longest read, took 6.6 ms at the 99th percentile.
- About 1 payment in 100 is written to the graph. Following money many steps, or drawing the whole network, means reading `payments` or loading them into the graph.
- `FraudService.Check` fails when PostgreSQL is down, and the payment must not go.
- Tests and comparison commands need a temporary PostgreSQL.
- The payments table grows by about 160 GB a year at one million payments a day.

## Alternatives

Snapshots of memory, payments in the graph, and one table for every event. The reasons against each are in [decisions.md](../decisions.md#simpler-options-considered).
