package service_test

import (
	"fmt"
	"reflect"
	"testing"
	"time"

	"fraudengine/internal/model"
	"fraudengine/internal/repository"
	"fraudengine/internal/service"
)

type world struct {
	*testing.T
	*service.Connections
	services service.Services
	known    repository.Repositories
	database repository.GraphDatabase
	payments int
}

func newWorld(t *testing.T) *world {
	connections := inMemory(t)
	w := &world{T: t, known: nothingYet(t, connections), database: connections}
	w.restart()
	return w
}

// restart gives the same databases to a server that has seen nothing.
func (w *world) restart() {
	w.Connections, w.services = service.NewConnections(defaults(w.T), w.known), service.New(defaults(w.T), w.known, nil)
}

func (w *world) must(err error) {
	w.Helper()
	if err != nil {
		w.Fatal(err)
	}
}

func (w *world) pay(source, dest string, naira int64, minutes int) {
	w.Helper()
	w.payments++
	p := model.Payment{Txn: fmt.Sprint(w.payments), At: noon.Add(time.Duration(minutes) * time.Minute), Source: source, Dest: dest,
		Amount: naira * 100, Kind: model.Transfer}
	w.must(w.services.Payments.Record(ctx, p))
}

// sign adds a warning sign without what else follows from it.
func (w *world) sign(account, kind, seenIn string) {
	w.Helper()
	w.must(w.known.Transactions.Run(ctx, func(tx repository.Tx) error {
		sign := model.SavedSign{Sign: model.Sign{Kind: kind, Reason: "test"}, Standing: model.AsSign, SeenIn: seenIn, At: noon}
		return w.known.Reviews.AddSigns(ctx, tx, account, []model.SavedSign{sign}, nil)
	}))
}

func (w *world) report(account, txn string) { w.Helper(); w.sign(account, model.SignReport, txn) }

// answer unpacks what the graph said.
func answer[T any](w *world) func(T, error) T {
	return func(got T, err error) T {
		w.Helper()
		w.must(err)
		return got
	}
}

func (w *world) findings(id string) model.Findings {
	w.Helper()
	found, err := w.Findings(ctx, id)
	w.must(err)
	return found
}

func TestASharedPhoneCountsOnlyWhenTheOtherAccountIsReported(t *testing.T) {
	w := newWorld(t)
	w.must(w.known.Graph.AddPhone(ctx, "A", "PHONE"))
	w.must(w.known.Graph.AddPhone(ctx, "B", "PHONE"))
	if got := w.findings("A").PhoneWithReported; got != 0 {
		t.Errorf("before a report: %d", got)
	}
	w.report("B", "t1")
	if got := w.findings("A").PhoneWithReported; got != 1 {
		t.Errorf("after a report: %d", got)
	}
}

func TestMoneyIsPassedOnOnlySoonAndInSimilarSize(t *testing.T) {
	for name, c := range map[string]struct {
		naira   int64
		minutes int
		want    int
	}{"soon and similar": {48_000, 10, 1}, "exactly 80%": {40_000, 10, 1}, "too little": {39_999, 10, 0},
		"more than arrived": {50_001, 10, 0}, "just in time": {48_000, 179, 1}, "too late": {48_000, 180, 0}} {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t)
			w.pay("V", "MULE", 50_000, 0)
			w.pay("MULE", "NEXT", c.naira, c.minutes)
			w.report("MULE", "t1")
			if got := w.findings("NEXT").MoneyFromReported; got != c.want {
				t.Errorf("got %d, want %d", got, c.want)
			}
		})
	}
}

