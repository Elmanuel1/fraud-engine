# fraudsim

Generates synthetic bank data with known fraud in it, for testing fraud rules. No real people, accounts or BVNs.
Needs Python 3.10 or later and nothing else.

```bash
python3 -m fraudsim --out data
```

Options: `--customers`, `--days`, `--seed`, `--rings`, `--takeovers`, `--scams`, `--inflows`, `--graduates`, `--rules-2026`, `--start`.
`--graduates 0.3` makes 3 in 10 student accounts opened over a year ago belong to someone who finished studying and never upgraded.
`--rules-2026` applies the July 2026 rules for instant payments and the fraud that works around them (see below).
The same options and seed always give the same files.

## Files

Give your fraud engine these. Amounts are in kobo.

- `customers.csv`: customer, account, segment, city, opening date, balance, birth date (blank when the bank does not
  know it) and a made-up BVN. Accounts with the same BVN have the same owner
- `events.csv`: logins, new devices, password resets, new beneficiaries, and with `--rules-2026` SIM swaps and raised limits
- `transactions.csv`: every payment, including declined ones
- `fraud_reports.csv`: payments customers reported as fraud, and when. About one in six is a mistake
- `watchlist.csv` (only with `--watchlist 0.3`): accounts whose owner is on the national fraud watchlist, and from when. The
  number is the share of mules listed by other banks. Mules reported here are listed after 3 to 30 days, half of the time

Keep these away from the engine and use them only to score it:

- `answers/fraud_transactions.csv`: each fraudulent payment, its incident, pattern and role
- `answers/mule_accounts.csv`: each mule account and its ring

`reported_at` is blank when the victim never reported. A real bank would only know about the reported ones.
It can fall after the last day of the data.

## Fraud patterns

- `ACCOUNT_TAKEOVER`: new phone, new beneficiary, account emptied. A quarter use USSD, so no new phone shows.
- `SCAM_PAYMENT`: the real customer, on their own phone, pays a fraudster.
- `MULE_NETWORK`: victims at other banks pay a mule here.

Mules use new accounts, accounts they already use, or dormant ones they sold.
Money from all three passes through mule rings (`MULE_FORWARD`) and leaves as transfers or cash.

## The July 2026 rules (`--rules-2026`)

A new phone or a new account can send at most ₦20,000 in its first 24 hours, and the app works on one phone at a time.
Thieves work around this in three ways: they use the victim's own stolen phone, register a new phone and wait a day, or
swap the SIM and pay by USSD. Some raise the transfer limit or take a loan first. Half of the rings hold several accounts
under one BVN, and every ring opens a new company account that receives millions, half of them with a child's identity.

Honest customers also replace SIMs, raise limits, borrow, hold several accounts and open busy new companies.

## Genuine customers who look suspicious

Phone upgrades followed by a large payment, rent and school fees to new beneficiaries, families sharing a phone,
traders who collect from many people and cash out the same day, and people who return to a dormant account.

## Limits

The amounts, rates and fraud shares are assumptions, not Nigerian statistics. Fraud is far more common here than at
a real bank, so there is enough to test. Results on this data show that an engine works, not how much real fraud
it would catch. There are no account tier limits, fees or reversals, and loans exist only with `--rules-2026`
and are never repaid. How often each kind of 2026 fraud happens is a guess.

## Tests

```bash
python3 -m unittest tests.test_bank tests.test_simulator tests.test_rules_2026
```

# fraudengine

Scores each payment before it leaves the bank and returns ALLOW, VERIFY, HOLD or BLOCK with reasons.
Uses LadybugDB, an embedded graph database, so there is no server to run.

```bash
uv venv --python 3.12 .venv && uv pip install --python .venv/bin/python -r requirements.txt
.venv/bin/python -m fraudengine --data data
```

The rules and the graph always run together.

- `graph.py`: all graph database code. Accounts link to phones (`USED`) and to owners by BVN (`HELD_BY`).
  `PASSED_TO` marks money that arrived and mostly left within three hours. Other payments are not in the graph. An account's behaviour is judged on its last
  50 payments, and each kind of link returns its five most suspicious accounts.
- `defaults.toml`: every setting, with our recommended value. `settings.py` loads it, adds your changes and checks them
- `environment.py`: what depends on where the engine runs
- `rulebook.py`: registers the rules and asks those that are switched on
- `rules.py`: the rules that hold in any country. `nigeria.py`: signs from how fraud works in Nigeria
- `fraud_types.py`: the separate takeover, scam and mule scores
- `customers.py`: what is remembered about each customer as a sender and as a receiver
- `cases.py`: accounts being watched, the review queue, and investigators' verdicts
- `engine.py`: the decision. Every payment is checked against the live graph
- `history.py`, `trails.py`, `chains.py`, `learning.py`, `model.py`: the optional learned model
- `train.py`: trains that model from the facts the Go engine works out
- `replay.py`: plays the files in time order, with every time in UTC. A decision never uses anything that happened later
- `score.py`: the only file that reads the answers

