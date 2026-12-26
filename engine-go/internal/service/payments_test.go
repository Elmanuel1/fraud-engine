package service_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"fraudengine/internal/model"
	"fraudengine/internal/repository"
	"fraudengine/internal/service"
)

func TestAPaymentSentTwiceCountsOnce(t *testing.T) {
	w := newTown(t, inMemory(t))
	w.must(w.Payments.Reported(ctx, w.pay(w.transfer("Ada", "Bola", 0)), noon.Add(time.Hour)))
	again := w.transfer("Chidi", "Bola", 2)
	w.pay(again)
	w.pay(again)
	if found := w.caseOf("Bola"); found.Received != 2*20_000_00 {
		t.Errorf("Bola received %d since the first sign", found.Received)
	}
}

func TestARestartedEngineKnowsTheBanksRecords(t *testing.T) {
	w := newTown(t, inMemory(t))
	w.must(w.Customers.Happened(ctx, "Ada", model.SIMSwapped{At: noon}))
	w.must(w.Customers.Happened(ctx, "Ada", model.PasswordReset{At: noon}))
	paid := w.pay(w.transfer("Chidi", "Bola", 0))
	restarted := &town{T: t, Services: service.New(defaults(t), known(inMemory(t)), nil), payments: w.payments}
	got := restarted.decide(restarted.transfer("Ada", "Bola", 1))
	if !slices.Contains(got.Reasons, "SIM was swapped in the last three days") || !slices.Contains(got.Reasons, "password was reset in the last day") {
		t.Errorf("got %+v", got)
	}
	restarted.must(restarted.Payments.Reported(ctx, paid, noon.Add(2*time.Hour)))
	if !restarted.caseOf("Bola").Exists() {
		t.Error("the payment was forgotten")
	}
}

func TestWithoutTheDatabaseNoPaymentIsDecided(t *testing.T) {
	down, err := db.Unreachable(ctx)
	if err != nil {
		t.Fatal(err)
	}
	e := service.New(defaults(t), repository.New(down, inMemory(t)), nil)
	p := model.Payment{Txn: "1", At: noon, Source: "Ada", Dest: "Bola", Amount: 1, Kind: model.Transfer}
	if got, err := e.Fraud.Check(ctx, p); err == nil || got.Action != "" {
		t.Errorf("got %+v, %v", got, err)
	}
	for name, err := range map[string]error{
		"a payment":  e.Payments.Record(ctx, p),
		"a report":   e.Payments.Reported(ctx, "1", noon),
		"a customer": e.Customers.Add(ctx, "Ada", model.Profile{OpenedAt: noon}, "BVN"),
		"an event":   e.Customers.Happened(ctx, "Ada", model.SIMSwapped{At: noon}),
		"a phone":    e.Customers.UsedPhone(ctx, "Ada", "phone", noon),
		"a listing":  e.Customers.Listed(ctx, "Ada", noon),
		"an answer":  e.Reviews.Answer(ctx, "Ada", model.Answer{Verdict: model.Honest, By: "Ngozi", At: noon, Note: "a shop"}),
		"the cases":  second(e.Reviews.Cases(ctx)),
		"a case":     second(e.Reviews.Case(ctx, "Ada")),
		"to review":  second(e.Reviews.ToReview(ctx)),
	} {
		if err == nil {
			t.Errorf("%s was lost without an error", name)
		}
	}
}

// With one connection, signs saved in a transaction of their own would wait for the payment's.
func TestAPaymentAndItsSignsAreSavedInOneTransaction(t *testing.T) {
	w := newTown(t, inMemory(t))
	w.pay(w.transfer("Chidi", "Bola", 0))
	single, err := db.OneConnection(ctx)
	w.must(err)
	defer single.Close()
	e := service.New(defaults(t), repository.New(single, inMemory(t)), nil)
	soon, stop := context.WithTimeout(ctx, 5*time.Second)
	defer stop()
	w.must(e.Payments.Record(soon, w.transfer("Ada", "Bola", 2*365*24)))
	if got := w.caseOf("Bola").Signs; len(got) == 0 {
		t.Error("the payment gave no sign, so this shows nothing")
	}
}

func second[T any](_ T, err error) error { return err }

// noPasses cannot save that money was passed on.
type noPasses struct{ repository.GraphDatabase }

func (n noPasses) Run(ctx context.Context, query string, values map[string]any) error {
	if strings.Contains(query, "PASSED_TO") {
		return errBroken
	}
	return n.GraphDatabase.Run(ctx, query, values)
}

// receivers are the accounts that Ada passed money on to.
func (w *town) receivers(graph repository.GraphDatabase) []string {
	w.Helper()
	found, err := graph.IDs(ctx, "MATCH (:Account {id: 'Ada'})-[:PASSED_TO]->(b:Account) RETURN b.id", nil)
	w.must(err)
	return found
}

