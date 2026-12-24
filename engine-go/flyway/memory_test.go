// Package flyway has the migrations. These tests check what they let the engine do, connected as the engine's own user.
package flyway

import (
	"errors"
	"slices"
	"testing"

	"fraudengine/internal/postgrestest"
)

var db postgrestest.Database

func TestMain(m *testing.M) { postgrestest.Main(m, ".", &db) }

const (
	refusedRight = "42501" // insufficient_privilege
	refusedTwice = "23505" // unique_violation
	refusedLink  = "23503" // foreign_key_violation
	refusedValue = "23514" // check_violation
)

// remembered is one row in each table: Chidi reported Bola, and Ada pays Bola.
var remembered = []string{
	`TRUNCATE customers, customer_events, payments, warning_signs, reviews, doubted_payments RESTART IDENTITY`,
	`INSERT INTO customers VALUES ('ada', '2025-01-01', 'student', NULL)`,
	`INSERT INTO customer_events (account_id, kind, happened_at, device_id) VALUES ('ada', 'PHONE_SEEN', '2026-12-23 09:00+01', 'phone1')`,
	`INSERT INTO payments (payment_id, paid_at, from_account, to_account, amount, kind, passed_on, new_payer, times_usual, chain_length)
	 VALUES ('txn7', '2026-12-23 10:00+01', 'ada', 'bola', 5000000, 'TRANSFER', false, true, 1, 1)`,
	`INSERT INTO warning_signs (account_id, kind, standing, reason, seen_at) VALUES ('bola', 'WATCHLIST', 'SIGN', 'is on the list', now())`,
	`INSERT INTO reviews (account_id, sent_at) VALUES ('bola', now())`,
	`INSERT INTO doubted_payments VALUES (1, 'txn8', now())`,
}

// remember clears the tables as the migrator, and adds the rows as the engine.
func remember(t *testing.T) {
	t.Helper()
	if _, err := db.Migrator.Exec(t.Context(), remembered[0]); err != nil {
		t.Fatal(err)
	}
	for _, row := range remembered[1:] {
		allowed(t, row)
	}
}

func allowed(t *testing.T, statement string) {
	t.Helper()
	if done, err := db.Engine.Exec(t.Context(), statement); err != nil || done.RowsAffected() != 1 {
		t.Errorf("%s\nchanged %d rows: %v", statement, done.RowsAffected(), err)
	}
}

func refused(t *testing.T, why, statement string) {
	t.Helper()
	_, err := db.Engine.Exec(t.Context(), statement)
	var refusal interface{ SQLState() string }
	if !errors.As(err, &refusal) || refusal.SQLState() != why {
		t.Errorf("%s\ngot %v, want %s", statement, err, why)
	}
}

func TestTheEngineReadsAndAddsAndCorrectsWhatWasAgreed(t *testing.T) {
	remember(t)
	for _, statement := range []string{
		`SELECT * FROM customers`, `SELECT * FROM customer_events`, `SELECT * FROM payments`,
		`SELECT * FROM warning_signs`, `SELECT * FROM reviews`, `SELECT * FROM doubted_payments`,
		`UPDATE customers SET customer_type = 'salaried', born_on = '2003-02-01'`,
		`UPDATE reviews SET verdict = 'HONEST', decided_by = 'ngozi', decided_at = now(), note = 'salary', last_sign_id = 1`,
	} {
		allowed(t, statement)
	}
}

func TestTheEngineCannotDeleteOrChangeATable(t *testing.T) {
	remember(t)
	for _, statement := range []string{
		`DELETE FROM customers`, `DELETE FROM customer_events`, `DELETE FROM payments`,
		`DELETE FROM warning_signs`, `DELETE FROM reviews`, `DELETE FROM doubted_payments`,
		`TRUNCATE customers`, `TRUNCATE customer_events`, `TRUNCATE payments`,
		`TRUNCATE warning_signs`, `TRUNCATE reviews`, `TRUNCATE doubted_payments`,
		`DROP TABLE customers`, `DROP TABLE customer_events`, `DROP TABLE payments`,
		`DROP TABLE warning_signs`, `DROP TABLE reviews`, `DROP TABLE doubted_payments`,
		`ALTER TABLE payments ADD COLUMN extra text`, `DROP INDEX payments_sent`, `CREATE TABLE extra (id int)`,
	} {
		refused(t, refusedRight, statement)
	}
}

