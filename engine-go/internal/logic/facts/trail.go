package facts

import (
	"slices"
	"strconv"

	"fraudengine/internal/logic/exact"
	"fraudengine/internal/model"
	"fraudengine/internal/model/settings"
)

// Trail is what was found while following money several steps from the two accounts of a payment. It is made for one
// payment, and then thrown away.
type Trail struct {
	limits settings.MoneyTrail
	parts  [model.BothWays]map[string][]part
	known  map[string]standing
	edge   [model.BothWays][]string // the accounts found in the last step
}

// part is how much of an account's money went to one other account, or came from it.
type part struct {
	other string
	share float64
}

// standing is how bad an account itself is known to be, from 0 to 1.
type standing struct {
	suspicion float64
	listed    bool
}

// NewTrail starts at the recent payments of both accounts.
func (m Maker) NewTrail(p model.Payment, around model.Around) *Trail {
	t := &Trail{limits: m.settings.MoneyTrail, known: map[string]standing{}}
	start := p.At.Add(-days(t.limits.Days))
	var paid model.PaidBy
	for way := range paid {
		t.parts[way], paid[way] = map[string][]part{}, map[string][]model.Paid{}
		for account, recent := range map[string][]model.Paid{p.Source: around.Sender.Paid[way], p.Dest: around.Receiver.Paid[way]} {
			recent = since(recent, start)
			paid[way][account] = recent[max(0, len(recent)-t.limits.Widest):]
		}
	}
	t.Add(paid)
	t.edge[model.Out] = append(t.edge[model.Out], p.Source, p.Dest) // their own signs are needed too
	return t
}

// Reach is how far back each further account is followed.
func (t *Trail) Reach() model.Reach {
	return model.Reach{Within: days(t.limits.Days), Most: t.limits.Widest}
}

// Unknown are the accounts whose warning signs must be read next.
func (t *Trail) Unknown() []string {
	return without(slices.Concat(t.edge[:]...), func(id string) bool { _, known := t.known[id]; return known })
}

// Learn takes in the warning signs of those accounts.
func (t *Trail) Learn(found map[string]*model.Case) {
	for id, c := range found {
		t.known[id] = t.standing(c)
	}
}

// standing still counts a report after a person called the account honest.
func (t *Trail) standing(c *model.Case) standing {
	reported, listed := false, false
	for clue := range c.Considered {
		reported, listed = reported || clue.Kind == model.SignReport, listed || clue.Kind == model.SignWatchlist
	}
	switch {
	case reported || listed:
		return standing{1, listed}
	case len(c.Signs) == 0:
		return standing{}
	case !c.ReviewAt.IsZero():
		return standing{float64(t.limits.InReviewPercent) / 100, false}
	}
	return standing{float64(t.limits.WatchedPercent) / 100, false}
}

// Further are the accounts whose payments must be read next. Past an account that is surely bad, nothing changes.
func (t *Trail) Further() (accounts [model.BothWays][]string) {
	for way, found := range t.edge {
		accounts[way] = without(found, func(id string) bool { _, read := t.parts[way][id]; return read || t.known[id].suspicion >= 1 })
	}
	return accounts
}

// Add takes in the payments of those accounts, which lead to the next ones.
func (t *Trail) Add(paid model.PaidBy) {
	for way, of := range paid {
		t.edge[way] = nil
		for account, latest := range of {
			t.parts[way][account] = parts(latest)
			for _, one := range t.parts[way][account] {
				t.edge[way] = append(t.edge[way], one.other)
			}
		}
	}
}

// parts are in the order in which the accounts first came up, because sums of fractions depend on the order.
func parts(paid []model.Paid) (all []part) {
	total, amounts := sum(paid), map[string]*exact.Total{}
	if total == 0 {
		return nil
	}
	for _, one := range paid {
		if _, found := amounts[one.Other]; !found {
			all = append(all, part{other: one.Other})
			amounts[one.Other] = &exact.Total{}
		}
		amounts[one.Other].Add(one.Amount)
	}
	for i := range all {
		all[i].share = share(amounts[all[i].other].Float(), total)
	}
	return all
}

func (t *Trail) flows(role, account string) map[string]float64 {
	made := map[string]float64{}
	for way, name := range followed {
		made[role+" "+name+" flagged, share in "+strconv.Itoa(t.limits.Steps)+" steps"] = t.flow(way, account, t.limits.Steps, []string{account})
	}
	return made
}

// flow is the share of an account's money that goes to suspicious accounts, or comes from them. It fades with each step.
func (t *Trail) flow(way int, account string, steps int, path []string) (risk float64) {
	for _, one := range t.parts[way][account] {
		if !slices.Contains(path, one.other) {
			risk += float64(one.share * t.worst(way, one.other, steps, path)) // float64 rounds here, as Python does
		}
	}
	return risk
}

func (t *Trail) worst(way int, account string, steps int, path []string) float64 {
	own := t.known[account].suspicion
	if steps == 1 || own >= 1 {
		return own
	}
	fade := float64(t.limits.FadePercent) / 100
	return max(own, fade*t.flow(way, account, steps-1, append(slices.Clone(path), account)))
}

// without gives each of the others once.
func without(accounts []string, known func(string) bool) []string {
	rest := slices.DeleteFunc(slices.Clone(accounts), known)
	slices.Sort(rest)
	return slices.Compact(rest)
}
