package service_test

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"fraudengine/internal/logic/choices"
	"fraudengine/internal/model"
	"fraudengine/internal/model/settings"
	"fraudengine/internal/service"
)

var db = &service.DB

var errDown = errors.New("the database is down")

// openTown is a town whose bank approves settings and holds payments in PostgreSQL. Bola was reported once.
func openTown(t *testing.T) (*town, *service.SettingsService, *service.HeldPaymentService) {
	t.Helper()
	_, err := db.Migrator.Exec(ctx, `TRUNCATE settings_versions, paused_payments RESTART IDENTITY`)
	if err != nil {
		t.Fatal(err)
	}
	history, queue := service.NewSettingsService(known(nil)), service.NewHeldPaymentService(known(nil))
	return reportedBola(t, history, queue), history, queue
}

func reportedBola(t *testing.T, live service.LiveSettings, queue service.Holding) *town {
	t.Helper()
	e, err := service.Open(ctx, nothingYet(t, inMemory(t)), live, queue, nil)
	if err != nil {
		t.Fatal(err)
	}
	w := townWith(t, e)
	w.must(w.Payments.Reported(ctx, w.pay(w.transfer("Ada", "Bola", 0)), noon.Add(time.Hour)))
	return w
}

// approve lets two people put a change in use.
func (w *town) approve(history *service.SettingsService, changes map[string]any) (id int64) {
	w.Helper()
	id, err := history.Change(ctx, changes, settings.Act{By: "Ngozi", At: noon, Note: "test"})
	w.must(err)
	w.must(history.Approve(ctx, id, settings.Act{By: "Emeka", At: noon}))
	return id
}

// stricter holds a payment to an account that was reported once. Our defaults only ask for proof.
func stricter() map[string]any {
	return map[string]any{"decisions": map[string]any{"verify_at": int64(29), "hold_at": int64(30)}}
}

func TestApprovedSettingsAreUsedFromTheNextPayment(t *testing.T) {
	w, history, _ := openTown(t)
	before := w.decide(w.transfer("Chidi", "Bola", 2))
	draft, err := history.Change(ctx, stricter(), settings.Act{By: "Ngozi", At: noon, Note: "test"})
	w.must(err)
	if got := w.decide(w.transfer("Chidi", "Bola", 2)); got.Action != model.Verify || got.Settings != before.Settings {
		t.Errorf("with only a draft: %+v", got)
	}
	w.must(history.Approve(ctx, draft, settings.Act{By: "Emeka", At: noon}))
	if got := w.decide(w.transfer("Chidi", "Bola", 2)); got.Action != model.Hold || got.Settings == before.Settings {
		t.Errorf("once approved: %+v", got)
	}
}

func TestARollbackIsUsedFromTheNextPayment(t *testing.T) {
	w, history, _ := openTown(t)
	first := w.approve(history, map[string]any{"decisions": map[string]any{"hold_hours": int64(12)}})
	w.approve(history, stricter())
	if got := w.decide(w.transfer("Chidi", "Bola", 2)); got.Action != model.Hold {
		t.Errorf("got %+v", got)
	}
	_, err := history.Rollback(ctx, first, settings.Act{By: "Emeka", At: noon, Note: "too strict"})
	w.must(err)
	if got := w.decide(w.transfer("Chidi", "Bola", 2)); got.Action != model.Verify {
		t.Errorf("after the rollback: %+v", got)
	}
}

func TestARecordedPaymentGoesByTheLiveSettings(t *testing.T) {
	live := &liveSettings{Settings: defaults(t)}
	w := reportedBola(t, live, brokenQueue{})
	w.pay(w.transfer("Chidi", "Ada", 2))
	before := w.pay(w.transfer("Ada", "Bola", 3))
	changed, err := choices.WithChanges(map[string]any{"passing_on": map[string]any{"least_amount": int64(1_000_000)}})
	w.must(err)
	live.Settings, live.id = changed, 1
	after := w.pay(w.transfer("Ada", "Bola", 4))
	for txn, want := range map[string]bool{before: true, after: false} {
		var passedOn bool
		w.must(db.Engine.QueryRow(ctx, `SELECT passed_on FROM payments WHERE payment_id = $1`, txn).Scan(&passedOn))
		if passedOn != want {
			t.Errorf("payment %s: passed on is %v", txn, passedOn)
		}
	}
}

