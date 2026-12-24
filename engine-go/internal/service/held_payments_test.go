package service_test

import (
	"errors"
	"slices"
	"testing"
	"time"

	"fraudengine/internal/logic/choices"
	"fraudengine/internal/model"
	"fraudengine/internal/model/settings"
	"fraudengine/internal/service"
)

func decidedBy(person string, at time.Time) model.HeldDecision {
	return model.HeldDecision{By: person, At: at, Note: "called the customer"}
}

func noHeld(t *testing.T) *service.HeldPaymentService {
	t.Helper()
	_, err := db.Migrator.Exec(t.Context(), `TRUNCATE paused_payments`)
	done(t, err)
	return service.NewHeldPaymentService(known(nil))
}

func done(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func refused(t *testing.T, err, expected error) {
	t.Helper()
	if !errors.Is(err, expected) {
		t.Errorf("got %v, want %v", err, expected)
	}
}

func hold(t *testing.T, q *service.HeldPaymentService, id string, at time.Time) settings.Settings {
	t.Helper()
	s, err := choices.Default()
	done(t, err)
	done(t, q.Hold(t.Context(), model.Payment{Txn: id, Source: "ada", At: at}, model.Decision{Score: 75, Reasons: []string{"SIM was swapped"}}, s))
	return s
}

func findHeld(t *testing.T, q *service.HeldPaymentService, id string) model.HeldPayment {
	t.Helper()
	payment, err := q.Find(t.Context(), id)
	done(t, err)
	return payment
}

func TestAHeldPaymentKeepsWhyAndWaits24Hours(t *testing.T) {
	q := noHeld(t)
	s := hold(t, q, "p1", noon)
	got := findHeld(t, q, "p1")
	if got.Account != "ada" || got.Score != 75 || !slices.Equal(got.Reasons, []string{"SIM was swapped"}) ||
		got.Fingerprint != choices.Fingerprint(s) || got.Status != model.HeldWaiting || !got.ExpiresAt.Equal(noon.Add(24*time.Hour)) {
		t.Errorf("got %+v", got)
	}
}

func TestTheBankChoosesHowLongAPaymentWaits(t *testing.T) {
	q := noHeld(t)
	s, err := choices.WithChanges(map[string]any{"decisions": map[string]any{"hold_hours": int64(6)}})
	done(t, err)
	done(t, q.Hold(t.Context(), model.Payment{Txn: "p1", Source: "ada", At: noon}, model.Decision{Score: 75, Reasons: []string{"SIM was swapped"}}, s))
	if got := findHeld(t, q, "p1").ExpiresAt; !got.Equal(noon.Add(6 * time.Hour)) {
		t.Errorf("got %v", got)
	}
}

func TestAPersonReleasesOrRefusesOnce(t *testing.T) {
	q := noHeld(t)
	hold(t, q, "p1", noon)
	hold(t, q, "p2", noon)
	done(t, q.Release(t.Context(), "p1", decidedBy("bola", noon.Add(time.Hour))))
	done(t, q.Refuse(t.Context(), "p2", decidedBy("chidi", noon.Add(time.Hour))))
	refused(t, q.Refuse(t.Context(), "p1", decidedBy("chidi", noon.Add(time.Hour))), model.ErrHeldDecided)
	got := findHeld(t, q, "p1")
	if got.Status != model.HeldReleased || *got.DecidedBy != "bola" || *got.Note != "called the customer" || findHeld(t, q, "p2").Status != model.HeldRefused {
		t.Errorf("got %+v", got)
	}
}

func TestOnlyOneOfTwoDecisionsAtOnceCounts(t *testing.T) {
	q := noHeld(t)
	hold(t, q, "p1", noon)
	results := make(chan error, 2)
	go func() { results <- q.Release(t.Context(), "p1", decidedBy("bola", noon)) }()
	go func() { results <- q.Refuse(t.Context(), "p1", decidedBy("chidi", noon)) }()
	first, second := <-results, <-results
	if (first == nil) == (second == nil) {
		t.Fatalf("got %v and %v", first, second)
	}
	refused(t, errors.Join(first, second), model.ErrHeldDecided)
}

func TestAPaymentNobodyDecidesOnIsCancelled(t *testing.T) {
	q := noHeld(t)
	hold(t, q, "old", noon)
	hold(t, q, "new", noon.Add(time.Minute))
	hold(t, q, "decided", noon)
	done(t, q.Release(t.Context(), "decided", decidedBy("bola", noon)))
	deadline := noon.Add(24 * time.Hour)
	refused(t, q.Release(t.Context(), "old", decidedBy("bola", deadline)), model.ErrHeldTooLate)
	cancelled, err := q.Expire(t.Context(), deadline)
	done(t, err)
	got := findHeld(t, q, "old")
	if !slices.Equal(cancelled, []string{"old"}) || got.Status != model.HeldCancelled || got.DecidedBy != nil || !got.DecidedAt.Equal(deadline) {
		t.Errorf("cancelled %v, got %+v", cancelled, got)
	}
	refused(t, q.Release(t.Context(), "old", decidedBy("bola", noon)), model.ErrHeldDecided)
	if again, err := q.Expire(t.Context(), deadline); err != nil || len(again) != 0 {
		t.Errorf("cancelled again: %v, %v", again, err)
	}
}

func TestThePaymentWithTheLeastTimeLeftIsFirst(t *testing.T) {
	q := noHeld(t)
	hold(t, q, "later", noon.Add(time.Hour))
	hold(t, q, "sooner", noon)
	hold(t, q, "decided", noon)
	done(t, q.Refuse(t.Context(), "decided", decidedBy("bola", noon)))
	waiting, err := q.Waiting(t.Context())
	done(t, err)
	if len(waiting) != 2 || waiting[0].ID != "sooner" || waiting[1].ID != "later" {
		t.Errorf("got %+v", waiting)
	}
}

func TestMistakesWithHeldPaymentsAreRefused(t *testing.T) {
	q := noHeld(t)
	s := hold(t, q, "p1", noon)
	refused(t, q.Hold(t.Context(), model.Payment{Txn: "p1", Source: "eve", At: noon.Add(time.Hour)}, model.Decision{Score: 60, Reasons: []string{"other"}}, s), model.ErrAlreadyHeld)
	if got := findHeld(t, q, "p1"); got.Account != "ada" || !got.HeldAt.Equal(noon) {
		t.Errorf("what was held first was changed: %+v", got)
	}
	refused(t, q.Hold(t.Context(), model.Payment{Txn: "p2", Source: "ada", At: noon}, model.Decision{Score: 60, Reasons: nil}, s), model.ErrHeldIncomplete)
	refused(t, q.Release(t.Context(), "p1", model.HeldDecision{By: "bola", At: noon}), model.ErrHeldIncomplete)
	refused(t, q.Release(t.Context(), "p1", decidedBy("bola", time.Time{})), model.ErrHeldIncomplete)
	refused(t, q.Release(t.Context(), "nope", decidedBy("bola", noon)), model.ErrNeverHeld)
}
