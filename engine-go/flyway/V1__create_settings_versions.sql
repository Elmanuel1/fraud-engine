-- Every set of settings a bank has written. The live one is in use; with none live, our defaults are.
CREATE TABLE settings_versions (
  id          bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  status      text        NOT NULL CHECK (status IN ('DRAFT', 'LIVE', 'REPLACED', 'REJECTED')),
  based_on    bigint      REFERENCES settings_versions (id), -- empty: our defaults
  settings    jsonb       NOT NULL,                          -- every setting, not only the changed ones
  fingerprint text        NOT NULL,                          -- the same settings always have the same one
  source      text        NOT NULL CHECK (source IN ('CHANGE', 'RESET', 'ROLLBACK')),
  note        text        NOT NULL,
  written_by  text        NOT NULL,
  written_at  timestamptz NOT NULL,
  decided_by  text,
  decided_at  timestamptz,
  CHECK ((status = 'DRAFT') = (decided_by IS NULL)),
  CHECK ((decided_by IS NULL) = (decided_at IS NULL)),
  CHECK (source = 'ROLLBACK' OR decided_by <> written_by)    -- a rollback was approved the first time
);

CREATE UNIQUE INDEX one_live_version ON settings_versions (status) WHERE status = 'LIVE';