// PostgreSQL's own list of rights, so a column added later cannot be left open by mistake.
func TestTheEngineCanUpdateOnlySevenColumns(t *testing.T) {
	want := []string{"customers.born_on", "customers.customer_type", "reviews.decided_at", "reviews.decided_by",
		"reviews.last_sign_id", "reviews.note", "reviews.verdict"}
	got := list(t, `SELECT table_name || '.' || column_name FROM information_schema.column_privileges
		WHERE grantee = 'engine' AND privilege_type = 'UPDATE' AND table_name NOT IN ('settings_versions', 'paused_payments')`)
	if !slices.Equal(got, want) {
		t.Errorf("got %v", got)
	}
	if got := list(t, `SELECT DISTINCT privilege_type FROM information_schema.table_privileges WHERE grantee = 'engine'`); !slices.Equal(got, []string{"INSERT", "SELECT"}) {
		t.Errorf("on whole tables: %v", got)
	}
}

func list(t *testing.T, query string) (names []string) {
	t.Helper()
	rows, err := db.Engine.Query(t.Context(), query)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			t.Fatal(err)
		}
		names = append(names, name)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	slices.Sort(names)
	return names
}

func TestTheSameThingIsSavedOnce(t *testing.T) {
	remember(t)
	for _, again := range remembered[1:] {
		refused(t, refusedTwice, again)
	}
	refused(t, refusedTwice, `INSERT INTO customer_events (account_id, kind, happened_at, device_id) VALUES ('ada', 'PHONE_SEEN', now(), 'phone1')`)
}

func TestTheTablesRefuseWhatMakesNoSense(t *testing.T) {
	remember(t)
	for _, statement := range []string{
		`UPDATE reviews SET verdict = 'HONEST', decided_at = now(), note = 'salary'`,
		`UPDATE reviews SET verdict = 'HONEST', decided_by = 'ngozi', decided_at = now()`,
		`UPDATE reviews SET verdict = 'HONEST', decided_by = 'ngozi', note = 'salary'`,
		`UPDATE reviews SET verdict = 'MAYBE', decided_by = 'ngozi', decided_at = now(), note = 'salary'`,
		`UPDATE reviews SET last_sign_id = 1`,
		`INSERT INTO reviews (account_id) VALUES ('chidi')`,
		`INSERT INTO warning_signs (account_id, kind, standing, reason, seen_at) VALUES ('bola', 'RING', 'OTHER', 'x', now())`,
		`INSERT INTO payments (payment_id, paid_at, from_account, to_account, amount, kind, passed_on, new_payer, times_usual, chain_length)
		 VALUES ('txn9', now(), 'ada', 'bola', -1, 'TRANSFER', false, false, 1, 1)`,
		`INSERT INTO payments (payment_id, paid_at, from_account, to_account, amount, kind, passed_on, new_payer, times_usual, chain_length)
		 VALUES ('txn9', now(), 'ada', 'bola', 100, 'TRANSFER', false, false, 1, 0)`,
	} {
		refused(t, refusedValue, statement)
	}
	refused(t, refusedLink, `INSERT INTO doubted_payments VALUES (99, 'txn8', now())`)
}

func TestAnAnsweredAccountCanBeReviewedAgain(t *testing.T) {
	remember(t)
	allowed(t, `UPDATE reviews SET verdict = 'HONEST', decided_by = 'ngozi', decided_at = now(), note = 'salary', last_sign_id = 1`)
	allowed(t, `INSERT INTO reviews (account_id, sent_at) VALUES ('bola', now())`)
}
