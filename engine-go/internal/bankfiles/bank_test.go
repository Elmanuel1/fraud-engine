package bankfiles

import (
	"context"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"fraudengine/internal/model"
)

// told writes down what it hears.
type told struct {
	customers []Customer
	payments  []Payment
	events    []Event
	order     []string
}

func (t *told) Customer(_ context.Context, c Customer) error {
	t.customers = append(t.customers, c)
	t.order = append(t.order, c.Account)
	return nil
}

func (t *told) Event(_ context.Context, e Event) error {
	t.events = append(t.events, e)
	t.order = append(t.order, e.Kind)
	return nil
}

func (t *told) Reported(_ context.Context, txn string, at time.Time) error {
	t.order = append(t.order, "report "+txn+at.Format(" 15:04"))
	return nil
}

func (t *told) Listed(_ context.Context, account string, at time.Time) error {
	t.order = append(t.order, "listed "+account+at.Format(" 15:04"))
	return nil
}

func (t *told) Payment(_ context.Context, p Payment) error {
	t.payments = append(t.payments, p)
	t.order = append(t.order, p.Txn)
	return nil
}

func files() map[string]string {
	return map[string]string{
		"customers.csv": "customer_id,account_id,segment,city,opened_at,opening_balance_kobo,born,bvn\n" +
			"C1,Ada,student,Lagos,2025-01-01T00:30:00+01:00,5,2003-02-01,BVN1\nC2,Bola,trader,Lagos,2025-01-02T00:00:00+01:00,5,,\n",
		"events.csv": "event_id,timestamp,customer_id,event_type,device_id,beneficiary\n" +
			"E1,2026-01-01T10:00:00+01:00,C1,LOGIN,D1,\nE2,2026-01-01T12:00:00+01:00,C2,BENEFICIARY_ADDED,D2,Ada\n",
		"fraud_reports.csv": "reported_at,transaction_id\n2026-01-01T12:00:00+01:00,T1\n",
		"watchlist.csv":     "listed_at,account_id\n2026-01-01T12:00:00+01:00,Bola\n",
		"transactions.csv": "transaction_id,timestamp,from_account,to_account,amount_kobo,type,channel,device_id,status,sender_balance_before_kobo\n" +
			"T1,2026-01-01T11:00:00+01:00,Ada,Bola,500,TRANSFER,APP,D1,SUCCESS,900\n" +
			"T2,2026-01-01T12:00:00+01:00,Other,Ada,700,TRANSFER,INTERBANK,,SUCCESS,\n" +
			"T3,2026-01-01T12:00:00+01:00,Bank,Ada,700,LOAN,APP,,SUCCESS,\n" +
			"T4,2026-01-01T12:00:01+01:00,Ada,Bola,800,TRANSFER,APP,D1,DECLINED,400\n",
	}
}

func played(t *testing.T, content map[string]string) (*told, error) {
	t.Helper()
	heard := &told{}
	return heard, Play(t.Context(), folder(t, content), heard)
}

