# Our APIs beside those of other companies

Read on 2026-12-24 from public documents: Flagright, SEON, Sift, Stripe Radar and Marqeta. Flagright is the closest to us, because it checks payments between accounts. Sardine, Unit21 and Featurespace show their API documents to customers only, and nothing about endpoints was found for Feedzai or NICE Actimize.

Numbers 1 and 2 are in [the formats](api-formats.md). The others are added only when the user agrees.

## Missing from ours

| # | What | Who has it | Why we need it |
|---|---|---|---|
| 1 | **The engine tells the bank when something is decided later**: a paused payment released, refused or expired, and a batch finished | Flagright, SEON, Sift and Stripe send a signed message to an address the customer gives (a webhook) | After `hold`, our payment system has no way to learn what the staff decided |
| 2 | **Read one payment's decision** | Flagright `GET /transactions/{id}` | After a lost connection, or when a message in 1 did not arrive. Needs decisions to be saved |
| 3 | **What happened to a payment besides "it went through"**: failed, reversed, refunded | Flagright's payment events have nine states, among them `DECLINED`, `REVERSED` and `REFUNDED` | A returned payment still counts in Ada's totals and in the money Bola received |
| 4 | **"That was not fraud after all"** | SEON removes or replaces a label. Marqeta `POST /fraud` takes both mistakes: fraud we allowed and genuine payments we stopped | A wrong report keeps adding points to Bola. Both kinds of mistake help training |
| 5 | **Take an account off the watchlist** | Flagright, SEON and Stripe | We can only add |
| 6 | **A limit on how fast one caller may ask**, with status `429` | Flagright and Sift, which documents 500 requests a second | One faulty caller must not slow everyone |
| 7 | **A test address** with made-up data | Flagright, SEON and Sift | A bank connects and tests before real payments |

Numbers 2 to 5 may need a table, a column or a right, which the user decides.

## Done differently

| Subject | Theirs | Ours | Keep ours? |
|---|---|---|---|
| Saving a payment | Flagright saves it at the check, then takes only changes of state | Check first, then the whole payment again once it went through | Yes for now. It is simple, and an unpaid payment never enters the totals. Look again with 2 and 3 |
| Batches | Flagright: `POST`, results read in pages, and a message when it is done | `PUT` with the bank's id, results in one answer | Yes, but add pages and the message |
| Challenge | Sift runs one itself: it sends a code and checks it | The bank asks the customer and sends back the result | Yes. The bank already has the face check, and a code by message can be stolen |
| Allowed, but worth a look | Flagright has a fourth answer, `FLAG` | `allow`, and the account goes on watch for the staff | Yes |
| Times | Flagright: a count of milliseconds. Sift: the same in its events | UTC text, such as `2026-12-24T09:15:00Z` | Yes. A person can read it |
| Fixed values | Flagright and SEON: capitals for the decision | Small letters | Yes, the user's choice |

## Theirs, but not for us now

- Comments on a case, handing a case to a colleague, and reports to the authorities: the staff app's side, or later.
- Deleting a person's data (SEON, Sift): decided together with how long records are kept.
- Checks of an email, phone number or internet address: another product.

## Sources

- Flagright: [check a payment](https://docs.flagright.com/framl-api/api-reference/api-reference/transactions/verify), [payment events](https://docs.flagright.com/framl-api/api-reference/api-reference/transaction-events/create), [batches](https://docs.flagright.com/framl-api/api-reference/api-reference/batch/verify-transaction), [signed messages](https://docs.flagright.com/framl-api/guides/webhooks/signatures), [status update message](https://docs.flagright.com/framl-api/api-reference/webhooks/transaction/transaction-status-update)
- SEON: [labels](https://docs.seon.io/api-reference/label-api), [lists](https://docs.seon.io/api-reference/lists-api), [webhooks](https://docs.seon.io/api-reference/webhooks)
- Sift: [all APIs](https://developers.sift.com/docs/curl)
- Stripe: [reviews](https://docs.stripe.com/api/radar/reviews), [value lists](https://docs.stripe.com/api/radar/value_lists)
- Marqeta: [fraud feedback](https://www.marqeta.com/docs/developer-guides/using-fraud-feedback-api)
