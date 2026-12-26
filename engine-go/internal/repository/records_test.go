package repository

import (
	"context"
	"errors"
	"reflect"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"fraudengine/internal/logic/passing"
	"fraudengine/internal/model"
	"fraudengine/internal/postgrestest"
)

var (
	db   postgrestest.Database
	noon = time.Date(2026, 8, 1, 12, 0, 0, 0, time.UTC)

	chains = passing.ChainLimits{Arrived: model.Reach{Within: 72 * time.Hour, Most: 200}, LeastPercent: 50, MostPercent: 105}
)

func TestMain(m *testing.M) { postgrestest.Main(m, "../../flyway", &db) }

func empty(t *testing.T) Repositories {
	t.Helper()
	if _, err := db.Migrator.Exec(t.Context(), `TRUNCATE customers, customer_events, payments RESTART IDENTITY`); err != nil {
		t.Fatal(err)
	}
	return New(db.Engine, nil)
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func transfer(id, from, to string, amount int64, after time.Duration) model.Payment {
	return model.Payment{Txn: id, At: noon.Add(after), Source: from, Dest: to, Amount: amount, Kind: model.Transfer, Device: from + "'s phone"}
}

func save(t *testing.T, r Repositories, p model.Payment) model.Before {
	t.Helper()
	var known []model.Before
	err := saveWith(t.Context(), r, p, false, func(_ Tx, before model.Before) error {
		known = append(known, before)
		return nil
	})
	if err != nil || len(known) != 1 {
		t.Fatalf("payment %s: saved %d times, %v", p.Txn, len(known), err)
	}
	return known[0]
}

// saveWith saves a payment as PaymentService does. Money is usual here after two payments.
func saveWith(ctx context.Context, r Repositories, p model.Payment, passedOn bool, also func(Tx, model.Before) error) error {
	return r.Transactions.Run(ctx, func(tx Tx) error {
		before, err := r.Payments.Before(ctx, tx, p, chains.Arrived)
		if err != nil {
			return err
		}
		added, err := r.Payments.Add(ctx, tx, p, model.WorkedOut{PassedOn: passedOn, NewPayer: before.Between == 0,
			TimesUsual: passing.TimesUsual(p.Amount, before.Sender.Sent, 2), ChainLength: chains.Length(p.Amount, before.Arrived)})
		if err != nil || !added {
			return err
		}
		return also(tx, before)
	})
}

func number[N any](t *testing.T, query string, values ...any) (n N) {
	t.Helper()
	must(t, db.Engine.QueryRow(t.Context(), query, values...).Scan(&n))
	return n
}

func TestARepeatedCallChangesNothing(t *testing.T) {
	r, ctx := empty(t), t.Context()
	p := transfer("1", "Ada", "Bola", 100, 0)
	for range 2 {
		must(t, r.Customers.Add(ctx, "Ada", model.Profile{OpenedAt: noon, Segment: "student"}))
		must(t, r.Customers.UsedPhone(ctx, "Ada", "phone", noon))
		for _, event := range []model.Event{model.SIMSwapped{At: noon}, model.LimitRaised{At: noon}, model.PasswordReset{At: noon, Device: "phone"},
			model.PhoneAdded{At: noon, Device: "phone"}, model.BeneficiaryAdded{At: noon, Account: "Bola"}} {
			must(t, r.Customers.AddEvent(ctx, "Ada", event))
		}
	}
	save(t, r, p)
	must(t, saveWith(ctx, r, p, true, func(Tx, model.Before) error {
		t.Error("the second time it was new")
		return nil
	}))
	for table, want := range map[string]int{"customers": 1, "customer_events": 6, "payments": 1} {
		if got := number[int](t, `SELECT count(*) FROM `+table); got != want {
			t.Errorf("%s has %d rows, want %d", table, got, want)
		}
	}
}

func TestACustomersTypeAndBirthDateCanBeCorrected(t *testing.T) {
	r, ctx := empty(t), t.Context()
	born := time.Date(2003, 2, 1, 0, 0, 0, 0, time.UTC)
	must(t, r.Customers.Add(ctx, "Bola", model.Profile{OpenedAt: noon, Segment: "student", Born: born.AddDate(1, 0, 0)}))
	must(t, r.Customers.Add(ctx, "Bola", model.Profile{OpenedAt: noon.Add(time.Hour), Segment: "trader", Born: born}))
	got := save(t, r, transfer("1", "Ada", "Bola", 100, 0)).Receiver
	if !got.OpenedAt.Equal(noon) || got.Segment != "trader" || !got.Born.Equal(born) || !got.IsOurs() {
		t.Errorf("got %+v", got.Profile)
	}
}

func TestOnlyTheFirstUseOfAPhoneIsKept(t *testing.T) {
	r, ctx := empty(t), t.Context()
	must(t, r.Customers.AddEvent(ctx, "Ada", model.PasswordReset{At: noon, Device: "phone"}))
	must(t, r.Customers.UsedPhone(ctx, "Ada", "phone", noon.Add(time.Hour)))
	if got := number[time.Time](t, `SELECT happened_at FROM customer_events WHERE kind = 'PHONE_SEEN'`); !got.Equal(noon) {
		t.Errorf("got %v", got)
	}
}

func TestALoanIsNotAnEvent(t *testing.T) {
	if err := empty(t).Customers.AddEvent(t.Context(), "Ada", model.LoanTaken{At: noon, Amount: 1}); err == nil {
		t.Error("it was lost without an error")
	}
}

func TestTheSenderHasOnlyWhatMattersForThisPayment(t *testing.T) {
	r, ctx := empty(t), t.Context()
	p := transfer("9", "Ada", "Bola", 100, 5*time.Hour)
	for _, event := range []model.Event{model.SIMSwapped{At: noon.Add(time.Hour)}, model.SIMSwapped{At: noon}, model.PhoneAdded{At: noon, Device: p.Device},
		model.PhoneAdded{At: noon.Add(time.Hour), Device: "another"}, model.BeneficiaryAdded{At: noon.Add(time.Hour), Account: "Chidi"}} {
		must(t, r.Customers.AddEvent(ctx, "Ada", event))
	}
	loan := transfer("1", "the bank", "Ada", 700, 0)
	loan.Kind = model.Loan
	shop := transfer("2", "Ada", "a shop", 50, time.Hour)
	shop.Kind = "POS"
	save(t, r, loan)
	save(t, r, shop)
	save(t, r, transfer("3", "Ada", "Chidi", 30, 2*time.Hour))
	got, err := r.Customers.Sender(ctx, p)
	must(t, err)
	swap, _ := model.Last[model.SIMSwapped](got.History)
	added, found := got.History.WhenPhoneAdded(p.Device)
	taken, _ := model.Last[model.LoanTaken](got.History)
	if !swap.At.Equal(noon.Add(time.Hour)) || !found || !added.Equal(noon) || taken.Amount != 700 || !taken.At.Equal(noon) {
		t.Errorf("history: %+v", got.History)
	}
	if _, found := model.Last[model.BeneficiaryAdded](got.History); found {
		t.Error("Chidi was added, not Bola")
	}
	if got.Payments != 1 || got.Total != 30 {
		t.Errorf("only transfers count for the rules: %+v", got.Totals)
	}
}

func TestWhatWasKnownBeforeAPayment(t *testing.T) {
	r := empty(t)
	first := save(t, r, transfer("1", "Ada", "Bola", 100, 0))
	if first.KnownPayer || !first.RecordsStart.Equal(noon) || !first.Receiver.LastPayment.IsZero() || first.Sender.Payments != 0 || first.Sender.IsOurs() {
		t.Errorf("before the first payment: %+v", first)
	}
	save(t, r, transfer("2", "Bola", "Chidi", 10, time.Hour))
	second := save(t, r, transfer("3", "Ada", "Bola", 100, 2*time.Hour))
	if !second.KnownPayer || !second.RecordsStart.Equal(noon) || !second.Receiver.LastPayment.Equal(noon.Add(time.Hour)) || second.Sender.Total != 100 {
		t.Errorf("before the third payment: %+v", second)
	}
}

func TestAPaymentIsFoundAsItWasSaved(t *testing.T) {
	r := empty(t)
	want := transfer("1", "Ada", "Bola", 100, 0)
	save(t, r, want)
	got, found, err := r.Payments.Find(t.Context(), "1")
	got.At = got.At.UTC()
	if err != nil || !found || !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, %v, %v", got, found, err)
	}
	if _, found, err := r.Payments.Find(t.Context(), "2"); found || err != nil {
		t.Errorf("a payment that never went through: %v, %v", found, err)
	}
}

