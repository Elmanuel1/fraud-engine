package service_test

import (
	"reflect"
	"testing"
	"time"

	"fraudengine/internal/model"
)

func (w *town) facts(p model.Payment) map[string]float64 {
	w.Helper()
	decided := w.decide(p)
	again, facts, err := w.Fraud.CheckWithFacts(ctx, p)
	w.must(err)
	if !reflect.DeepEqual(decided, again) {
		w.Errorf("decided %+v, and with the facts %+v", decided, again)
	}
	if len(facts) != 70 {
		w.Errorf("got %d facts", len(facts))
	}
	return facts
}

func TestTheFactsSayWhereTheMoneyWent(t *testing.T) {
	w := newTown(t, inMemory(t))
	stolen := w.pay(w.transfer("Ada", "Bola", 0))
	w.pay(w.transfer("Bola", "Chidi", 1))
	w.pay(w.transfer("Chidi", "Dayo", 2))
	w.pay(w.transfer("Dayo", "Efe", 3))
	w.must(w.Customers.Listed(ctx, "Efe", noon.Add(3*time.Hour)))
	w.must(w.Payments.Reported(ctx, stolen, noon.Add(3*time.Hour)))
	got := w.facts(w.transfer("Ada", "Bola", 4))
	for name, want := range map[string]float64{
		"receiver sent to flagged, share in 3 steps": 0.25, // Bola paid Chidi, who paid Dayo, who paid Efe
		"sender sent to flagged, share in 3 steps":   1,    // Ada paid Bola, who was reported
		"receiver longest chain in 3 days":           1,
		"receiver on watchlist":                      0,
		"accounts held by sender":                    0,
		"times paid this receiver":                   1,
		"receiver hours before money leaves":         1,
		"receiver money gone in 3 hours":             1,
	} {
		if got[name] != want {
			t.Errorf("%s: got %v, want %v", name, got[name], want)
		}
	}
	if got := w.facts(w.transfer("Ada", "Efe", 4)); got["receiver on watchlist"] != 1 {
		t.Error("Efe is on the watchlist")
	}
}

func TestWithoutTheGraphThereAreNoFacts(t *testing.T) {
	w := newTown(t, broken{})
	if _, facts, err := w.Fraud.CheckWithFacts(ctx, model.Payment{At: noon, Source: "Ada", Dest: "Bola"}); err == nil || facts != nil {
		t.Errorf("got %v, %v", facts, err)
	}
}

func TestAPaymentDecidedWithItsFactsIsHeldToo(t *testing.T) {
	w, history, queue := openTown(t)
	w.approve(history, stricter())
	p := w.transfer("Chidi", "Bola", 2)
	got, _, err := w.Fraud.CheckWithFacts(ctx, p)
	w.must(err)
	if held, err := queue.Find(ctx, p.Txn); err != nil || got.Action != model.Hold || held.Status != model.HeldWaiting {
		t.Errorf("got %+v, held as %+v, %v", got, held, err)
	}
}
