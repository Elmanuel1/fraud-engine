package service_test

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"testing"
	"time"

	"fraudengine/internal/logic/choices"
	"fraudengine/internal/model"
	"fraudengine/internal/repository"
	"fraudengine/internal/repository/ladybug"
	"fraudengine/internal/service"
)

var (
	ctx  = context.Background()
	noon = time.Date(2026, 8, 1, 12, 0, 0, 0, time.UTC)
)

// town is a bank whose customers Ada, Bola and Chidi opened their accounts years ago.
type town struct {
	*testing.T
	service.Services
	payments int
}

func newTown(t *testing.T, connections repository.GraphDatabase) *town {
	t.Helper()
	s, err := choices.Default()
	if err != nil {
		t.Fatal(err)
	}
	return townWith(t, service.New(s, nothingYet(t, connections), nil))
}

// nothingYet is a bank where nothing has happened.
func nothingYet(t *testing.T, connections repository.GraphDatabase) repository.Repositories {
	t.Helper()
	if _, err := db.Migrator.Exec(ctx, `TRUNCATE customers, customer_events, payments, warning_signs, reviews, doubted_payments RESTART IDENTITY`); err != nil {
		t.Fatal(err)
	}
	return known(connections)
}

func known(connections repository.GraphDatabase) repository.Repositories {
	return repository.New(db.Engine, connections)
}

func (w *town) caseOf(account string) *model.Case {
	w.Helper()
	found, err := w.Reviews.Case(ctx, account)
	w.must(err)
	return found
}

func (w *town) allCases() []*model.Case {
	w.Helper()
	all, err := w.Reviews.Cases(ctx)
	w.must(err)
	return all
}

func townWith(t *testing.T, e service.Services) *town {
	t.Helper()
	w := &town{T: t, Services: e}
	for _, name := range []string{"Ada", "Bola", "Chidi"} {
		w.must(w.Customers.Add(ctx, name, model.Profile{OpenedAt: noon.AddDate(-3, 0, 0)}, ""))
	}
	return w
}

func inMemory(t *testing.T) repository.GraphDatabase {
	t.Helper()
	db, err := ladybug.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	return db
}

func (w *town) must(err error) {
	w.Helper()
	if err != nil {
		w.Fatal(err)
	}
}

// transfer is a payment of 20,000 naira.
func (w *town) transfer(from, to string, hours int) model.Payment {
	w.payments++
	return model.Payment{Txn: strconv.Itoa(w.payments), At: noon.Add(time.Duration(hours) * time.Hour), Source: from, Dest: to,
		Amount: 20_000_00, Kind: model.Transfer, Device: from + "'s phone", Balance: 100_000_000_00}
}

func (w *town) decide(p model.Payment) model.Decision {
	w.Helper()
	decision, err := w.Fraud.Check(ctx, p)
	w.must(err)
	return decision
}

func (w *town) pay(p model.Payment) string {
	w.Helper()
	w.must(w.Payments.Record(ctx, p))
	return p.Txn
}

func TestAnOrdinaryPaymentIsAllowed(t *testing.T) {
	w := newTown(t, inMemory(t))
	if got := w.decide(w.transfer("Ada", "Bola", 0)); got.Action != model.Allow || len(got.Reasons) != 0 {
		t.Errorf("got %+v", got)
	}
}

func TestAPaymentToAReportedAccountIsSuspicious(t *testing.T) {
	w := newTown(t, inMemory(t))
	txn := w.pay(w.transfer("Ada", "Bola", 0))
	w.must(w.Payments.Reported(ctx, txn, noon.Add(time.Hour)))
	got := w.decide(w.transfer("Chidi", "Bola", 2))
	if got.Fraud != model.ScamFraud || !slices.Contains(got.Reasons, "receiver received 1 payment(s) reported as fraud") {
		t.Errorf("got %+v", got)
	}
	found := w.caseOf("Bola")
	if !found.Exists() || found.Received != 20_000_00 {
		t.Errorf("Bola's case: %+v", found)
	}
}

func TestAReportOfAnUnknownPaymentChangesNothing(t *testing.T) {
	w := newTown(t, inMemory(t))
	w.must(w.Payments.Reported(ctx, "never seen", noon))
	if all := w.allCases(); len(all) != 0 {
		t.Errorf("got %d cases", len(all))
	}
}

func TestAnAccountOnTheWatchlistIsWatched(t *testing.T) {
	w := newTown(t, inMemory(t))
	w.must(w.Customers.Listed(ctx, "Bola", noon))
	if !w.caseOf("Bola").Exists() {
		t.Error("Bola is not on watch")
	}
	if got := w.decide(w.transfer("Ada", "Bola", 1)); !slices.Contains(got.Reasons, "receiver is on the national fraud watchlist") {
		t.Errorf("got %+v", got)
	}
}

const passedOn = "receiver was passed money by 1 reported account(s)"

func TestAVictimIsCutLooseFromTheFraudster(t *testing.T) {
	w := newTown(t, inMemory(t))
	toAda := w.pay(w.transfer("Chidi", "Ada", 0))
	toBola := w.pay(w.transfer("Ada", "Bola", 1))
	w.must(w.Payments.Reported(ctx, toBola, noon.Add(2*time.Hour)))
	w.must(w.Payments.Reported(ctx, toAda, noon.Add(3*time.Hour)))
	if got := w.decide(w.transfer("Chidi", "Bola", 4)); slices.Contains(got.Reasons, passedOn) {
		t.Errorf("got %+v", got)
	}
}

