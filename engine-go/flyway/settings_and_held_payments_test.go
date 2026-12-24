package flyway

import "testing"

// decidedOn is a live version, a draft based on it, and a payment that waits for a person.
var decidedOn = []string{
	`INSERT INTO settings_versions (status, settings, fingerprint, source, note, written_by, written_at, decided_by, decided_at)
	 VALUES ('LIVE', '{}', '1111111111111111', 'CHANGE', 'less fraud', 'ada', now(), 'bola', now())`,
	`INSERT INTO settings_versions (status, based_on, settings, fingerprint, source, note, written_by, written_at)
	 VALUES ('DRAFT', 1, '{}', '2222222222222222', 'CHANGE', 'less fraud', 'ada', now())`,
	`INSERT INTO paused_payments (payment_id, account_id, score, reasons, fingerprint, paused_at, expires_at, status)
	 VALUES ('p1', 'ada', 75, '["SIM was swapped"]', '1111111111111111', now(), now() + interval '24 hours', 'WAITING')`,
}

func waitForDecisions(t *testing.T) {
	t.Helper()
	if _, err := db.Migrator.Exec(t.Context(), `TRUNCATE settings_versions, paused_payments RESTART IDENTITY`); err != nil {
		t.Fatal(err)
	}
	for _, row := range decidedOn {
		allowed(t, row)
	}
}

func TestTheEngineOnlyDecidesOnSettingsAndHeldPayments(t *testing.T) {
	waitForDecisions(t)
	for _, statement := range []string{
		`DELETE FROM settings_versions`,
		`TRUNCATE settings_versions`,
		`UPDATE settings_versions SET settings = '{}'`,
		`UPDATE settings_versions SET written_by = 'eve'`,
		`DROP TABLE settings_versions`,
		`ALTER TABLE settings_versions ADD COLUMN extra text`,
		`DROP INDEX one_live_version`,
		`DELETE FROM paused_payments`,
		`TRUNCATE paused_payments`,
		`UPDATE paused_payments SET expires_at = now()`,
		`UPDATE paused_payments SET score = 0`,
		`DROP TABLE paused_payments`,
		`ALTER TABLE paused_payments ADD COLUMN extra text`,
		`CREATE TABLE other (id bigint)`,
		`CREATE SCHEMA other`,
		`CREATE ROLE other`,
		`SELECT * FROM flyway_schema_history`,
	} {
		refused(t, refusedRight, statement)
	}
}

// The database refuses these even when the engine's own checks are skipped.
func TestAWrongDecisionIsRefused(t *testing.T) {
	waitForDecisions(t)
	refused(t, refusedTwice, `UPDATE settings_versions SET status = 'LIVE', decided_by = 'bola', decided_at = now() WHERE id = 2`)
	for _, statement := range []string{
		`UPDATE settings_versions SET status = 'REJECTED', decided_by = 'ada', decided_at = now() WHERE id = 2`,
		`UPDATE settings_versions SET status = 'REJECTED' WHERE id = 2`,
		`UPDATE settings_versions SET status = 'OTHER', decided_by = 'bola', decided_at = now() WHERE id = 2`,
		`UPDATE settings_versions SET status = 'REJECTED', decided_by = 'bola' WHERE id = 2`,
		`UPDATE paused_payments SET status = 'RELEASED', decided_at = now()`,
		`UPDATE paused_payments SET status = 'RELEASED', decided_at = now(), decided_by = 'bola'`,
		`UPDATE paused_payments SET status = 'CANCELLED', decided_at = now(), decided_by = 'bola', note = 'x'`,
		`UPDATE paused_payments SET status = 'CANCELLED'`,
		`UPDATE paused_payments SET status = 'OTHER', decided_at = now()`,
	} {
		refused(t, refusedValue, statement)
	}
}
