# Decisions: the learned model and the engine's memory in Go

Step 5 of the fraud engine. The plan is in [plan.md](plan.md), the facts behind it in [dependencies.md](dependencies.md), and what must hold in [requirements.md](requirements.md).

## Terms

- **Fact**: one number the model reads about a payment, such as "times paid this receiver". There are 70, three of them about chains.
- **Model**: 150 decision trees trained in Python. It answers how likely a payment is to be fraud, from 0% to 100%.
- **Sign**: one reason to watch an account, such as "received a payment reported as fraud".
- **Review**: a person's look at one account.
- **Graph**: the database of connections between accounts, phones and owners.
- **Chain length**: how many times money has moved on, counting this payment. Ada pays Bola (1), Bola passes it to Chidi (2).

## Decided by the user

| # | Decision | Their words (2026-12-23) |
|---|---|---|
| U1 | Go works out the facts and writes them to a file. Python only trains on them. | "Go from the start" |
| U2 | What the engine remembers about the bank is in the database. | "it should not be held in memory" |
| U3 | Migrations run as a separate step under a separate database user. The service's user cannot change or delete tables. | "Flyway will run as its own step under a separate database user, and the service's user gets only read access plus adding versions and changing status and decider will get only read and write to the table nt the schema or dropping or deleting." |
| U4 | The graph database is an external managed service. Its restarts, storage and monitoring are outside this plan. | "Forget graphs would be an external service managed" |
| U5 | The graph is always present. | "both has to go together. dont provide option of no graph" |
| U6 | Everything except training is in Go. | "exspecially written in go except the ml part" |
| U7 | Building starts only after the user approves the plan. | "Don't just write code. I need to know your plans first." |
| U8 | The graph holds shared phones, shared owners and money passed on quickly. Every payment stays in PostgreSQL, with its chain length. | "Update the plan", in answer to this proposal |
| U9 | The six tables in [plan.md](plan.md#the-six-tables) and the engine's rights on them: read and add in all six, correct a customer's type and birth date, and fill in the answer to a review. No right to delete. | "Approve them" |
| U10 | The engine is one service with its own database, deployed apart from the apps. Two groups use it: the bank's systems and the staff. Customers reach it only through their bank (U34). | "It's three set of people. The bank's payment system is one. The staff is another one.", then "it's the bank api too not customer api" (2026-12-26) |
| U11 | The engine supports a challenge as an answer, chosen by the kind of fraud. See [Challenges](#challenges). | "let's also support challenge", then "Yes, like this" to the table below |
| U12 | The API that receives a request is a separate part from the engine. | "the API path that receives the request should be different from the engine" |
| U13 | The Bank API has a fast path for one payment and a separate path for batches. | "Yes, two paths" |
| U14 | Every time in the APIs is in UTC. Local time is used only to show it, and for the hour of day the model reads (C12). | "Can we standardize to UTC?" |
| U15 | Fixed values in the APIs are in small letters, such as `cash_out`, not capitals. | "I don't even like the concept of this capital as enums" |
| U16 | The engine tells the bank about later decisions through webhooks. The bank registers each address, and a second person approves it before it is used. | "So we need the webhook or something, a webhook registration", "Yes, two people" |
| U17 | The bank can look up the decision on one payment, so the engine will save every decision, in `payment_checks` (U20). | "Yes, add it" |
| U18 | The engine's folders and names say what role the code has: `controller`, `service`, `repository`, `logic` and `model`. There are six services, and checking a payment is separate from recording one. See [The folders](plan.md#the-folders). | "I don't even know which classes are repositories", "logic and types are different things", "decision service and payment are not the same thing", then "yes" to the six services |
| U18 | A signal that cannot be found is `null`, which means "not known". It is neither good nor bad. | "Can you support null for anyone that we cannot find the this thing, the signals?" |
| U19 | A safety limit keeps a wrong setting from stopping most payments, and new settings can be tried on past payments before approval. For some settings the trial is required (U33). Both are Monzo's ideas: it [limits actions](https://monzo.com/blog/build-a-reactive-fraud-prevention-platform) and tests controls on past data. | "Yes, add both" |
| U20 | The [training module](training.md): it runs about every 3 days or when somebody asks. Three new tables, `payment_checks`, `fact_lists` and `training_runs`, and a database user for the trainer. Each task still needs a go-ahead. | "Approve the plan" (2026-12-25) |
| U21 | A new model runs side by side with the current one on live payments before it goes live, instead of deciding on a small share of them. | "side by side" (2026-12-25) |
| U22 | Every decision by a person is sent to an address that ends in `/decisions`: on a trained model, a paused payment, a draft of settings and a webhook. Each is a `POST`, as `/reviews/{account_id}/verdicts` is. | "/decisions" and "Rename them too" (2026-12-25) |
| U23 | The training module is part of this engine, with one separate installation for each bank. It is not one system for many banks, and it does not work with another company's engine. | "This engine first" (2026-12-25) |
| U24 | Every report of a payment that went through is saved, withdrawals too, in a small table `fraud_reports`. | "Keep every report" (2026-12-25) |
| U25 | Staff can change in the staff app how often training runs and how long side by side lasts. | "this should be configurable by a staff in a ui" (2026-12-25) |
| U26 | Each saved refusal says whether a person was about to look at one of the accounts: the column `in_review` of `payment_checks`. | "Save the yes/no" (2026-12-25) |
| U27 | The page of a run shows the comparison for each group, and marks one that got clearly worse. The mark stops nothing. | "Show each group" (2026-12-25) |
| U28 | There are scheduled and manual runs. A run needs no approval; only the schedule does. No approval process is built for training. One can be added later. | "We have scheduled runs or manual runs", "The only approval is to create the schedule", "I don't want us to build approval process around it. We can layer approval some library or something later" (2026-12-25) |
| U29 | Each bank chooses how a better model goes live: a person presses a button, or it starts by itself. | "You have to provide the two options to users. Look, these are company level decisions" (2026-12-25) |
| U30 | The choices about training are shown when a bank first sets up the engine, with starting values filled in. The bank can skip them and set them later. | "when you set up for the first time, right, it shows you ways to configure your applications", "You can set it later" (2026-12-25) |
| U31 | Training is one foundation for any kind of model, also one trained on GPUs. The process is the same, and each use plugs in its own work. Fraud is the first use. | "I want the components in a way that I can reuse. If I don't want to do fraud, for example, I can reuse it to do something else", "I need them to have the same foundation because the process is the same, but you can then extend it based on what you want" (2026-12-25) |
| U32 | Each part can be extended, deployed and scaled on its own. | "Make sure that each part is extensible and deployable, scalable" (2026-12-25) |
| U33 | The database holds the settings, and the engine keeps a copy in memory. A change that affects the model or how good its decisions are goes live only after it was tested in a run. | "hold only settings and the model in memory", "settings that affect the model generation or quality only get promoted after tested in a run" (2026-12-25) |
| U34 | One Bank API takes every call from the bank's systems, also the challenges. It answers yes, no or challenge. For a fourth answer, wait, see C29. | "it's the bank api too not customer api", "Yes, no and challenge" (2026-12-26) |
| U35 | The webhook sender is a program of its own. | "Webhooks has to be a seperate component since it sends outside" (2026-12-26) |
| U36 | Each job runs on its own, so it never takes processor or memory from live payments. | "Jobs should be standalone so not to contend with resources" (2026-12-26) |
| U37 | A trial is the engine running settings that are not in use yet, on a snapshot of the bank's data. | "Settings trial is basically engine with an unprompted version", "Memory is a snapshot" (2026-12-26) |
| U38 | A draft that needs a trial also runs beside live payments, without deciding, before a second person approves it. | "Yes" to this proposal (2026-12-26) |

## Who calls the engine

| Caller | What it does |
|---|---|
| The bank's payment system | Asks about a payment before the money leaves, and says when it went through |
| The staff app's server | Reads warning signs, answers reviews, decides on paused payments, changes and approves settings |
| The servers behind the bank's customer apps: mobile, web or another | Shows the challenge, sends the answer back, and reports events such as a password reset |

The first and the third use the Bank API, and the staff app's server uses the Staff API, both described in [services.md](services.md). A phone or a browser never calls them itself. Each caller can use only its own calls. The servers of the apps keep what their screens need, such as names and notes, in their own databases, and match it by payment id.

## Challenges

| Suspected | Challenge |
|---|---|
| Somebody else uses the account (`TAKEOVER`) | Proof: a face check or the bank's token. A thief would lie to a question |
| The customer is being tricked (`SCAM`) | Questions: is somebody on the phone telling you to send this, did somebody say your money is not safe, have you met the person you are paying |
| The sender moves stolen money (`MULE`) | None. Staff look at it |

- An answer that points to a trick pauses the payment and puts a warning sign on the receiver.
- Answers that point to no trick let a payment go when the doubt is small. A very suspicious one still pauses, because scammers coach people.
- Failed proof, or no answer: the payment does not go.
- The engine sends the name of the challenge. The customer app has the words, in the customer's language.
- Asking belongs in the customer app before the payment reaches the payment system, which then needs only "go" or "stop".

This is not built in tasks 1 to 8. It needs a design of its own, and the user approves any table, column or right first.

## Decided by Claude, open to veto

| # | Decision | Reason |
|---|---|---|
| C1 | PostgreSQL holds what happened; the graph holds connections only. | Report counts and latest payments are lists and sums, which PostgreSQL answers by index. One owner for each fact. |
| C2 | Rows are added once and not edited, except a customer's type and birth date and the answer to a review. | A call repeated after a lost connection then changes nothing. Without this, a payment sent twice would count twice, and two calls for one report score 55 points instead of 35. |
| C3 | Totals, report counts and money received are worked out from rows, not stored. | A stored copy can disagree with its source. All-time totals took 0.42 ms at the 99th percentile. Store them only if one account's total takes over 50 ms. |
| C4 | Four results are stored with a payment: passed on, new payer, times the payer's usual amount, and chain length. | Each is fixed when the payment is made. Working them out later would read the whole history of every account on the money trail. |
| C5 | Nothing is deleted for now. | Nigerian law asks for at least five years of transaction records (see "Keeping records"). Deleting would also need a right the user has not given. |
| C6 | The model is a plain JSON file, not a pickle. | Opening a pickle can run code, and Go cannot read one. ONNX needs C libraries in Go. |
| C7 | The engine does not start with a missing or broken model file, or one that needs a fact the engine cannot make. With no `FRAUD_MODEL_FILE`, it uses the rules alone, as Python does. | A silent fall back to rules would hide that the model is off. |
| C8 | A settings change that takes away a fact the model reads is not applied. The engine keeps the earlier settings and logs an `ERROR`. Other changes the model has not learned with log a `WARN`: train again. | A person must act on the first; the second still works. |
| C9 | When the database cannot be reached, the engine gives an error instead of a decision, and the payment must not go. | Without the database the engine does not know that Bola was reported this morning, and would let Ada's payment to Bola go. The settings in memory do not help with that. The same rule holds for the graph today. |
| C10 | Closing a review needs a name and a reason, as for paused payments. | The answer decides what happens to an account, so it must say who gave it. |
| C11 | An account can be added to by one server at a time, with a database lock held until the transaction ends. | Two payments to Bola on two servers could each miss the other's sign. |
| C12 | Two new settings: `payment_history.most_payments = 1_000` for each direction, and `country.time_zone = "Africa/Lagos"`. | The first bounds the reads for a busy account. The second gives the hour of day the model learned from. |
| C13 | The BVN goes only to the graph, as today. | One copy of the most sensitive number is enough. |
| C14 | Logins are not saved, except the first use of each phone. | The model needs only the first use. The simulated bank has 95,114 logins and 2,376 pairs of account and phone. |
| C15 | Python's engine stays as the reference to compare with, and reads the same JSON model. | It is what proves Go right. |
| C16 | For the practice banks, choosing which payments to train on, and their labels, stay in `train.py`. For a bank's own payments, the trainer does both in Go (TR15 in [training.md](training.md#decided-by-claude-open-to-veto)). | U1: Python trains. |
| C17 | The graph has no connection for an ordinary payment. | No query reads one, and `payments` answers who paid whom. On the simulated bank, 2,955 of 301,646 payments pass money on, so the graph gets about 1 payment in 100. |
| C18 | Four new settings under `money_chain`: `within_hours = 72`, `least_percent = 50`, `most_percent = 105`, `most_payments = 200`. The model reads three facts from the chain. | These are the values tested. See [the measurements](dependencies.md#do-chains-loops-and-groups-catch-more-fraud). |
| C19 | Two APIs, one for the bank's systems and one for the staff, in front of one private engine. | A fault in the staff's part then never stops a payment. |
| C20 | Each payment takes one version of the settings and the model at its beginning and keeps it to its end. A version never changes; a new one replaces it. | Otherwise a payment can be scored with one version and held with another. Changing models while running needs the same. |
| C21 | A payment waits two seconds at most to learn which settings are live and to have them loaded. Then it goes on with the earlier ones. An older version never replaces a newer one. | Approved settings count from the next payment. Loading takes a few milliseconds and happens once for each change. |
| C22 | The graph used by tests and replays answers one question at a time. | More connections are not faster with its settings. The bank's own graph is another service. |
| C23 | An engine saves one payment at a time for each payer, and a payment waits for its turn without a database connection. | A company that pays 3,000 salaries could otherwise use up every connection and stop everybody's checks. |
| C24 | Two accounts are connected when the payer passed money on with a payment that was not reported and not made before the newest report between them. Whoever changes the graph asks the database again afterwards. | A payment and a report can cross, and the later write would tie the victim to the fraudster again. One rule for payments, reports and repeats gives the same end in every order. A suspect is the exception: a report never cuts its connections. |
| C25 | The proof plays several copies of a recorded bank through one engine at the same time. | The right answers are known, and the copies save and check payments at once, as a bank does. |
| C26 | For U33, a draft that changes what the model reads, how sure it must be or which score stops a payment is tested in a [trial](services.md#the-trial-of-new-settings). Settings about training are tested by the training run that uses them. | A trial shows what the draft does with the model in use, and that is what would go live. |
| C27 | Three cases need no trial, or a smaller one. Going back to an earlier version, by one person. Going back to our defaults, approved by a second person. And a new bank's replay covers only the payments it has. A bank that has never asked about a payment has nothing to replay and nothing live, so its trial ends at once. | A bad change must be undone at once. The earlier version was in use before, and we replay the recorded banks with our defaults before a release, though not with a model the bank trained later. A new bank must be able to set itself up on the first day. |
| C28 | Each of the bank's systems has a proof of its own and may make only the calls the bank gives it. | One API serves them all, so the limit is on the caller. A thief with the key of the payment system can then not answer the challenge of a payment. |
| C29 | `hold` stays beside yes, no and challenge. | When somebody on the phone tricks Ada, she passes the challenge herself. A person at the bank can still stop the payment. |
| C30 | A trial's snapshot holds what happened, and the trial works out the signs and connections again. | The settings in use made the signs that are saved. A copy of them would test a mix of two versions. Reports and watchlist entries are the exception: they come from the bank, and some are saved only as signs. |
| C31 | A trial runs beside live payments for 3 days, and reads each day an hour after it ends. | A week is what [Sardine](dependencies.md#practice-documents) asks for and what a new model gets, and Checkout.com starts at 24 hours. A change of settings comes more often than a model, the replay has already shown it on a month, and one person can go back at once. Reading later cannot slow a payment. |
| C32 | Every program and every set of the engine has a database user of its own, with only the rights its work needs. The webhook sender reads the addresses, their secrets and the waiting messages. On a message it saves each try, the time of the next one, and whether it was sent or failed. It turns a webhook that a second person approved to `active` after its test message arrived. It reads no settings: how long to try is saved with each message. The timer sees and refuses paused payments, reads the settings in use for how long to try a message, and adds the message. The trial only reads, and saves its result. The exact rights go to the user with each task. | Least privilege. A mistake in a trial cannot reach live data, and a break-in at the program that calls outside finds no payments. |

## Industry practice

**Save the facts used when deciding, and train on those.** Google's Rules of Machine Learning, rule 29: "The best way to make sure that you train like you serve is to save the set of features used at serving time, and then pipe those features to a log to use them at training time." Rule 32 says to re-use code between training and serving. U1 follows both. Step 5 departs from it in one way: Go writes the facts while it replays a bank's past payments, with the same code as the decision, because there is no running service yet. The [training module](training.md) saves them during live decisions.

**Let a model's score work with the rules.** Stripe Radar uses its risk level as a condition in rules that block, review or allow. Our three percentages (15, 40 and 55) do the same.

**Test new settings on the past, then beside live payments.** Lithic replays a rule against months of transactions and says this "doesn't replace shadow mode". Sardine tests a rule on the past, also inside the rule engine itself, and then keeps it beside live payments for at least a week. Checkout.com asks for a test beside live payments before a change. The trial follows this order, with fewer days (C31).

**Keep an add-only record and work out the current state from it.** This is the event sourcing pattern. We use it only for signs and payments. Reviews and paused payments are ordinary rows with a status.

**Choose what the graph holds by the questions asked of it.** Practice differs. Grab describes a graph of accounts and devices, and Neo4j's mule design puts every transaction in the graph. A study on Indian bank data read who pays whom straight from the bank's relational tables and found more mules than models without those connections. We keep payments in tables and the fraud connections in the graph. Sources are in [dependencies.md](dependencies.md#practice-documents).

## Keeping records

Summaries of section 8 of Nigeria's Money Laundering (Prevention and Prohibition) Act 2022 give at least five years for transaction records ([Mondaq](https://www.mondaq.com/article/1218416), [Signal](https://www.learnsignal.com/blog/nigeria-aml-obligations-accountants-money-laundering-act-2022-scuml-guide/), read through search on 2026-12-23). The Act's own text was not read. Read it before anyone plans to delete a record.

## Simpler options considered

| Option | Why not |
|---|---|
| Load everything into memory at start | U2 rules it out, and two servers would disagree. |
| Save a snapshot of memory now and then | Payments since the last snapshot are lost. |
| Put every payment in the graph and ask it | Sums and latest-of-each reads are what an index is for. In our test, loops added nothing clear, and chain length needs no graph. It would also tie the model to a service not chosen yet. |
| One table of events for everything | Every read would sort through every kind, and a payment has ten fields a login does not. |
| Separate tables for reports and the watchlist | They are signs already. Counting signs gives both. |
| Add columns to `paused_payments` instead of `doubted_payments` | A paused payment belongs to its sender. A doubted refusal belongs to the reviews of either account, and is not paused. |
| Run Python beside Go for the score | A second service to run, and a network call in every payment. |

## Outside this step

Discussed earlier and not part of step 5:

- The challenges above: sending their names, saving the answers and acting on them. Until then the customer app shows its own warning when `Decision.Warn` is set, and the customer can still send the money.
- A regular search for mules over the whole payment network, read from `payments`. It is the first test after this step.
- Running a new model beside the old one before switching. It is in [training.md](training.md#side-by-side).
- `on_call`: whether the customer is on a phone call while paying. It is the first new fact to test after task 8 (user, 2026-12-24: "ok"). The customer app measures it and sends yes, no or not known, because a website cannot tell. It never decides alone, and it stays only if tests show that it catches more fraud. Before building, read the iPhone and Android rules on call state. The API field and any column go to the user first.
- Training on the answers people give in reviews. The [training module](training.md#what-it-learns-from) does this.
- The second opinion, which stays in Python.
- The programs around the engine, planned in [services.md](services.md): the engine as a service, the two APIs, the webhook sender, and the timer that runs `ExpireEvery` for paused payments.
