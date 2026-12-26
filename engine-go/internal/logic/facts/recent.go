package facts

import (
	"maps"
	"math"
	"slices"
	"time"

	"fraudengine/internal/logic/exact"
	"fraudengine/internal/model"
)

// recent compares the payment with the sender's earlier ones, and sums up the latest payments of both accounts.
func (m Maker) recent(k Known) map[string]float64 {
	p, span, all := k.Payment, m.settings.PaymentHistory, k.Sender.Sent
	start := p.At.Add(-days(span.Days))
	out, into := since(k.Around.Sender.Paid[model.Out], start), since(k.Around.Sender.Paid[model.In], start)
	fast := m.settings.PassingOn.WithinHours
	made := map[string]float64{
		"amount":                                    m.size(float64(p.Amount)),
		"share of balance":                          float64(p.Amount) / float64(max(1, p.Balance)),
		"times usual amount":                        float64(p.Amount) / max(1, usual(p.Amount, all)),
		"times largest amount":                      float64(p.Amount) / float64(max(1, all.Largest)),
		"hour of day":                               float64(p.At.In(m.settings.Country.TimeZone.Location).Hour()),
		"is a transfer":                             yes(p.Kind == model.Transfer),
		"sender days since last payment":            m.daysSince(k.Around.Sender.LastPayment, p.At),
		"receiver days since last payment":          m.daysSince(k.Around.Receiver.LastPayment, p.At),
		"days since phone first seen":               m.daysSince(k.Around.PhoneSeen, p.At),
		"times paid this receiver":                  float64(k.Around.Between.Count),
		"total paid this receiver":                  m.size(float64(k.Around.Between.Total)),
		"sender payments in " + short(24*span.Days): float64(len(out)),
		"sender received in " + short(fast):         m.size(sum(since(k.Around.Sender.Paid[model.In], hoursBefore(p.At, fast)))),
	}
	brief, longer := span.ShortWindowHours, span.LongWindowHours
	theirs := k.Around.Receiver.Paid
	maps.Copy(made, m.summary("sender sent in "+short(brief), since(out, hoursBefore(p.At, brief))))
	for name, paid := range map[string][]model.Paid{"sender sent in ": out, "sender received in ": into,
		"receiver sent in ": theirs[model.Out], "receiver received in ": theirs[model.In]} {
		maps.Copy(made, m.summary(name+short(longer), since(paid, hoursBefore(p.At, longer))))
	}
	return made
}

func (m Maker) summary(name string, paid []model.Paid) map[string]float64 {
	return map[string]float64{
		name + ", count":  float64(len(paid)),
		name + ", sum":    m.size(sum(paid)),
		name + ", others": float64(others(paid)),
	}
}

// size makes the difference between 100 and 200 as large as between 1 million and 2 million.
func (m Maker) size(amount float64) float64 {
	return math.Log1p(max(0, amount) / float64(m.settings.Country.SmallUnits))
}

// usual is this amount itself for a first payment.
func usual(amount int64, sent model.Sent) float64 {
	if sent.Count == 0 {
		return float64(amount)
	}
	return float64(sent.Total) / float64(sent.Count)
}

func hoursBefore(now time.Time, hours int) time.Time {
	return now.Add(-time.Duration(hours) * time.Hour)
}

// since leaves out what is older than start. The payments are oldest first.
func since(paid []model.Paid, start time.Time) []model.Paid {
	first, _ := slices.BinarySearchFunc(paid, start, func(one model.Paid, at time.Time) int { return one.At.Compare(at) })
	return paid[first:]
}

func sum(paid []model.Paid) float64 {
	var total exact.Total
	for _, one := range paid {
		total.Add(one.Amount)
	}
	return total.Float()
}

// others counts the accounts on the other side.
func others(paid []model.Paid) int {
	different := map[string]bool{}
	for _, one := range paid {
		different[one.Other] = true
	}
	return len(different)
}