func TestSwitchingTheWatchlistOffIgnoresWhoWasListedBefore(t *testing.T) {
	w := newWorld(t)
	w.must(w.known.Graph.AddOwner(ctx, "A", "BVN"))
	w.must(w.known.Graph.AddOwner(ctx, "B", "BVN"))
	w.must(w.services.Customers.Listed(ctx, "B", noon))
	off, err := choices.WithChanges(map[string]any{"rules": map[string]any{"watchlist": map[string]any{"enabled": false}}})
	w.must(err)
	w.Connections = service.NewConnections(off, w.known)
	if listed, shared := w.findings("B").Watchlisted, w.findings("A").OwnerWithReported; listed || shared != 0 {
		t.Errorf("listed: %v, same owner: %d", listed, shared)
	}
	w.report("B", "1")
	if got := w.findings("A").OwnerWithReported; got != 1 {
		t.Errorf("a report still counts: got %d", got)
	}
	w.restart()
	if !w.findings("B").Watchlisted {
		t.Error("the list was forgotten")
	}
}

func TestNewSettingsKeepWhatTheEngineKnows(t *testing.T) {
	w, history, _ := openTown(t)
	before := w.caseOf("Bola")
	w.approve(history, map[string]any{"rules": map[string]any{"reported": map[string]any{"points": int64(40)}}})
	got := w.decide(w.transfer("Chidi", "Bola", 2))
	after := w.caseOf("Bola")
	if !slices.Contains(got.Reasons, "receiver received 1 payment(s) reported as fraud") || !before.Exists() || !reflect.DeepEqual(after, before) {
		t.Errorf("got %+v and case %+v", got, after)
	}
}

func TestAnOpenedEngineStartsWithTheLiveSettings(t *testing.T) {
	w, history, queue := openTown(t)
	w.approve(history, stricter())
	restarted := reportedBola(t, history, queue)
	if got := restarted.decide(restarted.transfer("Chidi", "Bola", 2)); got.Action != model.Hold {
		t.Errorf("got %+v", got)
	}
}

func TestAHeldPaymentIsSavedOnceWithItsSettings(t *testing.T) {
	w, history, queue := openTown(t)
	allowed := w.transfer("Ada", "Chidi", 2)
	w.decide(allowed)
	w.approve(history, map[string]any{"decisions": map[string]any{"verify_at": int64(29), "hold_at": int64(30), "hold_hours": int64(12)}})
	p := w.transfer("Chidi", "Bola", 2)
	decision := w.decide(p)
	w.decide(p)
	waiting, err := queue.Waiting(ctx)
	w.must(err)
	if len(waiting) != 1 {
		t.Fatalf("waiting: %+v", waiting)
	}
	got := waiting[0]
	if got.ID != p.Txn || got.Account != "Chidi" || got.Score != decision.Score || !slices.Equal(got.Reasons, decision.Reasons) ||
		got.Fingerprint != decision.Settings || !got.HeldAt.Equal(p.At) || !got.ExpiresAt.Equal(p.At.Add(12*time.Hour)) {
		t.Errorf("got %+v for %+v", got, decision)
	}
}

type liveSettings struct {
	settings.Settings
	id   int64
	down bool
	read int // how often all of them were read
}

func (l *liveSettings) LiveID(context.Context) (int64, error) { return l.id, l.err() }
func (l *liveSettings) InUse(context.Context) (settings.Settings, error) {
	l.read++
	return l.Settings, l.err()
}

func (l *liveSettings) err() error {
	if l.down {
		return errDown
	}
	return nil
}

type brokenQueue struct{}

func (brokenQueue) Hold(context.Context, model.Payment, model.Decision, settings.Settings) error {
	return errDown
}