func TestMoneyIsFollowedFromAccountToAccount(t *testing.T) {
	const hour = time.Hour
	for name, c := range map[string]struct {
		last time.Duration
		want int
	}{"soon": {30 * hour, 3}, "after exactly 72 hours": {74 * hour, 3}, "too late": {74*hour + time.Second, 1}} {
		r := empty(t)
		save(t, r, transfer("1", "Ada", "Bola", 50_000, 0))
		save(t, r, transfer("2", "Bola", "Chidi", 48_000, 2*hour))
		save(t, r, transfer("3", "Chidi", "Dayo", 45_000, c.last))
		if got := number[int](t, `SELECT chain_length FROM payments WHERE payment_id = '3'`); got != c.want {
			t.Errorf("%s: got %d, want %d", name, got, c.want)
		}
	}
}

func TestTimesUsualNeedsEnoughPayments(t *testing.T) {
	r := empty(t)
	for i, want := range []float64{1, 1, 3} {
		id := strconv.Itoa(i)
		save(t, r, transfer(id, "Ada", "Bola", []int64{100, 300, 600}[i], time.Duration(i)*time.Hour))
		if got := number[float64](t, `SELECT times_usual FROM payments WHERE payment_id = $1`, id); got != want {
			t.Errorf("payment %d: got %v, want %v", i, got, want)
		}
	}
}