## Settings

Write only what you want to change in your own TOML file. Everything else keeps the value in `defaults.toml`.

```toml
[decisions]
hold_at = 65

[rules.sim_swap]
points = 25
within_hours = 48

[rules.loan_sent_out]
enabled = false
```

```bash
.venv/bin/python -m fraudengine --data data --settings bank.toml
```

- The engine refuses to start on a misspelled name, a wrong type, a value outside its safe range, or values that make no
  sense together, and it names the setting.
- It warns when one rule alone can stop a payment.
- Every decision carries the version of the settings that made it (`Decision.settings`). The same values always give the
  same version.
- `[decisions]`, `[learned_model]` and `[second_opinion]` can change at any time. Everything else also changes what the
  learned model reads. The model remembers the values it learned with, and the engine warns when they differ. Train the
  model again after such a change. The engine refuses to decide only when the change renames a fact that the model reads,
  as another `payment_pattern.days` does.
- `[country]` holds the currency, the time zone, the adult age and the new-phone cap. The learned model reads the hour of day
  on the customer's clock, which is what the time zone is for. Rules in `nigeria.py` can be switched off.
- Switching off `rules.reported` only removes its points. A fraud report still puts an account on watch and marks its links.
- Switching off `rules.watchlist` ignores the list completely.

These come from environment variables. An empty variable counts as missing.

| Variable | Default |
|---|---|
| `FRAUD_SETTINGS_FILE` | none: our defaults |
| `FRAUD_MODEL_FILE` | none: rules only |
| `OPENROUTER_API_KEY` | none: needed only for second opinions |
| `FRAUD_OPINION_URL`, `FRAUD_OPINION_MODEL` | OpenRouter, Jev |
| `FRAUD_OPINION_TIMEOUT`, `FRAUD_OPINION_PAUSE` | 30 and 1 seconds |
| `FRAUD_OPINION_RETRIES` | 4 |

To add a rule, write a function with `@rule(group, name)` and give it a section in `defaults.toml`. The engine does not
change:

```python
@rule("amount", "round_amount", at_least="smallest_payment_amount")
def round_amount(payment, sender, own):
    if payment["amount"] % (own.multiple_of * own.country.small_units) == 0:
        return own.points, "round amount"
```

The numbers below are the defaults.

## Scores

Each payment gets a separate score for each kind of fraud. The highest one decides, and its name is given with the reasons.

- **Takeover:** needs a sign about the phone or who controls the account. The payment's own signs and the receiver's record add to it.
- **Scam:** the payment is unusual for the customer, or the receiver looks suspicious.
- **Mule:** needs a sign about the sender's own record. An amount above the usual does not count here.

Two accounts share a phone when the bank's app reports the same phone ID for both. USSD payments carry no phone ID.
Sharing alone never stops a payment: families do it too.

An account with one kind of warning sign is watched automatically. A second kind puts it in the
review queue for a person, most money first. Neither stops a payment.

The watch lasts a day from the latest sign. Any new sign starts the day again, also for the signs before it.

- **Ring:** at least two other suspicious accounts, tied by at least two kinds of link (phone, owner, fast
  money, same destination). A ring never adds to a payment's score.
- **Incoming money:** somebody new pays ₦20,000 or more into an account that is under 60 days old and shares a phone, or
  that has had no payments for 30 days. The money still arrives. While the account is watched, its
  outgoing payments score 25 points higher.
