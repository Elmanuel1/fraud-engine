package facts

import (
	"maps"
	"math"
	"slices"
	"testing"
	"time"

	"fraudengine/internal/logic/choices"
	"fraudengine/internal/model"
)

var noon = time.Date(2026, 8, 1, 12, 0, 0, 0, time.UTC)

const hour = time.Hour

func maker(t *testing.T, changes map[string]any) Maker {
	t.Helper()
	s, err := choices.WithChanges(changes)
	if err != nil {
		t.Fatal(err)
	}
	return NewMaker(s)
}

func section(name string, values map[string]any) map[string]any { return map[string]any{name: values} }

// paid is a payment so long before noon, in naira.
func paid(other string, naira int64, before time.Duration) model.Paid {
	return model.Paid{At: noon.Add(-before), Amount: naira * 100, Other: other, TimesUsual: 1}
}

func (k Known) made(m Maker) map[string]float64 {
	k.Payment.At, k.Payment.Source, k.Payment.Dest = noon, "Ada", "Bola"
	k.Trail = m.NewTrail(k.Payment, k.Around)
	return m.Make(k)
}

func check(t *testing.T, got, want map[string]float64) {
	t.Helper()
	for name, number := range want {
		if made, found := got[name]; !found || made != number {
			t.Errorf("%s: got %v (%v), want %v", name, made, found, number)
		}
	}
}

func TestAnAccountNobodyKnows(t *testing.T) {
	got := Known{Payment: model.Payment{Amount: 1_000_00}}.made(maker(t, nil))
	check(t, got, map[string]float64{
		"amount": math.Log1p(1_000), "share of balance": 1_000_00, "times usual amount": 1, "times largest amount": 1_000_00,
		"is a transfer": 0, "sender days since last payment": 30, "days since phone first seen": 30, "days since SIM swap": 30,
		"sender account age": -1, "receiver account age": -1, "chain length": 1, "sender longest chain in 3 days": 0,
		"receiver money in against before": 0, "receiver hours before money leaves": 72, "receiver sent to flagged, share in 3 steps": 0,
	})
	if len(got) != 70 {
		t.Errorf("got %d facts", len(got))
	}
}

func TestTheHourIsTheOneOnTheCustomersClock(t *testing.T) {
	for zone, want := range map[string]float64{"Africa/Lagos": 13, "UTC": 12, "Asia/Tokyo": 21} {
		got := Known{}.made(maker(t, section("country", map[string]any{"time_zone": zone})))
		check(t, got, map[string]float64{"hour of day": want})
	}
}

func TestEveryWindowIncludesItsFirstMoment(t *testing.T) {
	const day, moment = 24 * hour, time.Second
	sent := []model.Paid{paid("Chidi", 1, 7*day+moment), paid("Chidi", 1, 7*day), paid("Chidi", 1, day+moment), paid("Chidi", 1, day),
		paid("Dayo", 1, hour+moment), paid("Dayo", 3, hour)}
	got := []model.Paid{paid("Chidi", 1, 3*hour+moment), paid("Chidi", 9, 3*hour)}
	k := Known{Around: model.Around{Sender: model.Party{Paid: [model.BothWays][]model.Paid{sent, got}}}}
	check(t, k.made(maker(t, nil)), map[string]float64{
		"sender payments in 7 days": 5, "sender sent in 1 day, count": 3, "sender sent in 1 day, others": 2,
		"sender sent in 1 hour, count": 1, "sender sent in 1 hour, sum": math.Log1p(3), "sender received in 3 hours": math.Log1p(9),
	})
}