func TestPaymentsGoOnWhenTheLiveSettingsCannotBeRead(t *testing.T) {
	before := defaults(t)
	changed, err := choices.Change(before, stricter())
	if err != nil {
		t.Fatal(err)
	}
	live := &liveSettings{Settings: before}
	w := reportedBola(t, live, brokenQueue{})
	*live = liveSettings{Settings: changed, id: 1, down: true}
	if got := w.decide(w.transfer("Chidi", "Bola", 2)); got.Action != model.Verify || got.Settings != choices.Fingerprint(before) {
		t.Errorf("while it is down: %+v", got)
	}
	live.down = false
	got, err := w.Fraud.Check(ctx, w.transfer("Chidi", "Bola", 2))
	if got.Settings != choices.Fingerprint(changed) || !errors.Is(err, errDown) {
		t.Errorf("a payment that could not be saved: %+v, %v", got, err)
	}
}

// Our own settings can change too, with a new release.
func TestEveryPartOfTheEngineGetsTheNewSettings(t *testing.T) {
	changed, err := choices.WithChanges(map[string]any{
		"rules":      map[string]any{"reported": map[string]any{"enabled": false}},
		"review":     map[string]any{"signs_needed": int64(1)},
		"passing_on": map[string]any{"least_amount": int64(1_000_000)},
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		name string
		use  settings.Settings
		new  bool
	}{{"defaults", defaults(t), false}, {"changed", changed, true}} {
		live := &liveSettings{Settings: defaults(t)}
		w := reportedBola(t, live, brokenQueue{})
		live.Settings, live.id = c.use, 1
		got := w.decide(w.transfer("Chidi", "Bola", 2))
		if ignored := len(got.Reasons) == 0; ignored != c.new {
			t.Errorf("%s, rules: got %+v", c.name, got)
		}
		w.must(w.Payments.Reported(ctx, w.pay(w.transfer("Ada", "Chidi", 3)), noon.Add(4*time.Hour)))
		if found := w.caseOf("Chidi"); found.Waiting() != c.new {
			t.Errorf("%s, review: got %+v", c.name, found)
		}
		if fast := w.passesOn("Ada"); fast == c.new {
			t.Errorf("%s, graph: passing on quickly is %v", c.name, fast)
		}
		if live.read != 2 {
			t.Errorf("%s: read %d times, want once to open and once for the change", c.name, live.read)
		}
	}
}

// passesOn lets 20,000 naira go through an account many times, and says whether the engine noticed.
func (w *town) passesOn(account string) bool {
	w.Helper()
	for hour := 100; hour < 120; hour += 2 {
		w.pay(w.transfer("Emeka", account, hour))
		w.pay(w.transfer(account, "Femi", hour+1))
	}
	got := w.decide(w.transfer("Dayo", account, 121))
	return slices.ContainsFunc(got.Reasons, func(reason string) bool { return strings.Contains(reason, "most money leaves within") })
}

func defaults(t *testing.T) settings.Settings {
	t.Helper()
	s, err := choices.Default()
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestAnEngineDoesNotOpenWithoutItsSettings(t *testing.T) {
	if _, err := service.Open(ctx, nothingYet(t, inMemory(t)), &liveSettings{down: true}, brokenQueue{}, nil); !errors.Is(err, errDown) {
		t.Errorf("got %v", err)
	}
}

func TestLateHeldPaymentsAreCancelledWithoutAnybodyAsking(t *testing.T) {
	w, history, queue := openTown(t)
	w.approve(history, stricter())
	p := w.transfer("Chidi", "Bola", 2)
	w.decide(p)
	running, stop := context.WithTimeout(ctx, 10*time.Second)
	defer stop()
	go service.ExpireEvery(running, 10*time.Millisecond, queue)
	for running.Err() == nil {
		got, err := queue.Find(ctx, p.Txn)
		w.must(err)
		if got.Status == model.HeldCancelled {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Error("still waiting")
}

// failsFirst counts how often it was asked.
type failsFirst struct{ asked int }

func (f *failsFirst) Expire(context.Context, time.Time) ([]string, error) {
	f.asked++
	if f.asked == 1 {
		return nil, errDown
	}
	return nil, nil
}

func TestExpiringTriesAgainAfterAFailureAndStopsWhenTold(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		running, stop := context.WithCancel(t.Context())
		queue := &failsFirst{}
		go service.ExpireEvery(running, time.Minute, queue)
		time.Sleep(3*time.Minute + time.Second)
		stop()
		time.Sleep(time.Hour)
		if queue.asked != 3 {
			t.Errorf("asked %d times", queue.asked)
		}
	})
}
