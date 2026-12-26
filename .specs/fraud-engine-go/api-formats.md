# Requests and responses of the APIs

A draft for the user to change. Nothing here is built. The parts and the rules are in [services.md](services.md).

Amounts are in the small unit: 200,000 naira is `20000000` kobo. Every time is in UTC and ends in `Z`, in requests and in responses. Any other time is refused with `400`, so nobody has to guess. The apps show local time. Every request carries the caller's own proof of who it is. Fixed values are in small letters, such as `cash_out`. The engine's code and tables keep their own capitals, and the API translates.

## Every endpoint

An address names a thing, and the method says what happens to it. `GET` reads and changes nothing. `PUT` saves one thing under an id the caller chose, so sending it again is safe by the HTTP standard. `POST` is for everything else. `v1` is the version of the API. The host names are examples.

### Bank API: `https://bank.fraud.example.com/v1`

For the bank's payment system:

| Method | Address | What it does | Success |
|---|---|---|---|
| `POST` | `/payment-checks` | Can this payment go? | `201`, asked again `200` |
| `GET` | `/payment-checks/{payment_id}` | The latest decision on a payment | `200` |
| `PUT` | `/payments/{payment_id}` | The money went through | `201`, repeat `200` |
| `PUT` | `/batches/{batch_id}` | Check many payments | `202` |
| `GET` | `/batches/{batch_id}` | The batch's results | `200` |

For the servers behind the bank's customer apps:

| Method | Address | What it does | Success |
|---|---|---|---|
| `GET` | `/challenges/{challenge_id}` | What to ask the customer | `200` |
| `PUT` | `/challenges/{challenge_id}/response` | The customer's answer or proof | `201`, repeat `200` |
| `POST` | `/accounts/{account_id}/events` | Something happened, such as a password reset | `201`, repeat `200` |

For the bank's systems that keep customers and frauds. Their requests are not drafted yet:

| Method | Address | What it does | Success |
|---|---|---|---|
| `PUT` | `/customers/{account_id}` | A new customer, or a corrected type or birth date | `201`, again `200` |
| `POST` | `/reports` | A payment was reported as fraud | `201`, repeat `200` |
| `PUT` | `/watchlist/{account_id}` | An account is on the watchlist | `201`, repeat `200` |

Each of the bank's systems has a proof of its own and may make only the calls the bank gives it. A stolen key of the payment system can then not answer a challenge.

### Staff API: `https://staff.fraud.example.com/v1`

| Method | Address | What it does | Success |
|---|---|---|---|
| `GET` | `/reviews` | The accounts to review, most money first | `200` |
| `GET` | `/reviews/{account_id}` | One account and its warning signs | `200` |
| `POST` | `/reviews/{account_id}/verdicts` | Honest or mule | `201`, repeat `200` |
| `GET` | `/paused-payments` | The paused payments, least time left first | `200` |
| `POST` | `/paused-payments/{payment_id}/decisions` | Release or refuse it | `201`, repeat `200` |
| `GET` | `/settings-versions` | Every version of the settings, and which one is in use | `200` |
| `POST` | `/settings-versions` | A draft of new settings | `201` |
| `GET` | `/settings-versions/{version_id}` | One version | `200` |
| `POST` | `/settings-versions/{version_id}/decisions` | A second person approves or rejects the draft | `201`, repeat `200` |
| `POST` | `/settings-versions/{version_id}/trials` | Try the draft on past payments, then beside live ones | `202` |
| `GET` | `/settings-versions/{version_id}/trials/{trial_id}` | What it would have done | `200` |
| `GET` | `/webhooks` | The registered webhooks | `200` |
| `POST` | `/webhooks` | Register an address | `201` |
| `GET` | `/webhooks/{webhook_id}` | One webhook, and whether its last messages arrived | `200` |
| `POST` | `/webhooks/{webhook_id}/decisions` | A second person approves or rejects it | `201`, repeat `200` |
| `POST` | `/webhooks/{webhook_id}/test-messages` | Send a test message | `202` |
| `POST` | `/webhooks/{webhook_id}/secrets` | A new secret. The old one works for one more day | `201` |
| `DELETE` | `/webhooks/{webhook_id}` | Stop sending to it | `204` |

