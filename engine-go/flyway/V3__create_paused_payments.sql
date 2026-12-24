-- Payments that were stopped and wait for a person. When nobody decides in time, the payment is cancelled.
CREATE TABLE paused_payments (
  payment_id  text        PRIMARY KEY,
  account_id  text        NOT NULL,   -- who is sending
  score       int         NOT NULL,
  reasons     jsonb       NOT NULL,   -- why it was paused
  fingerprint text        NOT NULL,   -- the settings used
  paused_at   timestamptz NOT NULL,
  expires_at  timestamptz NOT NULL,
  status      text        NOT NULL CHECK (status IN ('WAITING', 'RELEASED', 'REFUSED', 'CANCELLED')),
  decided_by  text,                   -- empty when the time ran out
  decided_at  timestamptz,
  note        text,                   -- the person's reason
  CHECK (expires_at > paused_at),
  CHECK ((status = 'WAITING') = (decided_at IS NULL)),
  CHECK ((status IN ('RELEASED', 'REFUSED')) = (decided_by IS NOT NULL)),
  CHECK ((decided_by IS NULL) = (note IS NULL))
);

CREATE INDEX payments_waiting ON paused_payments (expires_at) WHERE status = 'WAITING';
