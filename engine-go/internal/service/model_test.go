package service_test

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"slices"
	"strings"
	"testing"
	"time"

	"fraudengine/internal/logic/choices"
	"fraudengine/internal/model"
	"fraudengine/internal/model/settings"
	"fraudengine/internal/service"
)

// finds is a model that gives every payment the same probability. It reads one fact.
func finds(t *testing.T, probability float64, fact string) *model.Forest {
	t.Helper()
	text, err := json.Marshal(choices.ReadByModel(defaults(t)))
	if err != nil {
		t.Fatal(err)
	}
	var learnedWith map[string]any
	if err := json.Unmarshal(text, &learnedWith); err != nil {
		t.Fatal(err)
	}
	return &model.Forest{Facts: []string{fact}, LearnedWith: learnedWith,
		Trees: []model.Tree{{Left: []int{-1}, Right: []int{-1}, Fact: []int{-1}, Threshold: []float64{0}, Fraud: []float64{probability}}}}
}

const steps = "receiver sent to flagged, share in 3 steps"

// openWith is a town whose engine has a model, and a queue for held payments.
func openWith(t *testing.T, m *model.Forest, live service.LiveSettings) (*town, *service.HeldPaymentService) {
	t.Helper()
	if _, err := db.Migrator.Exec(ctx, `TRUNCATE paused_payments RESTART IDENTITY`); err != nil {
		t.Fatal(err)
	}
	queue := service.NewHeldPaymentService(known(nil))
	e, err := service.Open(ctx, nothingYet(t, inMemory(t)), live, queue, m)
	if err != nil {
		t.Fatal(err)
	}
	return townWith(t, e), queue
}

// refusing refuses a payment to an account that was reported once, and sends the account to a person after some signs.
func refusing(t *testing.T, signsNeeded int64) *liveSettings {
	t.Helper()
	s, err := choices.WithChanges(map[string]any{
		"decisions": map[string]any{"verify_at": int64(10), "hold_at": int64(30), "block_at": int64(50)},
		"rules":     map[string]any{"reported": map[string]any{"points": int64(50)}},
		"review":    map[string]any{"signs_needed": signsNeeded},
	})
	if err != nil {
		t.Fatal(err)
	}
	return &liveSettings{Settings: s}
}

func (w *town) isHeld(queue *service.HeldPaymentService, p model.Payment) bool {
	w.Helper()
	waiting, err := queue.Waiting(ctx)
	w.must(err)
	return slices.ContainsFunc(waiting, func(held model.HeldPayment) bool { return held.ID == p.Txn })
}

func TestAPaymentTheModelStopsWaitsForAPerson(t *testing.T) {
	w, queue := openWith(t, finds(t, 0.9, steps), &liveSettings{Settings: defaults(t)})
	p := w.transfer("Ada", "Bola", 0)
	if got := w.decide(p); got.Action != model.Hold || got.Fraud != model.UnusualFraud || !w.isHeld(queue, p) {
		t.Errorf("got %+v", got)
	}
}

func TestAnUnsureModelWarnsTheCustomer(t *testing.T) {
	w, queue := openWith(t, finds(t, 0.2, steps), &liveSettings{Settings: defaults(t)})
	p := w.transfer("Ada", "Bola", 0)
	if got := w.decide(p); got.Action != model.Allow || !got.Warn || w.isHeld(queue, p) {
		t.Errorf("got %+v", got)
	}
}

func TestADoubtedRefusalWaitsWhenNobodyLooksAtTheAccounts(t *testing.T) {
	w, queue := openWith(t, finds(t, 0.1, steps), refusing(t, 2))
	w.must(w.Payments.Reported(ctx, w.pay(w.transfer("Ada", "Bola", 0)), noon.Add(time.Hour)))
	p := w.transfer("Chidi", "Bola", 2)
	if got := w.decide(p); got.Action != model.Hold || got.Score != 49 || !w.isHeld(queue, p) {
		t.Errorf("got %+v", got)
	}
	if found := w.caseOf("Bola"); len(found.ToCheck) != 0 {
		t.Errorf("nobody was asked about Bola: %+v", found)
	}
}

