package repository

import (
	"reflect"
	"testing"
	"time"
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
