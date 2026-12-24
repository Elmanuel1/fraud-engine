package service_test

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"fraudengine/internal/repository"
	"fraudengine/internal/service"
)

// another is a second server of the same bank: it uses the same databases, and has seen nothing itself.
func (w *town) another(connections repository.GraphDatabase) *town {
	w.Helper()
	return &town{T: w.T, Services: service.New(defaults(w.T), known(connections), nil), payments: w.payments + 1000}
}

func TestAnotherServerKnowsTheConnections(t *testing.T) {
	connections := inMemory(t)
	w := newTown(t, connections)
	w.must(w.Customers.UsedPhone(ctx, "Bola", "one phone", noon))
	w.must(w.Customers.UsedPhone(ctx, "Chidi", "one phone", noon))
	w.must(w.Payments.Reported(ctx, w.pay(w.transfer("Ada", "Bola", 0)), noon.Add(time.Hour)))
	want := w.decide(w.transfer("Ada", "Chidi", 2))
	got := w.another(connections).decide(w.transfer("Ada", "Chidi", 2))
	if !slices.Equal(got.Reasons, want.Reasons) || !slices.Contains(got.Reasons, "receiver shares a phone with 1 reported account(s)") {
		t.Errorf("got %v, want %v", got.Reasons, want.Reasons)
	}
}

// The money reaches Bola on one server and leaves on the other.
func TestTwoServersSeeMoneyPassedOnTogether(t *testing.T) {
	connections := inMemory(t)
	one := newTown(t, connections)
	two := one.another(connections)
	for hour := range 4 {
		one.pay(one.transfer("Ada", "Bola", 2*hour))
		two.pay(two.transfer("Bola", "Chidi", 2*hour+1))
	}
	for name, server := range map[string]*town{"one": one, "two": two} {
		if got := server.decide(server.transfer("Ada", "Bola", 9)); !slices.Contains(got.Reasons, "receiver most money leaves within three hours of arriving") {
			t.Errorf("server %s: got %+v", name, got)
		}
	}
}

// The report is saved, and then the graph cannot be reached to cut the victim loose.
func TestAReportIsCompletedTheSecondTime(t *testing.T) {
	connections := &switchable{GraphDatabase: inMemory(t)}
	w := newTown(t, connections)
	w.pay(w.transfer("Chidi", "Ada", 0))
	theft := w.pay(w.transfer("Ada", "Bola", 1))
	working := connections.GraphDatabase
	connections.GraphDatabase = broken{}
	if err := w.Payments.Reported(ctx, theft, noon.Add(2*time.Hour)); !errors.Is(err, errBroken) {
		t.Fatalf("got %v", err)
	}
	connections.GraphDatabase = working
	w.must(w.Payments.Reported(ctx, theft, noon.Add(2*time.Hour)))
	victims, err := working.IDs(ctx, "MATCH (a:Account)-[:PASSED_TO]->(:Account) RETURN a.id", nil)
	w.must(err)
	got := w.decide(w.transfer("Chidi", "Bola", 3))
	if len(victims) != 0 || !slices.Contains(got.Reasons, "receiver received 1 payment(s) reported as fraud") {
		t.Errorf("still connected: %v, got %+v", victims, got)
	}
}

// readOnly is a graph that nothing can be added to.
type readOnly struct{ repository.GraphDatabase }

func (readOnly) Run(context.Context, string, map[string]any) error { return errBroken }

func TestAnOrdinaryPaymentIsNotWrittenToTheGraph(t *testing.T) {
	w := newTown(t, readOnly{inMemory(t)})
	w.pay(w.transfer("Ada", "Bola", 0))
	if err := w.Payments.Record(ctx, w.transfer("Bola", "Chidi", 1)); !errors.Is(err, errBroken) {
		t.Errorf("money passed on was not written: %v", err)
	}
}