The five calls for training a model, from "train now" to going back, are in [training.md](training.md#the-staff-api).

### One whole request and response

```http
POST /v1/payment-checks HTTP/1.1
Host: bank.fraud.example.com
Content-Type: application/json
Accept: application/json, application/problem+json
Authorization: (the payment system's own proof)

{"payment_id":"TXN-1001","at":"2026-12-24T09:15:00Z","from_account":"ADA-01","to_account":"BOLA-01","amount":20000000,"kind":"transfer","device_id":"ada-phone","balance_before":50000000}
```

```http
HTTP/1.1 201 Created
Location: /v1/payment-checks/TXN-1001
Content-Type: application/json

{"payment_id":"TXN-1001","action":"challenge","suspected":"scam","score":35,"reasons":["receiver received 1 payment(s) reported as fraud"],"challenge_id":"CH-77","settings_version":"3f9a1c"}
```

## Values that are not known

`null` means "we do not know". Leaving the field out means the same. It is never read as `false`, zero or an empty text.

| Field | May be `null`? | What the engine does without it |
|---|---|---|
| `payment_id`, `at`, `from_account`, `to_account`, `amount`, `kind` | No, `400` | |
| `device_id` | Yes | Skips the checks on the phone |
| `balance_before` | Yes | Skips the checks on the share of the balance |
| `on_call` and later signals from the bank's customer apps | Yes | Skips that signal |

- A signal that is not known adds no points and takes none away. The other checks still run.
- The model is told that the value is not known. It never gets a made-up one.
- A signal is `null` by itself, not the whole group: a website sends `"on_call": null` and still sends the rest.
- The share of payments without each signal is a metric. A sudden rise means that an app is broken, or that somebody hides something.

## Kinds

| Payment `kind` | Meaning | Checks on the receiver |
|---|---|---|
| `transfer` | Money sent to another account | Yes |
| `cash_out` | Cash taken from a machine or an agent | No, but it can show that money was passed on quickly |
| `pos` | A purchase in a shop | No |
| `bill` | Electricity, airtime, television and the like | No |
| `loan` | A loan the bank pays out to the customer. Sent only once it is paid | No |

| Event `kind` | Also needs |
|---|---|
| `login` | `device_id` |
| `password_reset` | `device_id` |
| `device_registered` | `device_id` |
| `sim_swapped` | nothing |
| `limit_raised` | nothing |
| `beneficiary_added` | `beneficiary`, the account that was added |

Any other kind is refused with `400`. The engine's code today treats an unknown payment kind like a shop, so a misspelled `transfer` would skip the checks on the receiver.

## Bank API, for the payment system

### Can this payment go?

`POST /payment-checks`

```json
{
  "payment_id": "TXN-1001",
  "at": "2026-12-24T09:15:00Z",
  "from_account": "ADA-01",
  "to_account": "BOLA-01",
  "amount": 20000000,
  "kind": "transfer",
  "device_id": "ada-phone",
  "balance_before": 50000000
}
```

```json
{
  "payment_id": "TXN-1001",
  "action": "challenge",
  "suspected": "scam",
  "score": 35,
  "reasons": ["receiver received 1 payment(s) reported as fraud"],
  "challenge_id": "CH-77",
  "settings_version": "3f9a1c"
}
```

| `action` | In a word | What the bank does |
|---|---|---|
| `allow` | Yes | Sends the money |
| `block` | No | Refuses the payment |
| `challenge` | Challenge | Asks the customer, sends us the result, and asks again with the same `payment_id` |
| `hold` | Wait | Waits for the bank's staff, 24 hours at most (C29) |

`challenge_id` is there only for `challenge`. The engine's code calls that action `VERIFY` today.

### What was decided?

`GET /payment-checks/TXN-1003`, after a lost connection, or when a webhook message did not arrive

```json
{
  "payment_id": "TXN-1003",
  "action": "allow",
  "decided_by": "staff",
  "suspected": "scam",
  "score": 65,
  "reasons": ["receiver received 1 payment(s) reported as fraud"],
  "checked_at": "2026-12-24T09:15:00Z",
  "decided_at": "2026-12-24T11:30:00Z",
  "settings_version": "3f9a1c"
}
```

`action` is always what the bank does now, with the same four values as in the check. `decided_by` says who decided last.

| What happened | `action` | `decided_by` |
|---|---|---|
| The engine allowed it | `allow` | `engine` |
| It waits for the customer | `challenge` | `engine` |
| It waits for the staff | `hold` | `engine` |
| The staff released it | `allow` | `staff` |
| The engine refused it | `block` | `engine` |
| The staff refused it | `block` | `staff` |
| Nobody decided in time | `block` | `time_limit` |

- Reading a decision never makes a new one. A payment that was never checked is `404`, and does not go.
- After a challenge the bank asks with `POST /payment-checks` again. This address then gives the newer decision.
- The names of the staff are not in it. They are for the Staff API.

### The money went through

`PUT /payments/TXN-1001`, with the same body as the check, without `payment_id`, which is in the address. Money arriving from other banks is sent here too, without a check first.

Status `201`, or `200` when it was saved before:

```json
{ "payment_id": "TXN-1001", "saved": true }
```

### Many payments

`PUT /batches/SALARIES-DEC`

```json
{
  "payments": [
    { "payment_id": "TXN-2001", "at": "...", "from_account": "SHOP-01", "to_account": "CHIDI-01", "amount": 15000000, "kind": "transfer", "balance_before": 900000000 },
    { "payment_id": "TXN-2002", "at": "...", "from_account": "SHOP-01", "to_account": "BOLA-01", "amount": 15000000, "kind": "transfer", "balance_before": 885000000 }
  ]
}
```

Status `202`. The results are read at the same address:

```json
{ "batch_id": "SALARIES-DEC", "status": "received", "payments": 2 }
```

`GET /batches/SALARIES-DEC`

```json
{
  "batch_id": "SALARIES-DEC",
  "status": "done",
  "results": [
    { "payment_id": "TXN-2001", "action": "allow", "score": 0, "reasons": [] },
    { "payment_id": "TXN-2002", "action": "hold", "suspected": "scam", "score": 65, "reasons": ["..."] }
  ]
}
```

While it is being checked, `status` is `checking` and `results` has those that are ready.

## Staff API, for the staff app's server

`GET /reviews`

```json
{
  "reviews": [
    {
      "account": "BOLA-01",
      "sent_for_review_at": "2026-12-24T10:00:00Z",
      "received_since_first_sign": 20000000,
      "signs": [
        { "kind": "report", "reason": "received a payment reported as fraud" },
        { "kind": "dormant", "reason": "..." }
      ],
      "last_sign": 412
    }
  ]
}
```

`POST /reviews/BOLA-01/verdicts`

```json
{ "verdict": "honest", "by": "Ngozi", "reason": "a shop with many customers", "last_sign_seen": 412 }
```

```json
{ "account": "BOLA-01", "verdict": "honest", "on_watch": false }
```

`POST /paused-payments/TXN-1003/decisions`

```json
{ "decision": "release", "by": "Ngozi", "reason": "Ada confirmed it on the phone" }
```

`POST /settings-versions`

```json
{ "changes": { "decisions": { "hold_at": 55 } }, "by": "Ngozi", "reason": "more tricks this month" }
```

`GET /settings-versions/12/trials/3`

```json
{
  "status": "done",
  "from": "2026-11-01T00:00:00Z",
  "to": "2026-12-01T00:00:00Z",
  "payments": 90000,
  "model_from_run": 41,
  "stopped_more": { "payments": 40, "reported_as_fraud": 3 },
  "stopped_fewer": { "payments": 5, "reported_as_fraud": 0 },
  "beside_live": { "days": 3, "of_days": 3, "payments": 9100, "stopped_more": 4, "stopped_fewer": 1 }
}
```

`status` is `replaying`, `beside_live`, `done` or `failed`. A trial that failed cannot be used for an approval, and `problem` says why.

`model_from_run` is the training run whose model the trial used, or `null` for what the bank started with.

`POST /settings-versions/12/decisions`, by a second person

```json
{ "decision": "approve", "by": "Chidi", "reason": "agreed" }
```

## Bank API, for the servers behind the customer apps

A customer app is whatever the customer pays with: the bank's mobile app, its website or another one. All of them reach us through the bank's servers, with the same calls.

`GET /challenges/CH-77`

```json
{
  "challenge_id": "CH-77",
  "payment_id": "TXN-1001",
  "kind": "questions",
  "questions": ["told_to_send", "money_not_safe", "met_receiver"]
}
```

The app has the words for each question, in the customer's language.

`PUT /challenges/CH-77/response`

```json
{ "answers": { "told_to_send": true, "money_not_safe": false, "met_receiver": false } }
```

```json
{ "challenge_id": "CH-77", "status": "answered" }
```

For a suspected takeover the customer proves who they are. `GET /challenges/CH-78`

```json
{
  "challenge_id": "CH-78",
  "payment_id": "TXN-1002",
  "kind": "proof",
  "accepted": ["face", "token"]
}
```

`PUT /challenges/CH-78/response`

```json
{ "proof": { "method": "face", "passed": true } }
```

```json
{ "challenge_id": "CH-78", "status": "answered" }
```

- The bank checks the face or the token with what it has already. The engine gets only the method and the result, never a picture or a code.
- The result comes from the bank's server, never straight from the phone, because a thief may control the phone.
- `face` is a live face compared with the picture the bank has. `token` is a code from the bank's own token.
- A code by SMS is not accepted: after a SIM swap, the thief receives it.

`POST /accounts/ADA-01/events`

```json
{ "kind": "password_reset", "at": "2026-12-24T08:00:00Z", "device_id": "ada-phone" }
```

Status `201`:

```json
{ "saved": true }
```

These calls never say why a payment is suspicious, because the customer may be the fraudster.

## Webhooks: we call the bank

### Registration

`POST /webhooks` on the Staff API

```json
{
  "url": "https://bank.example.com/fraud-events",
  "kinds": ["payment_released", "payment_refused", "payment_expired", "batch_done"],
  "by": "Ngozi",
  "reason": "the payment system"
}
```

```json
{
  "webhook_id": "WH-3",
  "url": "https://bank.example.com/fraud-events",
  "kinds": ["payment_released", "payment_refused", "payment_expired", "batch_done"],
  "status": "waiting_for_approval",
  "secret": "shown only in this response"
}
```

`status` is `waiting_for_approval`, `active`, `rejected` or `off`. After approval, a test message must get a `2xx` reply before the webhook becomes `active`.

- A second person approves it, as with settings, because an address in the wrong hands gets the bank's messages.
- Only `https`, and only host names the deployment allows. Without that, a webhook could be pointed at a system inside our own network.
- Redirects are not followed.
- Only the [webhook sender](services.md#the-parts) calls these addresses, and it turns the webhook to `active`. The engine's own calls to the graph and to the bank's metrics collector go only to addresses the deployment sets.

### A message

```json
{ "event_id": "EV-501", "kind": "payment_released", "payment_id": "TXN-1003", "at": "2026-12-24T11:30:00Z" }
```

- `X-Signature-Time` is when this copy was sent, in whole seconds since 1970, such as `1798111800`. A repeat has a new one. `at` in the body is when the event happened, and stays the same.
- `X-Signature` is an HMAC with SHA-256, made with the secret, in lowercase hex. It covers the value of `X-Signature-Time`, a full stop, and the body exactly as it was sent: `1798111800.{"event_id":...}`.
- The bank refuses a wrong signature, and a time more than 5 minutes from its own clock.
- Any `2xx` reply within 10 seconds means it arrived. Otherwise it is sent again, with longer and longer waits, for several hours. How long is a setting, and it is saved with the message. After that the message is kept as failed, and `GET /webhooks/{webhook_id}` shows it.
- The same message can arrive twice, and messages can arrive in another order. `event_id` stays the same in a repeat.
- A message has no account, amount or reason.
- No message means the payment stays paused.

## Status codes and headers

These follow [RFC 9110](https://www.rfc-editor.org/rfc/rfc9110) for HTTP, [RFC 9457](https://www.rfc-editor.org/rfc/rfc9457) for errors and [RFC 3339](https://www.rfc-editor.org/rfc/rfc3339) for times.

| Status | When | Header |
|---|---|---|
| `200` | A list or one thing that was read, a payment checked again, an answer that was saved, or a repeat of something already saved | |
| `201` | Something was saved for the first time, such as a decision, whatever it is | `Location`, when the request was a `POST` |
| `202` | A batch, a trial or a test message was accepted and is not done yet | `Location`, when the request was a `POST` for a trial |
| `204` | A webhook was turned off | |
| `400` | Something is missing or not valid | |
| `401` | The caller is not known | `WWW-Authenticate` |
| `403` | This caller may not make this call | |
| `404` | There is no such address or thing | |
| `405` | The address exists, but not with this method | `Allow` |
| `409` | The same id was used with other details, the challenge was answered before with other answers, or a draft that affects the model or its results has no finished trial with the model in use. Going back to our defaults needs none | |
| `413` | The batch is larger than the setting allows | |
| `415` | The body is not `application/json` | |
| `503` | The engine cannot decide now | `Retry-After` |

- `hold` and `block` come with status `201` or `200` too. The request worked, and the decision is in the body.
- Any status other than `201` or `200` on a check, or no answer in time, means the payment does not go.
- `PUT` is safe to repeat by the standard. HTTP does not promise that for `POST`, so the API does: sending the same details again changes nothing. The exceptions create something new each time: a draft of new settings, a webhook, a secret, a test message and a training run that starts after the last one ended.
- An id inside an address is percent-encoded, so a `/` in a bank's own id cannot change the address.

An error has the type `application/problem+json`:

```json
{
  "type": "https://errors.example.com/same-id-other-details",
  "title": "The same id was used with other details",
  "status": 409,
  "detail": "TXN-1001 was sent before with another amount"
}
```

A program reads `type`, and a person reads `title` and `detail`. The real address in `type` is chosen when the API is built.

## To decide

- The requests for customers, reports of fraud and the watchlist.
- The addresses for going back to an older version of the settings, bringing back one old setting, and returning to our defaults. The engine can do all three already.
