# The APIs in front of the engine

A design for after task 8 of [plan.md](plan.md). Nothing here is built. Each task needs the user's yes, and so does any new table, column or right.

## The parts

| Program | Who calls it | What it does | What it never does |
|---|---|---|---|
| Payments API | The bank's payment system | Asks about a payment, says it went through, takes batches | Show reviews or change settings |
| Staff API | The staff app's server | Reviews and their answers, paused payments, settings | Ask for a decision on a payment |
| Customer API | The servers behind the customer apps: mobile, web or another | Shows the challenge, takes the answer, reports events | Release a paused payment |
| Engine | Only the three APIs | Decides, and is the only one that uses the graph. Only the engine and the [trainer](training.md) use the database | Take requests from outside |

- Each program is deployed on its own. They share one codebase, so the messages between them have one definition.
- An API checks who is calling and that the request is complete, passes it on and returns the answer. It has no fraud rules.
- The engine is on a private network and accepts only the three APIs, each for its own calls.
- Requests from outside are HTTPS with JSON.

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

1. Batches run on engine copies of their own with a limited number of payments at once, so they never slow the fast path.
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

## The trial on past payments

Before the second person approves new settings, they can see what those settings would have done.

1. `POST /settings-versions/{version_id}/trials` starts it for a period, such as last month. The answer is `202`, with the address of the result.
2. `GET /settings-versions/{version_id}/trials/{trial_id}` gives the result: payments checked, how many more and fewer would be stopped, and how many of those were reported as fraud.
3. It runs the same engine code with a memory of its own, over everything saved that can change a decision, in the order it came: customers, payments, events, uses of a phone, fraud reports, watchlist entries and the staff's answers. It changes nothing live and never runs on the copies that answer payments.
4. The memory at the start of the period is built the same way, from what was saved before it. Those earlier payments are recorded but not counted in the result.
5. It uses the model in use, because that is what the new settings would work with.
6. A draft that affects the model or its results cannot be approved without a finished trial (U33). The engine refuses it, so no app can skip this. The second person still reads the result and decides. The one exception is a draft that goes back to our defaults: it needs no trial, only the second person.

The bank can change six sections today, and `training` is the seventh.

| The draft changes | Example | Tested by |
|---|---|---|
| What the model reads: `rules`, `amounts`, `customer_types` and `review` | The points for a new SIM | A trial, required |
| How sure the model must be, and which score stops a payment: `learned_model` and `decisions` | Stop at 55% | A trial, required |
| `training` | Months to learn from | The next training run. Its model goes live only if it is better, so the draft needs no trial |

- If another model goes live after the trial, the draft needs a new trial. The result names the model it used.
- A new bank has few past payments. Its trial covers all there are. With none, it ends at once with 0 payments, so the bank can set its customer types on the first day.
- **When it is urgent**, one person goes back to an earlier version at once. It was in use before, so it needs no trial. After a bank's first change there is no earlier version, only our defaults. Going back to those needs no trial either, because we replay the recorded banks with them before a release. That replay does not use a model the bank trained later. A second person approves it, as today. Any other change has to wait for its trial.
- A bank without a model follows the same table, because the facts it saves are what its first model learns from.

## Tasks

| # | Task | Proof |
|---|---|---|
| 9 | **The engine handles many requests at once.** Today one engine takes one at a time | Parallel requests give the same decisions as one after another. Speed is measured. Planned in [many-payments-plan.md](many-payments-plan.md) |
| 10 | **The engine as a private service**, with its health check, metrics and the clock that cancels late paused payments | It starts, stops without losing a payment, and refuses a caller it does not know |
| 11 | **Payments API, fast path**, with [values that are not known](api-formats.md#values-that-are-not-known). The engine has no "not known" for a balance today: it would read it as zero and warn that the payment empties the account | A slow or missing engine never lets a payment go. Repeats are safe. A missing balance or phone gives no warning sign of its own |
| 12 | **Payments API, batch path** | A large batch leaves the fast path's speed unchanged. A restart halfway loses no payment |
| 13 | **Staff API** | It cannot ask for a decision. An answer covers only the signs the person saw. Until task 16 is live, a draft that needs a trial is refused once the bank has checked a payment |
| 14 | **Challenges and the Customer API**, from [the decisions](decisions.md#challenges) | It cannot release a payment. Each kind of fraud gets its own challenge |
| 15 | **The safety limit** | A setting that would stop everything lets ordinary payments go, still stops those with strong evidence, and raises the alarm |
| 16 | **The trial on past payments** | With the settings in use, the trial gives the same decisions as were saved. Live payments are not slower. A draft that affects the model or its results is refused without a trial, and after a change of model. One that goes back to our defaults is not |

The [training module](training.md) adds tasks 17 to 24. Tasks 17 and 18 come before task 11, because they save every decision, and `GET /payment-checks/{payment_id}` reads that. The others come after task 13.

Each task is planned in detail just before it is built, because the tasks before it change the code. Task 9 has its plan.

## To decide before building

| Question | Needed for |
|---|---|
| Tables for batches and their results | 12 |
| Whether a saved decision keeps the suspected kind of fraud, which `GET /payment-checks/{payment_id}` shows. `payment_checks` has no column for it | 11 |
| What a batch as a whole is compared with, such as Ada's usual total for a day | 12 |
| How the bank's systems prove who they are: a key, or a certificate as well | 11 |
| Where the challenge and its answer are saved | 14 |
| Tables for webhooks and for the messages still to be sent | 11 to 13 |
| Where the result of a trial is saved, with the model it used | 16 |
| How many days a required trial must cover, when the bank has that many | 16 |