func TestARingGoesOnlyThroughSuspiciousAccounts(t *testing.T) {
	w := newWorld(t)
	for _, start := range []int{0, 60} {
		w.pay("V", "M1", 50_000, start)
		w.pay("M1", "M2", 49_000, start+5)
		w.pay("M2", "M3", 48_000, start+10)
		w.pay("M3", "NEW", 47_000, start+15)
	}
	w.must(w.known.Graph.AddPhone(ctx, "NEW", "PHONE"))
	w.must(w.known.Graph.AddPhone(ctx, "M1", "PHONE"))
	want := model.Ring{Members: []string{"M1", "M2", "M3"}, Kinds: []string{"fast money", "phone"}}
	if got := w.findings("NEW").Ring; !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestAListedAccountCountsAsReportedOnce(t *testing.T) {
	w := newWorld(t)
	w.must(w.known.Graph.AddOwner(ctx, "A", "BVN"))
	w.must(w.known.Graph.AddOwner(ctx, "B", "BVN"))
	w.must(w.services.Customers.Listed(ctx, "B", noon))
	w.must(w.services.Customers.Listed(ctx, "B", noon))
	if got := w.findings("B"); got.Reports != 0 || !got.Watchlisted {
		t.Errorf("listed account: %+v", got)
	}
	if got := w.findings("A").OwnerWithReported; got != 1 {
		t.Errorf("same owner: %d", got)
	}
	if got := answer[int](w)(w.known.Graph.AccountsHeld(ctx, "A")); got != 2 {
		t.Errorf("accounts held: %d", got)
	}
}

func TestClearingAVictimLeavesEveryoneElsesPhonesAlone(t *testing.T) {
	w := newWorld(t)
	for _, use := range [][2]string{{"MUM", "FAMILY"}, {"SON", "FAMILY"}, {"THIEF", "STOLEN"}, {"VICTIM", "STOLEN"}} {
		w.must(w.known.Graph.AddPhone(ctx, use[0], use[1]))
	}
	w.must(w.ClearVictim(ctx, "VICTIM", "THIEF", "STOLEN"))
	for account, want := range map[string]bool{"SON": true, "VICTIM": false, "THIEF": false} {
		if got := answer[bool](w)(w.known.Graph.SharesPhone(ctx, account)); got != want {
			t.Errorf("%s shares a phone: %v", account, got)
		}
	}
}

func TestOnlyTheLatestPaymentsCount(t *testing.T) {
	w := newWorld(t)
	for i := range 2 {
		w.pay("V", "OLD", 50_000, i*60)
		w.pay("OLD", "X", 48_000, i*60+5)
	}
	if !answer[bool](w)(w.MovesMoneyFast(ctx, "OLD")) {
		t.Fatal("should move money fast at first")
	}
	for i := range 50 {
		w.pay("OLD", "SHOP", 100, 5_000+i)
	}
	if answer[bool](w)(w.MovesMoneyFast(ctx, "OLD")) {
		t.Error("old payments still count")
	}
}

func TestNothingIsLostWhenTheGraphIsAskedByANewServer(t *testing.T) {
	w := newWorld(t)
	w.must(w.known.Graph.AddPhone(ctx, "A", "PHONE"))
	w.restart()
	w.must(w.known.Graph.AddPhone(ctx, "M", "PHONE"))
	for _, start := range []int{0, 60} {
		w.pay("V", "M", 50_000, start)
		w.restart()
		w.pay("M", "NEXT", 48_000, start+5)
	}
	w.report("M", "t1")
	w.restart()
	want := model.Findings{PhoneWithReported: 1, Ring: model.Ring{Members: []string{"M"}, Kinds: []string{"phone"}}}
	if got := w.findings("A"); !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
	if got := answer[[]string](w)(w.ReportedUsers(ctx, "PHONE", "A")); !reflect.DeepEqual(got, []string{"M"}) {
		t.Errorf("reported users: %v", got)
	}
	if got := answer[[]string](w)(w.ReportedUsers(ctx, "PHONE", "M")); len(got) != 0 {
		t.Errorf("the payer itself was named: %v", got)
	}
}

func TestReportsStillCountAfterAnHonestAnswer(t *testing.T) {
	w := newWorld(t)
	w.report("A", "t1")
	w.must(w.services.Customers.Listed(ctx, "A", noon))
	w.sign("A", model.SignDormant, "t2")
	w.must(w.services.Reviews.Answer(ctx, "A", model.Answer{Verdict: model.Honest, By: "Ngozi", At: noon, Note: "a shop"}))
	w.report("A", "t3")
	if got := w.findings("A"); got.Reports != 2 || !got.Watchlisted {
		t.Errorf("got %+v", got)
	}
}

// The first five by name are harmless, so only their order can show the others.
func TestTheMostSuspiciousNeighboursAreKept(t *testing.T) {
	w := newWorld(t)
	for _, name := range []string{"A", "B1", "B2", "B3", "B4", "B5", "Y", "Z"} {
		w.must(w.known.Graph.AddPhone(ctx, name, "PHONE"))
	}
	for _, start := range []int{0, 60} {
		w.pay("V", "Y", 50_000, start)
		w.pay("Y", "X", 48_000, start+5)
	}
	w.report("Z", "t1")
	got := w.findings("A")
	if got.PhoneWithReported != 1 || !reflect.DeepEqual(got.Ring.Members, []string{"Y", "Z"}) {
		t.Errorf("got %+v", got)
	}
}

func TestALoginAfterwardsConnectsTheVictimAgain(t *testing.T) {
	w := newWorld(t)
	for _, account := range []string{"THIEF", "VICTIM"} {
		w.must(w.known.Graph.AddPhone(ctx, account, "STOLEN"))
	}
	w.must(w.ClearVictim(ctx, "VICTIM", "THIEF", "STOLEN"))
	w.must(w.known.Graph.AddPhone(ctx, "VICTIM", "STOLEN"))
	if !answer[bool](w)(w.known.Graph.SharesPhone(ctx, "VICTIM")) {
		t.Error("the phone is not shared")
	}
}

func TestAnAccountWithTwoOwnersHoldsTheLargerNumber(t *testing.T) {
	w := newWorld(t)
	for _, held := range [][2]string{{"A", "ONE"}, {"A", "TWO"}, {"B", "TWO"}, {"C", "TWO"}, {"C", "TWO"}} {
		w.must(w.known.Graph.AddOwner(ctx, held[0], held[1]))
	}
	for account, want := range map[string]int{"A": 3, "B": 3, "D": 0} {
		if got := answer[int](w)(w.known.Graph.AccountsHeld(ctx, account)); got != want {
			t.Errorf("%s: got %d, want %d", account, got, want)
		}
	}
}

func TestOnlyMoneyPassedOnGoesIntoTheGraph(t *testing.T) {
	w := newWorld(t)
	w.pay("V", "M", 50_000, 0)
	w.pay("V", "SHOP", 50_000, 1)
	accounts := func() []string { return answer[[]string](w)(w.database.IDs(ctx, "MATCH (a:Account) RETURN a.id", nil)) }
	if got := accounts(); len(got) != 0 {
		t.Errorf("ordinary payments added %v", got)
	}
	w.pay("M", "NEXT", 48_000, 5)
	if got := accounts(); len(got) != 2 {
		t.Errorf("got %v", got)
	}
}