func TestWhatTheSenderDidBefore(t *testing.T) {
	var history model.History
	for _, event := range []model.Event{model.SIMSwapped{At: noon.Add(-12 * hour)}, model.PasswordReset{At: noon.Add(-24 * hour)},
		model.LimitRaised{At: noon.AddDate(-1, 0, 0)}, model.BeneficiaryAdded{At: noon.Add(-48 * hour), Account: "Bola"}, model.BeneficiaryAdded{At: noon, Account: "Chidi"}} {
		history.Add(event)
	}
	k := Known{
		Payment:  model.Payment{Amount: 400, Balance: 1_600, Kind: model.Transfer},
		Sender:   model.Customer{Sent: model.Sent{Count: 4, Total: 800, Largest: 500}, History: history},
		Evidence: model.Evidence{Access: []model.Hit{{Points: 20}, {Points: 5}}, Receiver: []model.Hit{{Points: 35}}},
		Around: model.Around{Between: model.Sent{Count: 2, Total: 300}, PhoneSeen: noon.Add(-36 * hour),
			Sender:   model.Party{Profile: model.Profile{OpenedAt: noon.Add(-47 * hour)}, LastPayment: noon.Add(-6 * hour), AccountsHeld: 3},
			Receiver: model.Party{Profile: model.Profile{OpenedAt: noon.Add(hour)}}},
	}
	check(t, k.made(maker(t, nil)), map[string]float64{
		"share of balance": 0.25, "times usual amount": 2, "times largest amount": 0.8, "is a transfer": 1, "times paid this receiver": 2,
		"total paid this receiver": math.Log1p(3), "days since phone first seen": 1.5, "sender days since last payment": 0.25,
		"days since SIM swap": 0.5, "days since password reset": 1, "days since limit raised": 30, "days since beneficiary added": 2,
		"sender account age": 1, "receiver account age": -1, "accounts held by sender": 3, "points: phone": 25, "points: receiver": 35,
	})
}

func TestTheChainOfBothAccounts(t *testing.T) {
	k := Known{Payment: model.Payment{Amount: 95_00}, Around: model.Around{
		Sender:   model.Party{Arrived: []model.Arrived{{Amount: 100_00, ChainLength: 2}, {Amount: 900_00, ChainLength: 5}}},
		Receiver: model.Party{Arrived: []model.Arrived{{Amount: 1, ChainLength: 1}}}}}
	check(t, k.made(maker(t, nil)), map[string]float64{
		"chain length": 3, "sender longest chain in 3 days": 5, "receiver longest chain in 3 days": 1})
}

// A mule: four people who never paid it before send money, and it leaves again in similar amounts.
func TestThePatternOfAMule(t *testing.T) {
	const day = 24 * hour
	in := []model.Paid{paid("a friend", 1_100, 5*day), paid("an uncle", 1_100, 3*day), paid("Chidi", 100, 10*hour), paid("Dayo", 100, 8*hour),
		paid("Efe", 100, 6*hour), paid("Femi", 700, 5*hour)}
	for i := 2; i < len(in); i++ {
		in[i].NewPayer = i < 5
	}
	in[5].TimesUsual, in[4].TimesUsual = 6, 5
	out := []model.Paid{paid("X", 1, 3*day), paid("X", 95, 10*hour), paid("Y", 100, 7*hour), paid("Z", 105, 5*hour), paid("Z", 300, 4*hour)}
	k := Known{Around: model.Around{Receiver: model.Party{Paid: [model.BothWays][]model.Paid{out, in}}}}
	m := maker(t, map[string]any{"payment_pattern": map[string]any{"steadying_amount": int64(400), "far_above_usual_times": int64(5), "similar_size_percent": int64(5)}})
	check(t, k.made(m), map[string]float64{
		"receiver new payers in 3 days": 3, "receiver money from new payers": 0.3, "receiver money in against before": 1,
		"receiver payers paying far above usual": 1, "receiver money far above payers' usual": 0.7,
		"receiver hours before money leaves": 1, "receiver money gone in 3 hours": 0.505,
		"receiver payments out of similar size": 2, "receiver places money went": 3, "sender places money went": 0,
	})
}

