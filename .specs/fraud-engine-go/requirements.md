# Requirements: the learned model and the engine's memory in Go

## Systems

- **The engine**: the Go engine in `engine-go/`.
- **The trainer**: `fraudengine/train.py`.
- **The facts command**: `engine-go/cmd/trainingfacts`, new.
- **The Bank API, the webhook sender and the timer**: programs planned in [services.md](services.md#the-parts). The timer refuses paused payments whose time has run out.
- **The trial**: a set of copies of the engine that runs a draft of the settings.

The requirements of the [training module](training.md#requirements), R1 to R33, are in its own file. There, "the trainer" is the new Go program that uses `train.py`.

Terms are in [decisions.md](decisions.md#terms). The percentages are settings; the numbers here are their defaults.

## Memory

| ID | Requirement | Task |
|---|---|---|
| M1 | The engine shall keep customers, events, payments, signs, reviews and doubted payments in PostgreSQL, and hold only settings and the model in memory. | 3 to 5 |
| M2 | When the engine restarts halfway through a bank's payments, the engine shall give the same decisions as one that did not restart. | 5 |
| M3 | When a payment, a fraud report, an event, a phone, a watchlist entry or a customer is sent again with the same details, the engine shall change nothing. | 3, 4 |
| M4 | If the database cannot be reached while a payment is checked, then the engine shall return an error instead of a decision, so that the payment does not go. | 3 |
| M5 | If writing to the graph fails after a payment was saved, then the engine shall complete the graph from the saved payment when `PaymentService.Record` is called again. | 3, 4 |
| M6 | When two servers add a sign to one account at the same time, the engine shall count both signs. | 4 |
| M7 | The engine's database user shall be unable to delete rows, change tables, or update any column other than those named in the plan. | 2 |
| M8 | When a person answers a review, the engine shall save the answer, their name, their reason and the time. | 4 |
| M9 | If an answer has no name or no reason, then the engine shall refuse it. | 4 |
| M10 | When an account cleared as honest gets a new sign, the engine shall count only the signs that came after the last one the person saw. | 4 |
| M11 | When a payment goes through, the engine shall save its chain length: one more than the longest payment it passes on, or 1. | 3 |
| M12 | The engine shall write a payment to the graph only when it passes money on quickly. | 5 |

## Many payments at once

Planned in [many-payments-plan.md](many-payments-plan.md).

| ID | Requirement | Task |
|---|---|---|
| M13 | While the engine works on a payment, it shall use one version of the settings and the model from beginning to end. | 9b |
| M14 | When one engine works on several payments at the same time, it shall give the same decisions, facts and cases as one after another, for payments that share no account, phone or owner. | 9a, 9d |
| M15 | While payments by one payer wait to be saved, they shall together hold at most one database connection of each engine. | 9c |
| M16 | When the same payment is saved twice at the same time, both calls shall go by what was saved. | 9c |
| M17 | If a payment is reported while the engine connects its accounts in the graph, then the engine shall leave no connection, unless the payer is a suspect or passed money on to the same account with a payment that was not reported and not made before the newest report between the two. | 9c |

## Putting settings in use

The reasons are U33, U37, U38, C26, C27, C30 and C31 in [decisions.md](decisions.md). The settings meant here are listed in [services.md](services.md#the-trial-of-new-settings). A trial is finished when both its replay and its days beside live payments are done.

| ID | Requirement | Task |
|---|---|---|
| V1 | If a draft, other than one that goes back to our defaults, changes a setting that affects the model or its results, and has no finished trial with the model in use, then the engine shall refuse to approve it. | 16 |
| V2 | While task 16 is not built and the bank has checked a payment, the engine shall refuse to approve a draft, other than one that goes back to our defaults, that changes a setting that affects the model or its results. | 13 |
| V3 | When a person goes back to an earlier version of the settings, the engine shall use it without a trial. | 13 |
| V4 | When a second person approves going back to our defaults, the engine shall use them without a trial. | 13 |
| V5 | When the bank has fewer past payments than a trial must cover, the engine shall run the replay over all there are, also when there are none. | 16 |
| V6 | When the replay of a trial is done and the bank has asked about a payment before, the trial shall play the payments since the end of the replayed period without counting them, and then those of 3 whole days, without changing or delaying a decision. | 16 |
| V7 | While a trial plays a payment, it shall use only what was known at the time of that payment, and the latest saved type and birth date of each customer. | 16 |
| V8 | The trial shall work out signs and connections with the draft, and shall read from the live engine's signs only fraud reports and watchlist entries. | 16 |
| V9 | When a trial ends, also when it fails, the engine shall delete its snapshot. | 16 |

## The programs

The reasons are U34 to U36, C28 and C32 in [decisions.md](decisions.md). The programs are in [services.md](services.md#the-parts).

| ID | Requirement | Task |
|---|---|---|
| G1 | While a batch, a trial or a training run is working, 99% of live decisions shall take under 100 ms, leaving out the time spent in the graph, and the live engine's time in the graph shall not grow by more than a tenth. | 12, 16, 21 |
| G2 | When a decision is made after the bank was already answered, the engine or the timer shall save the decision and its message in one transaction. | 10, 13, 25 |
| G3 | If the bank does not confirm a message, then the webhook sender shall send it again, with longer and longer waits, until the time saved with the message. After that it shall keep the message as failed and write one `ERROR` line. | 25 |
| G4 | If an address leads into our own network or is not on the deployment's list, then the webhook sender shall not call it. | 25 |
| G5 | If one of the bank's systems makes a call it was not given, then the Bank API shall refuse it with `403`. | 11, 14 |
| G6 | While the timer is stopped, a paused payment whose time has run out shall stay stopped. | 10 |

## The model

| ID | Requirement | Task |
|---|---|---|
| L1 | The trainer shall write the model as JSON: fact names, trees, and the settings it learned with. | 1 |
| L2 | The engine shall give the same probability as scikit-learn for the same facts. | 1 |
| L3 | If the model file is missing, broken, or needs a fact the engine cannot make, then the engine shall refuse to start and name the problem. | 1, 7 |
| L4 | Where `FRAUD_MODEL_FILE` is not set, the engine shall decide by the rules alone. | 7 |
| L5 | The engine shall make the 70 facts with the same float32 values as Python. | 6 |
| L6 | If a settings change takes away a fact the model reads, then the engine shall keep the earlier settings and log an `ERROR`. | 7 |
| L7 | When the settings the model learned with differ from those in use, the engine shall log a `WARN` naming them. | 7 |

## Decisions with the model

| ID | Requirement | Task |
|---|---|---|
| D1 | When the probability is at least 55% and the rules did not stop the payment, the engine shall hold it with a score of at least 60. When the rules named no kind of fraud, the kind is `UNUSUAL`. | 7 |
| D2 | When the probability is below 40%, the rules refuse the payment and neither account waits for a review, the engine shall hold it for a person with a score of at most 89. | 7 |
| D3 | When the probability is below 40%, the rules refuse the payment and an account waits for a review, the engine shall ask the customer for proof with a score of 59, and add the payment to each waiting review of the two accounts. | 7 |
| D4 | When the probability is below 40% and the rules hold the payment, the engine shall ask the customer for proof with a score of 59. | 7 |
| D5 | When the probability is at least 15% and the payment is neither held nor refused, the engine shall set `Decision.Warn`. | 7 |
| D6 | When the model changes an action, the engine shall add the probability to the reasons. | 7 |
| D7 | When a person answers a review, the engine shall leave its doubted payments out of `Case.ToCheck`. | 7 |
| D8 | The engine shall give the same action, score, reasons, warning and payments to check as Python for every payment of the 14 recorded banks. | 7 |

## Training

| ID | Requirement | Task |
|---|---|---|
| T1 | The facts command shall write one line for each outgoing payment that went through, with its payment id and 70 facts, using the code that decides. | 8 |
| T2 | The trainer shall train from that file and shall not work out facts itself. | 8 |
| T3 | If the file's settings differ from the trainer's, then the trainer shall stop and name the differences. | 8 |

## Speed

| ID | Requirement | Task |
|---|---|---|
| S1 | The engine shall decide 99% of payments in under 100 ms on the largest recorded bank, leaving out the time spent in the graph. | 5, 8 |
| S2 | The engine shall read at most 1,000 payments in each direction for one account's recent history. | 6 |
| S3 | While one engine works on 8 payments at the same time, it shall decide 99% of payments in under 100 ms on the largest recorded bank, leaving out the time spent in the graph. | 9d |

## Patterns used

| Pattern | IDs |
|---|---|
| Always | M1, M7, M12, V8, L1, L2, L5, D8, T1, T2, S1, S2 |
| While | M13, M15, V2, V7, G1, G6, S3 |
| When | M2, M3, M6, M8, M10, M11, M14, M16, V3 to V6, V9, G2, L7, D1 to D7 |
| If, then | M4, M5, M9, M17, V1, G3 to G5, L3, L6, T3 |
| Where | L4 |

## Build order

Task 1, then 2 to 5, then 6 to 8. Tasks 2 to 5 do not need task 1. Task 9 comes after task 8, as 9a to 9d.

## Out of scope

The list is in [decisions.md](decisions.md#outside-this-step).
