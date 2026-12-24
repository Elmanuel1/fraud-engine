package facts

import (
	"cmp"
	"slices"
	"testing"
	"time"

	"fraudengine/internal/model"
)

const sentTo, receivedFrom = "receiver sent to flagged, share in 3 steps", "receiver received from flagged, share in 3 steps"

type payment struct {
	from, to string
	naira    int64
}

type bank struct {
	payments []payment
	cases    map[string]*model.Case
}

func (b bank) paid(account string, way int) (all []model.Paid) {
	for _, one := range b.payments {
		if way == int(model.Out) && one.from == account {
			all = append(all, paid(one.to, one.naira, time.Hour))
		}
		if way == int(model.In) && one.to == account {
			all = append(all, paid(one.from, one.naira, time.Hour))
		}
	}
	return all
}

func (b bank) learn(trail *Trail) {
	signs := map[string]*model.Case{}
	for _, id := range trail.Unknown() {
		signs[id] = cmp.Or(b.cases[id], &model.Case{})
	}
	trail.Learn(signs)
}

func (b bank) add(trail *Trail) {
	next := model.PaidBy{{}, {}}
	for way, accounts := range trail.Further() {
		for _, id := range accounts {
			next[way][id] = b.paid(id, way)
		}
	}
	trail.Add(next)
}

// follow follows money from Bola in three steps, as the service does.
func (b bank) follow(t *testing.T) map[string]float64 {
	t.Helper()
	var around model.Around
	for way := range around.Receiver.Paid {
		around.Receiver.Paid[way] = b.paid("Bola", way)
	}
	trail := maker(t, nil).NewTrail(model.Payment{At: noon, Source: "Ada", Dest: "Bola"}, around)
	b.learn(trail)
	for range 2 {
		b.add(trail)
		b.learn(trail)
	}
	return trail.flows(receiver, "Bola")
}

func clue(kind string) *model.Case {
	return &model.Case{Considered: map[model.Clue]bool{{Kind: kind, ID: "1"}: true}}
}

func TestMoneyIsFollowedToSuspiciousAccounts(t *testing.T) {
	watched := &model.Case{Signs: []model.Sign{{Kind: model.SignRing}}}
	inReview := &model.Case{Signs: watched.Signs, ReviewAt: noon}
	for name, c := range map[string]struct {
		payments []payment
		bad      *model.Case // Dayo's
		out, in  float64
	}{
		"straight to a reported account":   {[]payment{{"Bola", "Dayo", 10}}, clue(model.SignReport), 1, 0},
		"a listed account counts the same": {[]payment{{"Bola", "Dayo", 10}}, clue(model.SignWatchlist), 1, 0},
		"in review":                        {[]payment{{"Bola", "Dayo", 10}}, inReview, 0.7, 0},
		"only watched":                     {[]payment{{"Bola", "Dayo", 10}}, watched, 0.3, 0},
		"nothing known":                    {[]payment{{"Bola", "Dayo", 10}}, nil, 0, 0},
		"a quarter of the money":           {[]payment{{"Bola", "Dayo", 25}, {"Bola", "a shop", 75}}, clue(model.SignReport), 0.25, 0},
		"two steps count half":             {[]payment{{"Bola", "Chidi", 10}, {"Chidi", "Dayo", 10}}, clue(model.SignReport), 0.5, 0},
		"three steps count a quarter":      {[]payment{{"Bola", "Chidi", 10}, {"Chidi", "Efe", 10}, {"Efe", "Dayo", 10}}, clue(model.SignReport), 0.25, 0},
		"four steps are too far":           {[]payment{{"Bola", "Chidi", 10}, {"Chidi", "Efe", 10}, {"Efe", "Femi", 10}, {"Femi", "Dayo", 10}}, clue(model.SignReport), 0, 0},
		"money that came from one":         {[]payment{{"Dayo", "Chidi", 10}, {"Chidi", "Bola", 10}}, clue(model.SignReport), 0, 0.5},
		"money going round in a circle":    {[]payment{{"Bola", "Chidi", 10}, {"Chidi", "Bola", 10}}, nil, 0, 0},
		"the way back is not counted":      {[]payment{{"Bola", "Chidi", 10}, {"Chidi", "Bola", 30}, {"Chidi", "Dayo", 10}}, clue(model.SignReport), 0.125, 0},
	} {
		got := bank{c.payments, map[string]*model.Case{"Dayo": c.bad}}.follow(t)
		if got[sentTo] != c.out || got[receivedFrom] != c.in {
			t.Errorf("%s: got %v", name, got)
		}
	}
}

func TestMoneyThatComesBackIsNotFollowedAgain(t *testing.T) {
	cases := map[string]*model.Case{"Bola": clue(model.SignReport)}
	if got := (bank{[]payment{{"Bola", "Chidi", 10}, {"Chidi", "Bola", 10}}, cases}).follow(t); got[sentTo] != 0 {
		t.Errorf("Bola sent money to itself: %v", got)
	}
}

func TestOnlyWhatIsNeededIsReadNext(t *testing.T) {
	m := maker(t, nil)
	out := []model.Paid{paid("too old", 1, 15*24*time.Hour), paid("Dayo", 1, 2*time.Hour), paid("Chidi", 1, time.Hour), paid("Chidi", 1, time.Hour)}
	trail := m.NewTrail(model.Payment{At: noon, Source: "Ada", Dest: "Bola"},
		model.Around{Sender: model.Party{Paid: [model.BothWays][]model.Paid{out, nil}}})
	if got := trail.Unknown(); !slices.Equal(got, []string{"Ada", "Bola", "Chidi", "Dayo"}) {
		t.Errorf("signs of %v", got)
	}
	trail.Learn(map[string]*model.Case{"Ada": {}, "Bola": {}, "Chidi": {}, "Dayo": clue(model.SignReport)})
	if got := trail.Further(); !slices.Equal(got[model.Out], []string{"Chidi"}) || len(got[model.In]) != 0 {
		t.Errorf("payments of %v", got)
	}
}

func TestOnlyTheLatestPaymentsAreFollowed(t *testing.T) {
	payments := []payment{{"Bola", "Dayo", 10}}
	for range 25 {
		payments = append(payments, payment{"Bola", "a shop", 10})
	}
	cases := map[string]*model.Case{"Dayo": clue(model.SignReport)}
	if got := (bank{payments, cases}).follow(t); got[sentTo] != 0 {
		t.Errorf("got %v", got)
	}
	if got := (bank{payments[:25], cases}).follow(t); got[sentTo] != 0.04 {
		t.Errorf("got %v", got)
	}
}
