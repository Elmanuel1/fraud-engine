// Package suspicion judges the accounts that the graph finds: which are suspicious, and which form a ring.
package suspicion

import (
	"cmp"
	"slices"

	"fraudengine/internal/model"
	"fraudengine/internal/model/settings"
)

// Limits are the settings that decide how far to look, and what is suspicious.
type Limits struct {
	RecentPayments, ConnectionsOfEachKind, LargestRing int

	SuspiciousPayments int
	ScoringPayments    int
	SharePercent       int // of the payments that arrived
}

func LimitsFrom(s settings.Settings) Limits {
	return Limits{RecentPayments: s.Graph.RecentPayments, ConnectionsOfEachKind: s.Graph.LinksOfEachKind, LargestRing: s.Graph.LargestRing,
		SuspiciousPayments: s.PassingOn.SuspiciousPayments, ScoringPayments: s.PassingOn.ScoringPayments, SharePercent: s.PassingOn.SharePercent}
}

// facts are what the bank saved about one account.
type facts struct {
	reports         int // by customers
	listed          bool
	passes, arrived int // among its latest payments
}

func factsFrom(latest []model.Movement, reports int, listed bool) facts {
	f := facts{reports: reports, listed: listed}
	for _, m := range latest {
		if m.PassedOn {
			f.passes++
		}
		if !m.Sent {
			f.arrived++
		}
	}
	return f
}

// reported is true for an account on the watchlist too.
func (f facts) reported() bool { return f.weight() > 0 }

// weight counts the watchlist as one more report.
func (f facts) weight() int {
	if f.listed {
		return f.reports + 1
	}
	return f.reports
}

func (f facts) movesFast(least, sharePercent int) bool {
	return f.passes >= least && f.passes*100 >= max(1, f.arrived)*sharePercent
}

// Accounts are those that came up in one question. Each is learned once, and all are then thrown away.
type Accounts struct {
	limits Limits
	about  map[string]facts
}

func NewAccounts(limits Limits) Accounts { return Accounts{limits, map[string]facts{}} }

// Unknown are the accounts that have not come up yet, each once.
func (a Accounts) Unknown(accounts []string) []string {
	unknown := slices.DeleteFunc(slices.Clone(accounts), func(id string) bool { _, known := a.about[id]; return known })
	slices.Sort(unknown)
	return slices.Compact(unknown)
}

// Learn takes in what was saved about an account.
func (a Accounts) Learn(id string, latest []model.Movement, reports int, listed bool) {
	a.about[id] = factsFrom(latest, reports, listed)
}

func (a Accounts) Reported(id string) bool { return a.about[id].reported() }

// MovesMoneyFast says whether most money that reaches the account soon leaves again.
func (a Accounts) MovesMoneyFast(id string) bool {
	return a.about[id].movesFast(a.limits.SuspiciousPayments, a.limits.SharePercent)
}

// Suspicious says whether an account was reported or passes most of its money on.
func (a Accounts) Suspicious(id string) bool { return a.Reported(id) || a.MovesMoneyFast(id) }

// Worst keeps the most suspicious accounts of each connection, so harmless ones cannot hide a bad one.
func (a Accounts) Worst(near model.Neighbours) model.Neighbours {
	for i, others := range near {
		slices.Sort(others)
		slices.SortStableFunc(others, func(x, y string) int { return a.compare(y, x) })
		near[i] = others[:min(len(others), a.limits.ConnectionsOfEachKind)]
	}
	return near
}

// compare puts reported accounts above those that only move money fast.
func (a Accounts) compare(one, other string) int {
	x, y := a.about[one], a.about[other]
	return cmp.Or(cmp.Compare(x.weight(), y.weight()), compareBool(a.MovesMoneyFast(one), a.MovesMoneyFast(other)),
		cmp.Compare(x.passes, y.passes), cmp.Compare(x.passes*max(1, y.arrived), y.passes*max(1, x.arrived)))
}

func compareBool(a, b bool) int {
	switch {
	case a == b:
		return 0
	case a:
		return 1
	}
	return -1
}

func (a Accounts) reportedAmong(accounts []string) (reported int) {
	for _, id := range accounts {
		if a.Reported(id) {
			reported++
		}
	}
	return reported
}

// Findings is everything the rules need to know about one account.
func (a Accounts) Findings(id string, near model.Neighbours, ring model.Ring) model.Findings {
	own := a.about[id]
	return model.Findings{
		Reports:                 own.reports,
		Watchlisted:             own.listed,
		MovesMoneyFast:          own.movesFast(a.limits.ScoringPayments, a.limits.SharePercent),
		PhoneWithReported:       a.reportedAmong(near[model.SamePhone]),
		OwnerWithReported:       a.reportedAmong(near[model.SameOwner]),
		MoneyFromReported:       a.reportedAmong(near[model.GotMoneyFrom]),
		DestinationWithReported: a.reportedAmong(near[model.SameDestination]),
		Ring:                    ring,
	}
}
