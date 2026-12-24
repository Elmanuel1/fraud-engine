package rules

// Group is the rules that are asked about the same case, in order.
type Group[Case, Answer any] struct {
	rules  []Rule[Case, Answer]
	covers func(Case) bool // nil covers every case
}

// group keeps the rules that are switched on.
func group[Case, Answer any](all ...Rule[Case, Answer]) (g Group[Case, Answer]) {
	for _, r := range all {
		if r.IsOn() {
			g.rules = append(g.rules, r)
		}
	}
	return g
}

type sized interface {
	size() int64
}

// groupFrom is asked only about payments of this amount or more.
func groupFrom[Case sized, Answer any](smallest int64, all ...Rule[Case, Answer]) Group[Case, Answer] {
	g := group(all...)
	g.covers = func(c Case) bool { return c.size() >= smallest }
	return g
}

// Ask returns what every rule that applies says about the case.
func (g Group[Case, Answer]) Ask(c Case) (answers []Answer) {
	if g.covers != nil && !g.covers(c) {
		return nil
	}
	for _, r := range g.rules {
		if answer, applies := r.Check(c); applies {
			answers = append(answers, answer)
		}
	}
	return answers
}