func TestASecondAttemptCompletesTheGraphAsTheFirstOneWorkedItOut(t *testing.T) {
	working := inMemory(t)
	connections := &switchable{GraphDatabase: working}
	w := newTown(t, connections)
	w.pay(w.transfer("Chidi", "Ada", 0))
	p := w.transfer("Ada", "Bola", 1)
	connections.GraphDatabase = noPasses{working}
	if err := w.Payments.Record(ctx, p); !errors.Is(err, errBroken) {
		t.Fatalf("got %v", err)
	}
	// By now, the money that Ada passed on is no longer among the latest payments.
	_, err := db.Engine.Exec(ctx, `INSERT INTO payments (payment_id, paid_at, from_account, to_account, amount, kind, passed_on, new_payer, times_usual, chain_length)
		SELECT 'later ' || n, $1, 'Efe', 'Ada', 1, 'TRANSFER', false, false, 1, 1 FROM generate_series(1, 100) n`, noon.Add(2*time.Hour))
	w.must(err)
	connections.GraphDatabase = working
	w.pay(p)
	var saved int
	var passedOn bool
	w.must(db.Engine.QueryRow(ctx, `SELECT count(*), bool_or(passed_on) FROM payments WHERE from_account = 'Ada'`).Scan(&saved, &passedOn))
	if saved != 1 || !passedOn || !slices.Equal(w.receivers(working), []string{"Bola"}) {
		t.Errorf("saved %d times, passed on: %v, in the graph: %v", saved, passedOn, w.receivers(working))
	}
}

func TestAPaymentSentAgainDoesNotConnectAVictimThatWasCutLoose(t *testing.T) {
	graph := inMemory(t)
	w := newTown(t, graph)
	w.pay(w.transfer("Chidi", "Ada", 0))
	p := w.transfer("Ada", "Bola", 1)
	w.pay(p)
	if got := w.receivers(graph); !slices.Equal(got, []string{"Bola"}) {
		t.Fatalf("in the graph: %v", got)
	}
	w.must(w.Payments.Reported(ctx, p.Txn, noon.Add(2*time.Hour)))
	w.pay(p)
	if got := w.receivers(graph); len(got) != 0 {
		t.Errorf("in the graph: %v", got)
	}
}

func TestAReportByAnotherPayerDoesNotStopTheGraphFromBeingCompleted(t *testing.T) {
	working := inMemory(t)
	connections := &switchable{GraphDatabase: working}
	w := newTown(t, connections)
	w.pay(w.transfer("Chidi", "Ada", 0))
	p, other := w.transfer("Ada", "Bola", 1), w.transfer("Efe", "Bola", 1)
	connections.GraphDatabase = noPasses{working}
	if err := w.Payments.Record(ctx, p); !errors.Is(err, errBroken) {
		t.Fatalf("got %v", err)
	}
	connections.GraphDatabase = working
	w.pay(other)
	w.must(w.Payments.Reported(ctx, other.Txn, noon.Add(2*time.Hour)))
	w.pay(p)
	if got := w.receivers(working); !slices.Equal(got, []string{"Bola"}) {
		t.Errorf("in the graph: %v", got)
	}
}

func TestAReportSentTwiceCountsOnce(t *testing.T) {
	w := newTown(t, inMemory(t))
	txn := w.pay(w.transfer("Ada", "Bola", 0))
	for range 2 {
		w.must(w.Payments.Reported(ctx, txn, noon.Add(time.Hour)))
		w.must(w.Customers.Listed(ctx, "Chidi", noon.Add(time.Hour)))
	}
	if got := w.decide(w.transfer("Chidi", "Bola", 2)); !slices.Contains(got.Reasons, "receiver received 1 payment(s) reported as fraud") {
		t.Errorf("got %+v", got)
	}
	if all := w.allCases(); len(all) != 2 || all[0].Received != 20_000_00 {
		t.Errorf("got %d cases", len(all))
	}
}

func TestStaffAnswerReviewsAcrossARestart(t *testing.T) {
	w := newTown(t, inMemory(t))
	for _, name := range []string{"Bola", "Chidi"} {
		w.must(w.Payments.Reported(ctx, w.pay(w.transfer("Ada", name, 0)), noon.Add(time.Hour)))
		w.must(w.Customers.Listed(ctx, name, noon.Add(time.Hour)))
	}
	w.pay(w.transfer("Ada", "Chidi", 2))
	restarted := &town{T: t, Services: service.New(defaults(t), known(inMemory(t)), nil)}
	waiting, err := restarted.Reviews.ToReview(ctx)
	w.must(err)
	if len(waiting) != 2 || waiting[0].Account != "Chidi" || waiting[0].Received != 2*20_000_00 {
		t.Fatalf("got %+v", waiting)
	}
	w.must(restarted.Reviews.Answer(ctx, "Bola", model.Answer{Verdict: model.Honest, By: "Ngozi", At: noon.Add(3 * time.Hour), Note: "a shop"}))
	waiting, err = w.Reviews.ToReview(ctx)
	w.must(err)
	if len(waiting) != 1 || w.caseOf("Bola").Verdict != model.Honest {
		t.Errorf("after the answer: %+v", waiting)
	}
}

// A sender's sign must count at the next payment, also on a server that never saw it.
func TestAnotherServerSeesTheWarningSign(t *testing.T) {
	w := newTown(t, inMemory(t))
	other := &town{T: t, Services: service.New(defaults(t), known(inMemory(t)), nil), payments: 100}
	w.must(w.Customers.Listed(ctx, "Bola", noon))
	if _, err := db.Engine.Exec(ctx, `INSERT INTO warning_signs (account_id, kind, standing, reason, seen_in, seen_at)
		VALUES ('Bola', 'RISKY_PAYER', 'SIGN', 'test', '1', $1)`, noon); err != nil {
		t.Fatal(err)
	}
	if got := other.decide(other.transfer("Bola", "Chidi", 1)); !slices.ContainsFunc(got.Reasons, func(r string) bool {
		return strings.HasPrefix(r, "sender had a warning sign")
	}) {
		t.Errorf("got %+v", got)
	}
}