func folder(t *testing.T, content map[string]string) string {
	t.Helper()
	folder := t.TempDir()
	for name, text := range content {
		if err := os.WriteFile(filepath.Join(folder, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return folder
}

func TestEverythingIsToldInTheOrderItHappened(t *testing.T) {
	heard, err := played(t, files())
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"Ada", "Bola", "LOGIN", "T1", "BENEFICIARY_ADDED", "report T1 11:00", "listed Bola 11:00", "T2", "T3", "T4"}
	if !slices.Equal(heard.order, want) {
		t.Errorf("got %q, want %q", heard.order, want)
	}
}

func TestAnAccountIsToldWhenItOpens(t *testing.T) {
	late := files()
	late["customers.csv"] += "C3,Efe,trader,Lagos,2026-02-01T00:00:00+01:00,5,,\nC4,Dayo,trader,Lagos,2026-01-01T12:00:00+01:00,5,,\n"
	heard, err := played(t, late)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"Ada", "Bola", "LOGIN", "T1", "Dayo", "BENEFICIARY_ADDED", "report T1 11:00", "listed Bola 11:00", "T2", "T3", "T4", "Efe"}
	if !slices.Equal(heard.order, want) {
		t.Errorf("got %q, want %q", heard.order, want)
	}
}

func TestABankCanHaveNoWatchlist(t *testing.T) {
	without := files()
	delete(without, "watchlist.csv")
	heard, err := played(t, without)
	if err != nil {
		t.Fatal(err)
	}
	if len(heard.order) != 9 {
		t.Errorf("got %q", heard.order)
	}
}

func TestWhatIsToldAboutCustomersEventsAndPayments(t *testing.T) {
	heard, err := played(t, files())
	if err != nil {
		t.Fatal(err)
	}
	ada := Customer{Account: "Ada", Owner: "BVN1", Profile: model.Profile{Segment: "student",
		OpenedAt: time.Date(2024, 12, 31, 23, 30, 0, 0, time.UTC), Born: time.Date(2003, 2, 1, 0, 0, 0, 0, time.UTC)}}
	if heard.customers[0] != ada || !heard.customers[1].Born.IsZero() || heard.customers[1].Owner != "" {
		t.Errorf("customers: %+v", heard.customers)
	}
	added := Event{At: time.Date(2026, 1, 1, 11, 0, 0, 0, time.UTC), Account: "Bola", Kind: "BENEFICIARY_ADDED", Device: "D2", Payee: "Ada"}
	if heard.events[1] != added {
		t.Errorf("events: %+v", heard.events)
	}
	first := Payment{Leaves: true, Paid: true, Payment: model.Payment{Txn: "T1", At: time.Date(2026, 1, 1, 10, 0, 0, 0, time.UTC),
		Source: "Ada", Dest: "Bola", Amount: 500, Kind: model.Transfer, Device: "D1", Balance: 900}}
	if heard.payments[0] != first {
		t.Errorf("got %+v, want %+v", heard.payments[0], first)
	}
	for i, want := range [][2]bool{{true, true}, {false, true}, {false, true}, {true, false}} {
		if p := heard.payments[i]; p.Leaves != want[0] || p.Paid != want[1] {
			t.Errorf("%s: leaves %v, paid %v, want %v", p.Txn, p.Leaves, p.Paid, want)
		}
	}
}

func TestABrokenFileIsRefusedByNameAndLine(t *testing.T) {
	for name, c := range map[string]struct{ file, old, new, want string }{
		"time without a zone":     {"events.csv", "2026-01-01T12:00:00+01:00", "2026-01-01T12:00:00", "events.csv, line 3: timestamp"},
		"account opened sometime": {"customers.csv", "2025-01-02T00:00:00+01:00", "", "customers.csv, line 3: opened_at"},
		"birth date":              {"customers.csv", "2003-02-01", "1 Feb", "customers.csv, line 2: born"},
		"unknown customer":        {"events.csv", "C1", "C9", "events.csv, line 2: customer"},
		"no amount":               {"transactions.csv", ",500,", ",,", "transactions.csv, line 2: amount_kobo"},
		"balance in words":        {"transactions.csv", ",900", ",lots", "transactions.csv, line 2: sender_balance"},
		"a column too few":        {"fraud_reports.csv", ",T1", "", "fraud_reports.csv"},
		"a column not there":      {"watchlist.csv", "listed_at", "when", "no column listed_at"},
		"an empty file":           {"transactions.csv", files()["transactions.csv"], "", "no first line"},
		"an empty customer file":  {"customers.csv", files()["customers.csv"], "", "no first line"},
	} {
		broken := files()
		broken[c.file] = strings.Replace(broken[c.file], c.old, c.new, 1)
		if _, err := played(t, broken); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: got error %v, want %q in it", name, err, c.want)
		}
	}
	for name := range maps.Keys(files()) {
		without := files()
		delete(without, name)
		if _, err := played(t, without); (err == nil) != (name == "watchlist.csv") {
			t.Errorf("without %s: %v", name, err)
		}
	}
}

// saved writes down what is saved about a customer.
type saved []string

func (s *saved) Happened(_ context.Context, account string, event model.Event) error {
	*s = append(*s, fmt.Sprintf("%s %T", account, event))
	return nil
}

func (s *saved) UsedPhone(_ context.Context, account, device string, _ time.Time) error {
	*s = append(*s, account+" on "+device)
	return nil
}

func TestAnEventIsSavedWithItsPhone(t *testing.T) {
	for kind, want := range map[string][]string{
		"LOGIN":             {"Ada on D1"},
		"SIM_SWAPPED":       {"Ada model.SIMSwapped", "Ada on D1"},
		"LIMIT_RAISED":      {"Ada model.LimitRaised", "Ada on D1"},
		"DEVICE_REGISTERED": {"Ada model.PhoneAdded", "Ada on D1"},
		"BENEFICIARY_ADDED": {"Ada model.BeneficiaryAdded", "Ada on D1"},
		"PASSWORD_RESET":    {"Ada model.PasswordReset"},
	} {
		var got saved
		if err := (Event{Account: "Ada", Kind: kind, Device: "D1"}).Save(t.Context(), &got); err != nil || !slices.Equal(got, want) {
			t.Errorf("%s: got %q and error %v, want %q", kind, got, err, want)
		}
	}
	var got saved
	if err := (Event{Account: "Ada", Kind: "LOGIN"}).Save(t.Context(), &got); err != nil || len(got) != 0 {
		t.Errorf("without a phone: got %q and error %v", got, err)
	}
	if err := (Event{Kind: "DANCED"}).Save(t.Context(), &got); err == nil {
		t.Error("an unknown event was accepted")
	}
}

func TestEveryFileThatIsReadHasAFingerprint(t *testing.T) {
	bank := folder(t, files())
	before, err := Fingerprints(bank)
	if err != nil {
		t.Fatal(err)
	}
	if want := slices.Sorted(maps.Keys(files())); !slices.Equal(slices.Sorted(maps.Keys(before)), want) {
		t.Errorf("fingerprints of %v, want %v", before, want)
	}
	for name := range files() {
		changed := files()
		changed[name] += "\n"
		after, err := Fingerprints(folder(t, changed))
		if err != nil {
			t.Fatal(err)
		}
		if after[name] == before[name] {
			t.Errorf("%s changed, but its fingerprint did not", name)
		}
	}
}

func TestAFingerprintNeedsEveryFileButTheWatchlist(t *testing.T) {
	for name := range files() {
		left := files()
		delete(left, name)
		if _, err := Fingerprints(folder(t, left)); (err == nil) != (name == "watchlist.csv") {
			t.Errorf("without %s: %v", name, err)
		}
	}
}