func TestMoneyGoneSoonLeftWithinThreeHours(t *testing.T) {
	in := []model.Paid{paid("Chidi", 100, 10*hour)}
	for name, c := range map[string]struct {
		out           []model.Paid
		gone, similar float64
	}{
		"nothing left":          {nil, 0, 0},
		"one payment":           {[]model.Paid{paid("X", 40, 8*hour)}, 0.4, 0},
		"exactly three hours":   {[]model.Paid{paid("X", 40, 8*hour), paid("X", 40, 7*hour)}, 0.8, 2},
		"more than three hours": {[]model.Paid{paid("X", 40, 8*hour), paid("X", 40, 7*hour-time.Second)}, 0.4, 2},
	} {
		got := Known{Around: model.Around{Receiver: model.Party{Paid: [model.BothWays][]model.Paid{c.out, in}}}}.made(maker(t, nil))
		if got["receiver money gone in 3 hours"] != c.gone || got["receiver payments out of similar size"] != c.similar {
			t.Errorf("%s: got %v and %v", name, got["receiver money gone in 3 hours"], got["receiver payments out of similar size"])
		}
	}
}

func TestTheExampleHasEveryName(t *testing.T) {
	m := maker(t, nil)
	made := Known{Payment: model.Payment{At: noon, Source: "Ada", Dest: "Bola"}}.made(m)
	if got, want := slices.Sorted(maps.Keys(m.Example())), slices.Sorted(maps.Keys(made)); len(want) != 70 || !slices.Equal(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestMoneyThatLeftIsMatchedWithOnlyOnePaymentThatArrived(t *testing.T) {
	in := []model.Paid{paid("Ada", 100, 10*hour), paid("Bola", 100, 9*hour+30*time.Minute)}
	for name, c := range map[string]struct {
		out  []model.Paid
		gone float64
	}{
		"as much as one of them":      {[]model.Paid{paid("X", 100, 9*hour)}, 0.5},
		"one and a half":              {[]model.Paid{paid("X", 150, 9*hour)}, 0.75},
		"both, in two payments":       {[]model.Paid{paid("X", 100, 9*hour), paid("X", 100, 8*hour)}, 1},
		"the second too late":         {[]model.Paid{paid("X", 100, 9*hour), paid("X", 100, 6*hour)}, 0.5},
		"more than what just arrived": {[]model.Paid{paid("X", 300, 9*hour)}, 1},
	} {
		around := model.Around{Receiver: model.Party{Paid: [model.BothWays][]model.Paid{c.out, in}}}
		got := Known{Around: around}.made(maker(t, nil))
		if got["receiver money gone in 3 hours"] != c.gone {
			t.Errorf("%s: got %v", name, got["receiver money gone in 3 hours"])
		}
		if c.out[0].Amount < 100_00 || in[0].Amount != 100_00 {
			t.Errorf("%s: the saved payments changed", name)
		}
	}
}

func TestSumsLargerThanAnInt64(t *testing.T) {
	in := []model.Paid{paid("Ada", 0, 2*hour), paid("Bola", 0, hour)}
	in[0].Amount, in[1].Amount = math.MaxInt64, math.MaxInt64
	got := Known{Around: model.Around{Receiver: model.Party{Paid: [model.BothWays][]model.Paid{nil, in}}}}.made(maker(t, nil))
	if want := math.Log1p(math.Pow(2, 64) / 100); got["receiver received in 1 day, sum"] != want {
		t.Errorf("got %v, want %v", got["receiver received in 1 day, sum"], want)
	}
}

func TestMoneyThatArrivedIsReadForAsLongAsTheLongestWindow(t *testing.T) {
	m := maker(t, map[string]any{"passing_on": map[string]any{"within_hours": int64(600)}})
	if got := m.Reach().Within; got != 600*hour {
		t.Errorf("reads back %v", got)
	}
	in := []model.Paid{paid("Ada", 100, 8*24*hour)}
	got := Known{Around: model.Around{Sender: model.Party{Paid: [model.BothWays][]model.Paid{in, in}}}}.made(m)
	if got["sender received in 25 days"] == 0 || got["sender payments in 7 days"] != 0 {
		t.Errorf("got %v and %v", got["sender received in 25 days"], got["sender payments in 7 days"])
	}
}
