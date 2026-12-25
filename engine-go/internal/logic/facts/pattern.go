package facts

import (
	"math"
	"slices"
	"time"

	"fraudengine/internal/logic/exact"
	"fraudengine/internal/model"
)

// pattern describes how money came to an account and left it in the last few days.
func (m Maker) pattern(role string, account model.Party, now time.Time) map[string]float64 {
	look, start := m.settings.PaymentPattern, now.Add(-days(m.settings.PaymentPattern.Days))
	received := since(account.Paid[model.In], now.Add(-days(m.settings.MoneyTrail.Days)))
	lately, out := after(received, start), after(account.Paid[model.Out], start)
	before := received[:len(received)-len(lately)]
	fresh := only(lately, func(one model.Paid) bool { return one.NewPayer })
	large := only(lately, func(one model.Paid) bool { return one.TimesUsual > float64(look.FarAboveUsualTimes) })
	fast := m.settings.PassingOn.WithinHours
	money := sum(lately)
	return map[string]float64{
		role + " new payers in " + short(24*look.Days): float64(others(fresh)),
		role + " money from new payers":                share(sum(fresh), money),
		role + " money in against before":              money / m.expected(sum(before)),
		role + " payers paying far above usual":        float64(others(large)),
		role + " money far above payers' usual":        share(sum(large), money),
		role + " hours before money leaves":            waits(lately, out, 24*float64(look.Days)),
		role + " money gone in " + short(fast):         share(passedOn(lately, out, time.Duration(fast)*time.Hour), money),
		role + " payments out of similar size":         float64(similar(out, float64(look.SimilarSizePercent)/100)),
		role + " places money went":                    float64(others(out)),
	}
}

// expected is what usually arrives in the last few days, going by the days before. A small amount on top keeps an
// account that got nearly nothing before from looking extreme.
func (m Maker) expected(before float64) float64 {
	lately, all := m.settings.PaymentPattern.Days, m.settings.MoneyTrail.Days
	steadying := m.settings.PaymentPattern.SteadyingAmount * m.settings.Country.SmallUnits
	// float64 around the product keeps Go from rounding once where Python rounds twice.
	return float64(before*(float64(lately)/float64(all-lately))) + float64(steadying)
}

// waits says how many hours money usually stays.
func waits(lately, out []model.Paid, never float64) float64 {
	var hours []float64
	for _, one := range lately {
		out = after(out, one.At)
		if len(out) == 0 {
			break
		}
		hours = append(hours, float64(out[0].At.Sub(one.At))/float64(time.Hour))
	}
	if len(hours) == 0 {
		return never
	}
	return median(hours)
}

// passedOn is how much of the money that arrived left again soon. Money that left is matched once, oldest first.
func passedOn(arrived, out []model.Paid, soon time.Duration) float64 {
	var passed exact.Total
	out = slices.Clone(out)
	for _, one := range arrived {
		out = after(out, one.At)
		for one.Amount > 0 && len(out) > 0 && !out[0].At.After(one.At.Add(soon)) {
			part := min(one.Amount, out[0].Amount)
			passed.Add(part)
			one.Amount -= part
			out[0].Amount -= part
			if out[0].Amount == 0 {
				out = out[1:]
			}
		}
	}
	return passed.Float()
}

// similar counts the payments near the middle size. One payment alone is not similar to anything.
func similar(out []model.Paid, within float64) (count int) {
	if len(out) < 2 {
		return 0
	}
	sizes := make([]float64, len(out))
	for i, one := range out {
		sizes[i] = float64(one.Amount)
	}
	middle := median(sizes)
	for _, size := range sizes {
		if math.Abs(size-middle) <= within*middle {
			count++
		}
	}
	return count
}

func median(numbers []float64) float64 {
	slices.Sort(numbers)
	middle := len(numbers) / 2
	if len(numbers)%2 == 1 {
		return numbers[middle]
	}
	return (numbers[middle-1] + numbers[middle]) / 2
}

// after leaves out what is not later than start.
func after(paid []model.Paid, start time.Time) []model.Paid { return since(paid, start.Add(1)) }

func only(paid []model.Paid, fits func(model.Paid) bool) (kept []model.Paid) {
	for _, one := range paid {
		if fits(one) {
			kept = append(kept, one)
		}
	}
	return kept
}

func share(part, whole float64) float64 {
	if whole == 0 {
		return 0
	}
	return part / whole
}
