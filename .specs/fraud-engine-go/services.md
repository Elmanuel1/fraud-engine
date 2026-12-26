# The programs around the engine

A design for after task 8 of [plan.md](plan.md). Nothing here is built. Each task needs the user's yes, and so does any new table, column or right.

## The parts

There are six programs (U34 to U36). Each is deployed on its own. They share one codebase, so the messages between them have one definition, and every copy of the engine uses the same rules.

| Program | Who calls it | What it does | What it never does |
|---|---|---|---|
| Bank API | The bank's systems | Asks about a payment, says it went through, takes batches, gives the challenge and takes its result, reports events, customers, frauds and the watchlist | Show reviews, change settings or release a paused payment |
| Staff API | The staff app's server | Reviews and their answers, paused payments, settings, webhooks and training | Ask for a decision on a payment |
| Engine | Only the two APIs | Decides, and is the only one that uses the graph | Take requests from outside |
| [Trainer](training.md) | Nobody | Makes new models | Put a model live |
| Webhook sender | Nobody | Sends the bank what was decided later | Read payments, customers or models |
| Paused payment timer | Nobody | Refuses a paused payment when its time runs out | Release one |

![The bank's systems call the Bank API, and the staff app calls the Staff API. Both call the engine, which uses the database and the graph. The trainer, the webhook sender and the paused payment timer use only the database. The webhook sender calls the bank.](architecture/4-fraud-programs.svg)

- Ada never calls any of them, and neither does her phone. She talks to her bank, and the bank's systems call the Bank API.
- An API checks who is calling and that the request is complete, passes it on and returns the answer. It has no fraud rules and does not use the database.
- The engine is on a private network and accepts only the two APIs, each for its own calls.
- Requests from outside are HTTPS with JSON.

**Jobs never take from live payments** (U36). The engine runs as three sets of copies, which share no processor and no memory:

| Set of the engine | Works on | Settings |
|---|---|---|
| Live | Ada's payment now, and everything the staff do | Those in use |
| Batch | 3,000 salaries | Those in use |
| Trial | [Past payments, then new ones a day later](#the-trial-of-new-settings) | A draft |

They still share the database, and the live and batch sets share the graph, so:

- The trainer and the trial read payments from a copy of the database.
- Every program and every set has a limit on its connections. Together the limits stay below what the database allows, so live payments always find one.
- The batch set asks the graph only a limited number of questions at once.
- Each has a database user of its own, which may do only what its work needs (C32).

**A job that stops loses nothing.** Its work is in the database, and it goes on from there when it starts again. Live payments do not wait for it. While the timer is stopped, a late paused payment stays paused and the staff can no longer release it, so no money goes.

**How the bank learns of a later decision** (U35). The engine saves the decision and the message in one transaction, so neither exists without the other. The timer does the same when it refuses a payment. The webhook sender takes the message, signs it, sends it, and tries again when no answer comes. When the time for trying is over, it keeps the message as failed and writes one `ERROR` line. The bank can still read the decision with `GET /payment-checks/{payment_id}`. The webhook sender is the only program that calls an address given by the bank. The rules for addresses and messages are in [api-formats.md](api-formats.md#webhooks-we-call-the-bank).

The requests and responses are drafted in [api-formats.md](api-formats.md). What other companies do, and what ours lack, is in [api-comparison.md](api-comparison.md).

## Two ways to ask about payments

| | Fast path | Batch path |
|---|---|---|
| For | Ada sends money now | A company pays 3,000 salaries |
| Request | One payment | A list of payments with one batch id |
| Answer | The decision, at once | "Received", then one result for each payment, read by batch id |
| One payment is suspicious | It stops | It stops, and the others go |

Rules for both:

1. Every payment has the bank's own id. The same id with the same details is safe to send again. The same id with other details is refused.
2. No answer means the payment does not go. A late answer counts as no answer, and the time limit is a setting.
3. "It went through" is a separate call for each payment, because a payment that was allowed can still fail at the bank.

Rules for batches:

1. Batches run on the batch set of the engine with a limited number of payments at once, so they never slow the fast path.
2. A batch is checked payment by payment, and also as a whole. Fifty small payments from Ada can be one large theft.
3. "Received" is said only once the batch is saved, so a restart loses nothing.
4. A batch has a largest size, which is a setting. A larger one is refused as a whole, before any payment is checked.

## What others do

- [Monnify](https://developers.monnify.com/docs/disbursements/bulk-transfers): at most 5,000 transfers in a batch, each processed individually.
- [Paystack](https://paystack.com/docs/transfers/bulk-transfers/): a list in one request, and each transfer is checked by its reference.
- [Bank payment files](https://www.cobase.com/insight-hub/pain.002-status-message-guide): a batch can be partially accepted, with a status for each payment.
- [Stripe's card decisions](https://docs.stripe.com/issuing/controls/real-time-authorizations): an answer within 2 seconds, or a rule chosen beforehand applies.

These were read through search on 2026-12-24, not in full. No public document on how a fraud engine checks batches was found, so rules 1 and 2 for batches are our own.

## The safety limit

A mistake in the settings must not stop everybody's payments.

1. The engine compares the share of payments it stopped in the last minutes with a limit. Both numbers are settings. It is a share, not a count, so a busy payday does not reach it.
2. Over the limit, a payment that would be held only because of its score goes through with a warning, and is saved for the staff to look at.
3. Strong evidence still stops a payment: a receiver answered as a mule, reported or on the watchlist, and a failed proof. Otherwise a thief could cause the limit on purpose and then send the money.
4. The engine writes one `ERROR` line and a metric, because a person must act. It returns to normal by itself when the share is below the limit again.
5. The count comes from the saved decisions, so every copy of the engine sees the same one.

## The trial of new settings

A trial is the engine running a draft that is not in use yet (U37). It has two parts, and then a second person decides (U38).

| Part | Payments | Takes | What it shows |
|---|---|---|---|
| 1. Replay | Past ones, such as last month's | As long as the replay runs | How many more and fewer payments would be stopped, and how many of those were reported as fraud |
| 2. Beside live payments | New ones, for 3 days | 3 days | Whether the draft behaves on today's payments as it did on the past ones |

For example, Ngozi writes a draft that stops payments at a score of 55. The trial replays November: 40 more payments stopped, 3 of them reported as fraud. For the next three days it also scores each new payment with the draft, while only the settings in use decide. Then Chidi approves it.

**The replay**

1. `POST /settings-versions/{version_id}/trials` starts it for a period. The answer is `202`, with the address of the result.
2. It takes a snapshot: a frozen copy, in a database and a graph of the trial's own. Live payments go on changing the real ones, and the trial does not see that.
3. The snapshot holds what happened: customers, the payments the bank asked about, those that went through, events, uses of a phone, fraud reports, watchlist entries and the staff's answers. Watchlist entries, and reports from before task 18, are saved only as signs, so those two are read from there. It does not hold what the engine concluded: other signs, connections, scores and decisions. The settings in use made those, and a draft may see them differently.
4. The trial plays what happened before the period with the draft, in the order it came. This builds the signs and the connections, and is not counted.
5. It plays the period and counts. Each payment is judged only by what was known at its time. A report from 10 November says nothing about Ada's payment on 3 November. The exception is a customer's type and birth date: when the bank corrected them, only the new value is saved, and the trial uses it for every day.
6. It plays everything from the end of the period up to now, and does not count it. A trial of November that starts on 15 December then also knows the first half of December.

**Beside live payments**

7. The trial goes on with the memory it has. An hour after each day ends, it takes what is new from the copy of the database and plays it with the draft, as the trainer does for [a new model](training.md#side-by-side). A live payment has been answered before this, so it is never slower and never treated differently.
8. The first counted day is the first whole one after the replay. The hours before it are played and not counted. After the last day the trial is `done`, and its snapshot is deleted. Few of these payments have a report yet, so this part counts payments and not frauds.

**Rules for both**

9. The trial changes nothing live. It saves only its result.
10. It uses the model in use, because that is what the new settings would work with.
11. A draft that affects the model or its results cannot be approved without a finished trial (U33). The engine refuses it, so no app can skip this. The second person still reads the result and decides. The one exception is a draft that goes back to our defaults: it needs no trial, only the second person.

The bank can change six sections today, and `training` is the seventh.

| The draft changes | Example | Tested by |
|---|---|---|
| What the model reads: `rules`, `amounts`, `customer_types` and `review` | The points for a new SIM | A trial, required |
| How sure the model must be, and which score stops a payment: `learned_model` and `decisions` | Stop at 55 | A trial, required |
| `training` | Months to learn from | The next training run. Its model goes live only if it is better, so the draft needs no trial |

- If another model goes live before the draft is approved, the draft needs a new trial. The result names the model it used. If other settings go live, the draft is out of date and is written again, as today.
- A new bank has few past payments. The replay covers all there are. A bank that has never asked about a payment has none to replay and none live, so its trial ends at once, and it can set its customer types on the first day.
- **When it is urgent**, one person goes back to an earlier version at once. It was in use before, so it needs no trial. After a bank's first change there is no earlier version, only our defaults. Going back to those needs no trial either, because we replay the recorded banks with them before a release. That replay does not use a model the bank trained later. A second person approves it, as today. Any other change has to wait for its trial.
- A bank without a model follows the same table, because the facts it saves are what its first model learns from.

## Tasks

| # | Task | Proof |
|---|---|---|
| 9 | **The engine handles many requests at once.** Today one engine takes one at a time | Parallel requests give the same decisions as one after another. Speed is measured. Planned in [many-payments-plan.md](many-payments-plan.md) |
| 10 | **The engine as a private service**, with its health check and metrics, and **the paused payment timer** as a program of its own | The engine starts, stops without losing a payment, and refuses a caller it does not know. With the timer stopped, live payments go on and a late paused payment is never released |
| 11 | **Bank API, fast path**, with [values that are not known](api-formats.md#values-that-are-not-known). The engine has no "not known" for a balance today: it would read it as zero and warn that the payment empties the account | A slow or missing engine never lets a payment go. Repeats are safe. A missing balance or phone gives no warning sign of its own |
| 12 | **Bank API, batch path** | A large batch leaves the fast path's speed unchanged. A restart halfway loses no payment |
| 13 | **Staff API**, without the webhook calls, which come with task 25. Until then the bank learns of a later decision by asking with `GET /payment-checks/{payment_id}` | It cannot ask for a decision. An answer covers only the signs the person saw. Until task 16 is live, a draft that needs a trial is refused once the bank has checked a payment |
| 14 | **Bank API, challenges and events**, from [the decisions](decisions.md#challenges) | It cannot release a payment. Each kind of fraud gets its own challenge. The payment system cannot answer a challenge |
| 15 | **The safety limit** | A setting that would stop everything lets ordinary payments go, still stops those with strong evidence, and raises the alarm |
| 16 | **The trial of new settings** | On a recorded bank where no customer was corrected and the settings and the model stayed the same, both parts give the same decisions as were saved. Live payments are not slower, and nothing live changes. After a restart it goes on, and no day is counted twice. A draft that affects the model or its results is refused without a trial, and after a change of model. One that goes back to our defaults is not |
| 25 | **The webhook sender**, the Staff API's webhook calls, and saving a message with each later decision | It sends to no address inside our own network. A stopped sender loses no message, and a slow bank slows no payment. A message the bank never confirmed is kept as failed. It cannot read a payment |

The [training module](training.md) adds tasks 17 to 24. Tasks 17 and 18 come before task 11, because they save every decision, and `GET /payment-checks/{payment_id}` reads that. The others come after task 13, and so does task 25.

Each task is planned in detail just before it is built, because the tasks before it change the code. Task 9 has its plan.

## To decide before building

| Question | Needed for |
|---|---|
| Tables for batches and their results | 12 |
| Whether a saved decision keeps the suspected kind of fraud, which `GET /payment-checks/{payment_id}` shows. `payment_checks` has no column for it | 11 |
| What a batch as a whole is compared with, such as Ada's usual total for a day | 12 |
| How the bank's systems prove who they are: a key, or a certificate as well | 11 |
| Where the challenge and its answer are saved | 14 |
| Tables for webhooks, their secrets and the messages still to be sent, and the rights of the engine, the webhook sender and the timer on them | 25 |
| Where each request about a payment is saved: its accounts, amount, phone and balance. Today the engine saves only the payments that went through, and without the balance. A trial cannot replay the others, so it cannot say which refused payments a draft would let go | 11, 16 |
| How the trial learns which accounts share an owner. The BVN is only in the graph (C13) | 16 |
| Whether a watchlist entry is saved while the watchlist rule is off. Today it is not, so a draft that turns the rule on finds none of them | 16 |
| The trial's own database and graph, and its right to read the copy | 16 |
| Where the result of a trial is saved, with the model it used | 16 |
| Whether staff can change the 3 days beside live payments, as a new setting | 16 |
| How many days the replay of a required trial must cover, when the bank has that many | 16 |
