// Package passing works out whether money that arrived was passed on, and how far it has come.
package passing

import (
	"time"

	"fraudengine/internal/logic/exact"
	"fraudengine/internal/model"
	"fraudengine/internal/model/settings"
)

// ChainLimits say when a payment passes on money that arrived. All of them are inclusive.
type ChainLimits struct {
	Arrived      model.Reach
	LeastPercent int64 // of the money that arrived
	MostPercent  int64
}

func ChainLimitsFrom(s settings.Settings) ChainLimits {
	c := s.MoneyChain
	return ChainLimits{model.Reach{Within: time.Duration(c.WithinHours) * time.Hour, Most: c.MostPayments}, c.LeastPercent, c.MostPercent}
}

// Length counts how many times the money has moved on. Ada pays Bola: 1. Bola passes it to Chidi: 2.
func (l ChainLimits) Length(amount int64, arrived []model.Arrived) int {
	longest := 0
	for _, a := range arrived {
		if exact.ComparePercent(amount, l.LeastPercent, a.Amount) >= 0 && exact.ComparePercent(amount, l.MostPercent, a.Amount) <= 0 {
			longest = max(longest, a.ChainLength)
		}
	}
	return longest + 1
}