func TestADoubtedRefusalIsShownToThePersonUntilTheAnswer(t *testing.T) {
	w, queue := openWith(t, finds(t, 0.1, steps), refusing(t, 1))
	w.must(w.Payments.Reported(ctx, w.pay(w.transfer("Ada", "Bola", 0)), noon.Add(time.Hour)))
	p := w.transfer("Chidi", "Bola", 2)
	for range 2 {
		if got := w.decide(p); got.Action != model.Verify || got.Score != 29 || w.isHeld(queue, p) {
			t.Errorf("got %+v", got)
		}
	}
	waiting, err := w.Reviews.ToReview(ctx)
	w.must(err)
	if len(waiting) != 1 || !slices.Equal(waiting[0].ToCheck, []string{p.Txn}) {
		t.Errorf("waiting: %+v", waiting)
	}
	w.must(w.Reviews.Answer(ctx, "Bola", model.Answer{Verdict: model.Honest, By: "Ngozi", At: noon.Add(3 * time.Hour), Note: "a shop"}))
	w.must(w.Payments.Reported(ctx, w.pay(w.transfer("Ada", "Bola", 4)), noon.Add(5*time.Hour)))
	if found := w.caseOf("Bola"); !found.Waiting() || len(found.ToCheck) != 0 {
		t.Errorf("after the answer: %+v", found)
	}
}

func TestAnEngineDoesNotOpenWithAModelThatNeedsAnotherFact(t *testing.T) {
	_, err := service.Open(ctx, nothingYet(t, inMemory(t)), &liveSettings{Settings: defaults(t)}, brokenQueue{}, finds(t, 0, "shoe size"))
	if err == nil || !strings.HasSuffix(err.Error(), ": shoe size") {
		t.Errorf("got %v", err)
	}
}

func logged(t *testing.T) *bytes.Buffer {
	t.Helper()
	var out bytes.Buffer
	before := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&out, nil)))
	t.Cleanup(func() { slog.SetDefault(before) })
	return &out
}

func with(t *testing.T, section, name string, value any) settings.Settings {
	t.Helper()
	s, err := choices.WithChanges(map[string]any{section: map[string]any{name: value}})
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestSettingsThatTakeAwayAFactAreNotUsed(t *testing.T) {
	live := &liveSettings{Settings: defaults(t)}
	w, _ := openWith(t, finds(t, 0.2, steps), live)
	out := logged(t)
	live.Settings, live.id = with(t, "money_trail", "steps", int64(2)), 1
	for range 2 {
		if got := w.decide(w.transfer("Ada", "Bola", 0)); got.Settings != choices.Fingerprint(defaults(t)) || !got.Warn {
			t.Errorf("got %+v", got)
		}
	}
	if text := out.String(); strings.Count(text, "level=ERROR") != 1 || !strings.Contains(text, steps) {
		t.Errorf("logged %s", text)
	}
	live.Settings, live.id = with(t, "decisions", "hold_hours", int64(12)), 2
	if got := w.decide(w.transfer("Ada", "Bola", 0)); got.Settings != choices.Fingerprint(live.Settings) {
		t.Errorf("after a change that fits: %+v", got)
	}
}

func TestSettingsTheModelDidNotLearnWithAreNamed(t *testing.T) {
	out := logged(t)
	live := &liveSettings{Settings: defaults(t)}
	w, _ := openWith(t, finds(t, 0.2, steps), live)
	if out.Len() > 0 {
		t.Errorf("logged %s", out)
	}
	live.Settings, live.id = with(t, "money_trail", "days", int64(20)), 1
	if got := w.decide(w.transfer("Ada", "Bola", 0)); got.Settings != choices.Fingerprint(live.Settings) {
		t.Errorf("got %+v", got)
	}
	if text := out.String(); !strings.Contains(text, "level=WARN") || !strings.Contains(text, "changed=[money_trail.days]") {
		t.Errorf("logged %s", text)
	}
}
