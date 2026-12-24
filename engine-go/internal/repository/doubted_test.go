package repository

import (
	"reflect"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"fraudengine/internal/model"
)

func TestADoubtedPaymentIsShownInEveryWaitingReview(t *testing.T) {
	ctx, r := t.Context(), empty(t).Reviews
	for _, statement := range []string{
		`TRUNCATE warning_signs, reviews, doubted_payments RESTART IDENTITY`,
		`INSERT INTO warning_signs (account_id, kind, standing, reason, seen_in, seen_at) VALUES ('Chidi', 'REPORT', 'SIGN', 'r', '0', now())`,
		`INSERT INTO reviews (account_id, sent_at) VALUES ('Ada', now()), ('Bola', now())`,
		`INSERT INTO reviews (account_id, verdict, decided_by, decided_at, note, last_sign_id) VALUES ('Chidi', 'MULE', 'Ngozi', now(), 'n', 1)`,
	} {
		_, err := db.Migrator.Exec(ctx, statement)
		must(t, err)
	}
	for _, c := range []struct {
		id, from, to string
		after        time.Duration
		want         bool
	}{
		{"1", "Ada", "Bola", 2 * time.Hour, true},
		{"1", "Ada", "Bola", 2 * time.Hour, true}, // asked again
		{"2", "Chidi", "Ada", time.Hour, true},
		{"3", "Dayo", "Chidi", 0, false},
	} {
		if shown, err := r.ShowDoubted(ctx, transfer(c.id, c.from, c.to, 1, c.after)); err != nil || shown != c.want {
			t.Errorf("payment %s: got %v, %v", c.id, shown, err)
		}
	}
	bolas, err := r.Doubted(ctx, []string{"Bola"})
	must(t, err)
	got, err := r.Doubted(ctx, []string{"Ada", "Chidi"})
	if want := map[string][]string{"Ada": {"2", "1"}}; err != nil || !reflect.DeepEqual(got, want) || len(bolas["Bola"]) != 1 {
		t.Errorf("got %v and %v, %v", got, bolas, err)
	}
}

func TestADoubtedPaymentIsNotAddedToAReviewAnsweredMeanwhile(t *testing.T) {
	ctx, r := t.Context(), empty(t).Reviews
	for _, statement := range []string{
		`TRUNCATE warning_signs, reviews, doubted_payments RESTART IDENTITY`,
		`INSERT INTO warning_signs (account_id, kind, standing, reason, seen_in, seen_at) VALUES ('Bola', 'REPORT', 'SIGN', 'r', '0', now())`,
		`INSERT INTO reviews (account_id, sent_at) VALUES ('Bola', now())`,
	} {
		_, err := db.Migrator.Exec(ctx, statement)
		must(t, err)
	}
	shown, failed := true, make(chan error, 1)
	must(t, pgx.BeginFunc(ctx, db.Engine, func(answering pgx.Tx) error {
		err := r.AddAnswer(ctx, answering, "Bola", model.Answer{Verdict: model.Honest, By: "Ngozi", At: noon, Note: "a shop"}, 1)
		must(t, err)
		go func() {
			var err error
			shown, err = r.ShowDoubted(ctx, transfer("1", "Ada", "Bola", 1, 0))
			failed <- err
		}()
		waitUntilBlocked(t)
		return nil
	}))
	if err := <-failed; err != nil || shown {
		t.Errorf("got %v, %v", shown, err)
	}
	var added int
	must(t, db.Engine.QueryRow(ctx, `SELECT count(*) FROM doubted_payments`).Scan(&added))
	if added != 0 {
		t.Errorf("%d payments in a review that is over", added)
	}
}

func waitUntilBlocked(t *testing.T) {
	t.Helper()
	for range 500 {
		var blocked bool
		must(t, db.Migrator.QueryRow(t.Context(), `SELECT EXISTS (SELECT 1 FROM pg_locks WHERE NOT granted)`).Scan(&blocked))
		if blocked {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Error("the payment did not wait for the answer")
}
