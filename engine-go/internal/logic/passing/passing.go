package passing

import (
	"time"

	"fraudengine/internal/logic/exact"
	"fraudengine/internal/model"
	"fraudengine/internal/model/settings"
)

// Limits are the settings that say when money was passed on quickly.
type Limits struct {
	Within   time.Duration // money that arrives and leaves within this time was passed on
	Smallest int64         // in the small unit of the currency
	Percent  int64         // of the money that arrived
}

func LimitsFrom(s settings.Settings) Limits {
	return Limits{Within: time.Duration(s.PassingOn.WithinHours) * time.Hour, Smallest: s.PassingOn.LeastAmount * s.Country.SmallUnits,
		Percent: s.PassingOn.LeastPercent}
}

// PassesOn says whether a payment passes on money that had just arrived, going by the payer's latest payments.
func (l Limits) PassesOn(p model.Payment, latest []model.Movement) bool {
	for _, m := range latest {
		if !m.Sent && !m.At.After(p.At) && p.At.Sub(m.At) < l.Within && p.Amount <= m.Amount && exact.ComparePercent(p.Amount, l.Percent, m.Amount) >= 0 {
			return true
		}
	}
	return false
}

// TimesUsual compares an amount with the average of the payments before it. It is 1 when nobody knows what is usual.
func TimesUsual(amount int64, sent model.Sent, afterPayments int64) float64 {
	if sent.Count < afterPayments || sent.Total == 0 {
		return 1
	}
	return exact.Product(amount, sent.Count) / float64(sent.Total)
}