func TestASuspectCannotClearItselfByReportingAPayment(t *testing.T) {
	w := newTown(t, inMemory(t))
	toAda := w.pay(w.transfer("Chidi", "Ada", 0))
	toBola := w.pay(w.transfer("Ada", "Bola", 1))
	w.must(w.Payments.Reported(ctx, toAda, noon.Add(2*time.Hour)))
	w.must(w.Payments.Reported(ctx, toBola, noon.Add(3*time.Hour)))
	if got := w.decide(w.transfer("Chidi", "Bola", 4)); !slices.Contains(got.Reasons, passedOn) {
		t.Errorf("got %+v", got)
	}
}

func TestAVictimsAccountIsCutLooseFromTheThiefsPhone(t *testing.T) {
	w := newTown(t, inMemory(t))
	theft := w.transfer("Ada", "Bola", 1)
	theft.Device = "the thief's phone"
	w.must(w.Customers.Happened(ctx, "Ada", model.PhoneAdded{At: noon, Device: theft.Device}))
	w.must(w.Customers.UsedPhone(ctx, "Ada", theft.Device, noon))
	w.must(w.Customers.UsedPhone(ctx, "Bola", theft.Device, noon))
	w.must(w.Payments.Reported(ctx, w.pay(theft), noon.Add(2*time.Hour)))
	if got := w.decide(w.transfer("Chidi", "Ada", 3)); len(got.Reasons) != 0 {
		t.Errorf("got %+v", got)
	}
}

func TestAnAccountIsDormantOnlyWhenNothingMoved(t *testing.T) {
	const years = 2 * 365 * 24
	for name, c := range map[string]struct {
		before  []string // sender and receiver, just before the payment
		payer   string
		watched bool
	}{
		"nothing moved":           {nil, "Ada", true},
		"it paid somebody":        {[]string{"Bola", "Chidi"}, "Ada", false},
		"the payer is well known": {nil, "Chidi", false},
	} {
		w := newTown(t, inMemory(t))
		w.pay(w.transfer("Chidi", "Bola", 0))
		if c.before != nil {
			w.pay(w.transfer(c.before[0], c.before[1], years-1))
		}
		w.pay(w.transfer(c.payer, "Bola", years))
		if watched := w.caseOf("Bola").Exists(); watched != c.watched {
			t.Errorf("%s: on watch is %v", name, watched)
		}
	}
}

// What another bank's customer usually pays is not known, so nothing about them is unusual.
func TestOnlyOurOwnCustomersCanBeRiskyPayers(t *testing.T) {
	for payer, want := range map[string]bool{"Ada": true, "somebody at another bank": false} {
		w := newTown(t, inMemory(t))
		for hour := range 20 {
			w.pay(w.transfer(payer, "Bola", hour))
		}
		large := w.transfer(payer, "Bola", 21)
		w.must(w.Customers.Happened(ctx, payer, model.BeneficiaryAdded{At: noon.Add(20 * time.Hour), Account: "Bola"}))
		w.must(w.Customers.Happened(ctx, payer, model.PhoneAdded{At: noon.Add(20 * time.Hour), Device: large.Device}))
		large.Amount, large.Balance = 100*large.Amount, large.Amount
		w.pay(large)
		if watched := w.caseOf("Bola").Exists(); watched != want {
			t.Errorf("paid by %s: on watch is %v", payer, watched)
		}
	}
}

// Python keeps the later reason too.
func TestTwoSignsOfOneKindKeepTheLaterReason(t *testing.T) {
	w := newTown(t, inMemory(t))
	w.must(w.Customers.Add(ctx, "Dayo", model.Profile{OpenedAt: noon}, ""))
	w.must(w.Customers.UsedPhone(ctx, "Dayo", "one phone", noon))
	w.must(w.Customers.UsedPhone(ctx, "Chidi", "one phone", noon))
	large := w.transfer("Ada", "Dayo", 1)
	large.Amount *= 1000
	w.pay(large)
	found := w.caseOf("Dayo")
	if len(found.Signs) != 1 || found.Signs[0].Reason != "new account shares a phone and received a large payment" {
		t.Errorf("got %+v", found)
	}
}

// broken is a graph database that cannot be reached.
type broken struct{}

var errBroken = errors.New("no connection")

func (broken) Run(context.Context, string, map[string]any) error             { return errBroken }
func (broken) IDs(context.Context, string, map[string]any) ([]string, error) { return nil, errBroken }

func TestAPaymentTheGraphCouldNotSaveCanBeSentAgain(t *testing.T) {
	db := &switchable{GraphDatabase: inMemory(t)}
	w := newTown(t, db)
	w.pay(w.transfer("Chidi", "Ada", 0))
	p := w.transfer("Ada", "Bola", 1)
	working := db.GraphDatabase
	db.GraphDatabase = broken{}
	if err := w.Payments.Record(ctx, p); !errors.Is(err, errBroken) {
		t.Fatalf("got %v", err)
	}
	db.GraphDatabase = working
	w.must(w.Payments.Reported(ctx, p.Txn, noon))
	if len(w.allCases()) != 0 {
		t.Error("the engine remembered a payment that the graph did not save")
	}
	w.pay(p)
	w.must(w.Payments.Reported(ctx, p.Txn, noon))
	if len(w.allCases()) != 1 {
		t.Error("the payment was lost")
	}
}

type switchable struct{ repository.GraphDatabase }