// Two servers get payments by Ada at once. Each must count those before it, so no two see the same number.
func TestPaymentsByOneAccountAtOnceAreSavedOneByOne(t *testing.T) {
	const payments = 20
	empty(t)
	counted, both := make([]int64, payments), sync.WaitGroup{}
	for i := range payments {
		both.Go(func() {
			err := saveWith(t.Context(), New(db.Engine, nil), transfer(strconv.Itoa(i), "Ada", "Bola", 100, 0), false, func(_ Tx, before model.Before) error {
				atomic.AddInt64(&counted[before.Sender.Payments], 1)
				return nil
			})
			if err != nil {
				t.Error(err)
			}
		})
	}
	both.Wait()
	for before, times := range counted {
		if times != 1 {
			t.Errorf("%d payments were saved after %d others", times, before)
		}
	}
	if got := number[int](t, `SELECT count(*) FROM payments WHERE new_payer`); got != 1 {
		t.Errorf("%d payments were the first", got)
	}
}

func TestAPaymentIsNotSavedWithoutWhatFollowsFromIt(t *testing.T) {
	r, lost := empty(t), errors.New("no connection")
	p := transfer("1", "Ada", "Bola", 100, 0)
	if err := saveWith(t.Context(), r, p, false, func(Tx, model.Before) error { return lost }); !errors.Is(err, lost) {
		t.Errorf("got %v", err)
	}
	save(t, r, p)
}

func TestMoneyReceivedCountsFromTheFirstSign(t *testing.T) {
	r, ctx := empty(t), t.Context()
	must(t, r.Customers.Add(ctx, "Bola", model.Profile{OpenedAt: noon}))
	for i, to := range []string{"Bola", "Bola", "Bola", "Bola", "another bank", "another bank", "another bank", "another bank"} {
		p := transfer(strconv.Itoa(i), "Ada", to, []int64{1, 10, 100, 1000, 1, 10, 100, 1000}[i], []time.Duration{0, 1, 2, 3, 0, 3, 4, 1}[i]*time.Hour)
		if i == 3 {
			p.Kind = model.Loan
		}
		save(t, r, p)
	}
	opened := noon.Add(2 * time.Hour)
	got, err := r.Payments.Received(ctx, map[string]model.CountFrom{"Bola": {OpenedAt: opened, Reported: []string{"0"}}, "another bank": {OpenedAt: opened, Reported: []string{"4", "5"}}, "Chidi": {OpenedAt: opened}})
	must(t, err)
	if want := map[string]int64{"Bola": 101, "another bank": 111}; !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}
