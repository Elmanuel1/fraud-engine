package suspicion

import (
	"maps"
	"slices"

	"fraudengine/internal/model"
)

var wordings = [model.AllConnections]string{
	model.SamePhone:       "phone",
	model.SameOwner:       "same owner",
	model.GotMoneyFrom:    "fast money",
	model.SentMoneyTo:     "fast money",
	model.SameDestination: "same destination",
}

// Ring grows from one account to the next, going only through suspicious accounts.
type Ring struct {
	accounts       Accounts
	start          string
	members, kinds map[string]bool
}

func (a Accounts) NewRing(start string) Ring {
	return Ring{a, start, map[string]bool{}, map[string]bool{}}
}

// IsFull says whether to stop looking.
func (r Ring) IsFull() bool { return len(r.members) >= r.accounts.limits.LargestRing }

// Join adds the suspicious accounts among these to the ring, and returns those that were not in it yet.
func (r Ring) Join(near model.Neighbours) (joined []string) {
	for i, others := range near {
		for _, other := range others {
			if other == r.start || !r.accounts.Suspicious(other) {
				continue
			}
			r.kinds[wordings[i]] = true
			if !r.members[other] {
				r.members[other] = true
				joined = append(joined, other)
			}
		}
	}
	return joined
}

func (r Ring) Found() model.Ring {
	return model.Ring{Members: sorted(r.members), Kinds: sorted(r.kinds)}
}

func sorted(set map[string]bool) []string {
	return slices.AppendSeq(make([]string, 0, len(set)), slices.Values(slices.Sorted(maps.Keys(set))))
}