- **Risky payer:** another customer sent it a payment of ₦10,000 or more that was unusual for them (50 points or more
  from the sender's behaviour alone). While it is watched, its outgoing payments score 25 points higher.
- **Large new account:** ₦1 million or more from somebody new within a week of opening. This is the same kind of sign as
  a new account on a shared phone, so the two together are still one.
- **Child owner:** a business account whose owner is under 18 receives ₦20,000 or more from somebody new.
- **Fraud report:** the account that received the reported payment.
- **Watchlist:** the owner is on the national fraud watchlist. This is strong evidence, like a report.

Two facts are true of many honest people, so they are remembered but do nothing alone. They count as a second kind of sign
only once the account has strong evidence against it: a fraud report, a ring, or a child owner.

- **Many accounts:** the owner holds four or more accounts here.
- **Outgrown student account:** the owner is over 25, or, with no birth date, the account is over six years old.

Large new account and child owner also add 25 points to outgoing payments for the next day.

A payment of ₦10,000 or more also scores points when somebody else may control the customer's phone:

| Sign | Points |
|---|---|
| SIM swapped in the last three days | 20 |
| Transfer limit raised in the last day | 15 |
| Over a quarter of the balance, one to three days after a new phone was added | 15 |
| Sends half or more of a loan taken in the last day | 5 |

People really do swap SIMs and raise limits, so one of these signs can make the bank ask for proof (VERIFY) but cannot turn
an ordinary payment into a stopped one. Two of them can, and so can one when the graph ties the payment to a suspicious
account.

An account on the national fraud watchlist scores 55, and counts as reported wherever the graph looks for reported
accounts. This works for accounts at other banks too. Without a `watchlist.csv`, nothing changes.

An account with the same owner as a reported account scores 30. None of these stops a payment alone: 60 points do.

`cases.close(account, "mule")` or `cases.close(account, "honest")` records what the investigator found. An account marked
honest is raised again only by new evidence.

When a customer reports a takeover, their link to the thief's phone is removed, so victims are not treated as part of
the ring. An account that is itself under suspicion cannot clear its links this way.

The graph and the last 50 payments are held in memory, so they are lost when the program stops.

The replay is shadow mode. It records what the engine would have done and stops nothing, so later stolen money that a
real block would have prevented still appears.

```bash
.venv/bin/python -m unittest tests.test_cases tests.test_chains tests.test_engine tests.test_fraud_types tests.test_learning tests.test_model tests.test_nigeria tests.test_opinion tests.test_replay tests.test_settings tests.test_trails tests.test_train tests.test_watchlist
```

## Learned model (off by default)

A random forest learns from banks whose fraud is already known, then checks each decision. It reads the points the rules
gave, recent payment counts, and the time since events such as a SIM swap. It does not read the customer's type.

For both the sender and the receiver of every payment, it also reads:

- **The money trail:** how much of the account's money in the last 14 days went to, or came from, flagged accounts, up to
  three steps away. Each further step counts half as much. A reported account counts fully, one in the review queue 70%
  and a watched one 30%.
- **The payment pattern over three days:** new payers, payers sending far more than usual, how fast money leaves, payments
  out of similar size, and how many places the money went.
- **The money chain:** how many times the money has moved on. Ada pays Bola: 1. Bola passes it to Chidi: 2. A payment passes
  money on when it leaves within 72 hours and is 50% to 105% of what arrived. `[money_chain]` holds these limits.

The counts, the trail and the pattern look at the latest 1,000 payments in each direction of an account.

- At 55% or more, it stops a payment the rules would let through.
- Below 40%, a payment the rules would hold is asked for proof instead.
- Below 40%, a payment the rules would refuse is held for a person. If the sender or receiver already waits for a person's
  review, it is asked for proof instead, and that person sees it in the review (`Case.to_check`).
- Between those two, the rules decide.
- From 15% up, a payment that is not stopped carries a warning (`Decision.warn`). The bank should ask the customer whether
  somebody told them to send the money, and let them go ahead only after they confirm.

The model's percentage is added to the reasons whenever it changes a decision.

It never changes which accounts are watched or reviewed.

```bash
(cd engine-go && build/trainingfacts ../bank1 && build/trainingfacts ../bank2)  # writes facts.jsonl into each folder
.venv/bin/python -m fraudengine.train --data bank1 bank2 --out model.json  # each folder needs its answers
.venv/bin/python -m fraudengine --data data --model model.json
```

The Go engine works out the facts the model learns from, with the code that decides. The
[engine's README](engine-go/README.md#train-the-learned-model) says how to build and run `trainingfacts`. `train.py` takes
the labels from the answers and chooses which payments to learn from: every fraud, and a sample of the honest ones. It
stops when a facts file was made with other settings or from other files, and names them.

Training options: `--honest-per-bank`, `--trees`, `--smallest-leaf`, `--at-once` and `--settings`.

Judge a model only on banks it did not learn from. The file is plain JSON, and the engine refuses to start on a broken one.

## Second opinion on watched accounts (off by default)

One day after an account's first warning sign, if it is still only watched and has passed money on within three hours of
it arriving, a model (Jev, through OpenRouter) is asked small questions about it. If the model also points to a mule, the
account goes to a person early. Otherwise it stays watched. The rule that uses the answers is in `opinion.py`. This never
changes a payment's score, and if the model cannot be reached the account stays watched.

```bash
.venv/bin/python -m fraudengine --data data --second-opinion   # needs OPENROUTER_API_KEY
.venv/bin/python -m fraudengine.trial --data data              # compares the plain rule, the model and both
```

Use simulated data only: the model is hosted outside Nigeria. No account number, name or phone ID is sent.
