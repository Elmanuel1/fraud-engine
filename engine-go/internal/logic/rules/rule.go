package rules

import "time"

// Rule looks at one case. It answers only when it applies.
type Rule[Case, Answer any] interface {
	IsOn() bool // the bank's own switch, in the rule's settings
	Check(Case) (Answer, bool)
}

// within says whether something happened less than this many hours ago. A zero time never happened.
func within(then, now time.Time, hours int) bool {
	return !then.IsZero() && now.Sub(then) < time.Duration(hours)*time.Hour
}

func days(number int) time.Duration { return time.Duration(number) * 24 * time.Hour }

// years are 365.25 days long.
func years(number int) time.Duration { return time.Duration(number) * (365*24 + 6) * time.Hour }
