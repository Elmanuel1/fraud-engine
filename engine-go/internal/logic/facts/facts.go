// Package facts describes a payment in numbers, from what happened before it. The learned model reads them.
package facts

import (
	"maps"
	"math"
	"time"

	"fraudengine/internal/logic/passing"
	"fraudengine/internal/logic/scoring"
	"fraudengine/internal/model"
	"fraudengine/internal/model/settings"
)

const day = 24 * time.Hour

// Maker makes the facts with one version of the settings.
type Maker struct {
	settings settings.Settings
	chains   passing.ChainLimits
}

func NewMaker(s settings.Settings) Maker { return Maker{s, passing.ChainLimitsFrom(s)} }

// Reach is how far back the recent payments of both accounts are needed.
func (m Maker) Reach() model.Reach {
	fast := time.Duration(m.settings.PassingOn.WithinHours) * time.Hour
	return model.Reach{Within: max(days(m.settings.PaymentHistory.Days), days(m.settings.MoneyTrail.Days), fast), Most: m.settings.PaymentHistory.MostPayments}
}

// Known is everything the facts about one payment are made of.
type Known struct {
	Payment  model.Payment
	Sender   model.Customer
	Around   model.Around
	Trail    *Trail
	Evidence model.Evidence
}

// Make gives {name: number}.
func (m Maker) Make(k Known) map[string]float64 {
	made := m.recent(k)
	for _, more := range []map[string]float64{
		m.chain(k), points(k.Evidence), m.customers(k),
		k.Trail.flows(sender, k.Payment.Source), k.Trail.flows(receiver, k.Payment.Dest),
		m.pattern(sender, k.Around.Sender, k.Payment.At), m.pattern(receiver, k.Around.Receiver, k.Payment.At),
	} {
		maps.Copy(made, more)
	}
	return made
}

// Example has every name, from a payment nobody knows anything about.
func (m Maker) Example() map[string]float64 {
	return m.Make(Known{Trail: m.NewTrail(model.Payment{}, model.Around{})})
}

func points(e model.Evidence) map[string]float64 {
	made := map[string]float64{}
	for name, hits := range map[string][]model.Hit{
		"phone": e.Access, "control": e.Control, "reported_phone": e.ReportedPhone, "spending": e.Spending, "amount": e.Amount,
		"receiver": e.Receiver, "sender": e.Sender,
	} {
		made["points: "+name] = float64(scoring.Total(hits))
	}
	return made
}

func (m Maker) customers(k Known) map[string]float64 {
	history, now := k.Sender.History, k.Payment.At
	reset, _ := model.Last[model.PasswordReset](history)
	swap, _ := model.Last[model.SIMSwapped](history)
	raised, _ := model.Last[model.LimitRaised](history)
	added, _ := model.LastWhere(history, func(b model.BeneficiaryAdded) bool { return b.Account == k.Payment.Dest })
	return map[string]float64{
		"days since password reset":    m.daysSince(reset.At, now),
		"days since SIM swap":          m.daysSince(swap.At, now),
		"days since limit raised":      m.daysSince(raised.At, now),
		"days since beneficiary added": m.daysSince(added.At, now),
		"sender account age":           age(k.Around.Sender.Profile, now),
		"receiver account age":         age(k.Around.Receiver.Profile, now),
		"accounts held by sender":      float64(k.Around.Sender.AccountsHeld),
		"accounts held by receiver":    float64(k.Around.Receiver.AccountsHeld),
		"sender on watchlist":          yes(k.Trail.known[k.Payment.Source].listed),
		"receiver on watchlist":        yes(k.Trail.known[k.Payment.Dest].listed),
	}
}

// daysSince stops counting at some point, which is also the answer for what never happened.
func (m Maker) daysSince(then, now time.Time) float64 {
	longest := float64(m.settings.PaymentHistory.LongAgoDays)
	if then.IsZero() {
		return longest
	}
	return min(longest, float64(now.Sub(then))/float64(day))
}

// age is in whole days, and -1 for an account at another bank.
func age(p model.Profile, now time.Time) float64 {
	if !p.IsOurs() {
		return -1
	}
	return math.Floor(float64(now.Sub(p.OpenedAt)) / float64(day))
}

func yes(is bool) float64 {
	if is {
		return 1
	}
	return 0
}

func days(number int) time.Duration { return time.Duration(number) * day }
