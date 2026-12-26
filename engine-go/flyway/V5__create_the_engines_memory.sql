-- What the engine remembers about the bank: its customers, what happened to them, their payments, and who is watched and why.
CREATE TABLE customers (
  account_id    text        PRIMARY KEY,
  opened_at     timestamptz NOT NULL,
  customer_type text        NOT NULL,
  born_on       date                      -- empty when the bank does not know it
);

CREATE TABLE customer_events (
  event_id    bigint      GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  account_id  text        NOT NULL,
  kind        text        NOT NULL,
  happened_at timestamptz NOT NULL,
  device_id   text,
  beneficiary text,
  UNIQUE NULLS NOT DISTINCT (account_id, kind, happened_at, device_id, beneficiary)
);
CREATE UNIQUE INDEX first_use_of_a_phone ON customer_events (account_id, device_id) WHERE kind = 'PHONE_SEEN';

CREATE TABLE payments (
  payment_id   text             PRIMARY KEY,
  arrival      bigint           GENERATED ALWAYS AS IDENTITY UNIQUE, -- orders payments made in the same second
  paid_at      timestamptz      NOT NULL,
  from_account text             NOT NULL,
  to_account   text             NOT NULL,
  amount       bigint           NOT NULL CHECK (amount >= 0),        -- in the small unit of the currency
  kind         text             NOT NULL,
  device_id    text,
  passed_on    boolean          NOT NULL,                            -- money that had just arrived
  new_payer    boolean          NOT NULL,                            -- the first payment between these two
  times_usual  double precision NOT NULL,                            -- compared with the payer's average before it
  chain_length integer          NOT NULL CHECK (chain_length >= 1)   -- 1, or one more than the longest payment it passes on
);
CREATE INDEX payments_sent     ON payments (from_account, paid_at, arrival) INCLUDE (amount, to_account, kind);
CREATE INDEX payments_received ON payments (to_account, paid_at, arrival) INCLUDE (amount, from_account, kind, chain_length);

CREATE TABLE warning_signs (
  sign_id    bigint      GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  account_id text        NOT NULL,
  kind       text        NOT NULL,
  standing   text        NOT NULL CHECK (standing IN ('SIGN', 'REMEMBERED', 'COUNTED')),
  reason     text        NOT NULL,
  seen_in    text,                         -- a payment or another account
  seen_at    timestamptz NOT NULL,
  UNIQUE NULLS NOT DISTINCT (account_id, kind, standing, seen_in)
);

CREATE TABLE reviews (
  review_id    bigint      GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  account_id   text        NOT NULL,
  sent_at      timestamptz,                -- empty when a person answered without being asked
  verdict      text        CHECK (verdict IN ('MULE', 'HONEST')),
  decided_by   text,
  decided_at   timestamptz,
  note         text,
  last_sign_id bigint      REFERENCES warning_signs (sign_id), -- the signs the answer covers
  CHECK (sent_at IS NOT NULL OR verdict IS NOT NULL),
  CHECK ((verdict IS NULL) = (decided_by IS NULL)),
  CHECK ((verdict IS NULL) = (decided_at IS NULL)),
  CHECK ((verdict IS NULL) = (note IS NULL)),
  CHECK (verdict IS NOT NULL OR last_sign_id IS NULL)
);
CREATE INDEX reviews_of_account ON reviews (account_id, review_id);
CREATE UNIQUE INDEX one_waiting_review ON reviews (account_id) WHERE verdict IS NULL;

CREATE TABLE doubted_payments (
  review_id  bigint      NOT NULL REFERENCES reviews (review_id),
  payment_id text        NOT NULL,         -- refused, so it is not in payments
  added_at   timestamptz NOT NULL,
  PRIMARY KEY (review_id, payment_id)
);
