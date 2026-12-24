// Package cases works out how an account with warning signs stands. A few signs put it on watch, and more send it to a
// person. Neither stops a payment.
package cases

import (
	"cmp"
	"slices"
	"time"

	"fraudengine/internal/model"
	"fraudengine/internal/model/settings"
)

// From works out a case from everything that was saved about the account.
func From(account string, saved model.CaseHistory, review settings.Review) *model.Case {
	c := &model.Case{Account: account, Considered: map[model.Clue]bool{}}
	// The answers come first: they say which signs still count.
	for _, one := range saved.Reviews {
		answered(c, one)
	}
	for _, sign := range saved.Signs {
		add(c, sign, review)
	}
	return c
}

// answered repeats what a saved review did to the case.
func answered(c *model.Case, saved model.SavedReview) {
	a := saved.Answer
	again := c.Verdict == model.Mule && a.Verdict == model.Mule
	c.Verdict = a.Verdict
	if saved.SentAt != nil {
		c.ReviewAt = *saved.SentAt
	}
	if saved.DecidedAt == nil {
		return
	}
	a.At = *saved.DecidedAt
	c.Answer = a
	if !again {
		c.Covered = saved.Covers
	}
	if a.Verdict == model.Honest {
		c.ReviewAt, c.Cleared = time.Time{}, saved.Covers
	}
}

// add repeats what a saved sign did to the case. After an honest answer, only later signs count.
func add(c *model.Case, s model.SavedSign, review settings.Review) {
	c.LastSign = s.ID
	if s.Standing == model.AsSign {
		c.Considered[model.Clue{Kind: s.Kind, ID: s.SeenIn}] = true
	}
	if s.Standing == model.AsSign && !c.Exists() {
		c.OpenedAt = s.At
	}
	if s.Standing == model.Remembered {
		c.Background = put(c.Background, s.Sign)
	}
	if s.Standing == model.Remembered || s.ID <= c.Cleared {
		return
	}
	c.Signs = put(c.Signs, s.Sign)
	if s.Standing == model.AsSign {
		see(c, s.At, s.Sign)
	}
	// A known mule is not sent to a person again, so no review was saved for it.
	if c.Verdict == model.Mule && s.ID > c.Covered {
		reviewIfEnough(c, review, s.At)
	}
}

// Kinds are the kinds of sign, for the rules.
func Kinds(c *model.Case) (kinds []string) {
	for _, sign := range c.Signs {
		kinds = append(kinds, sign.Kind)
	}
	return kinds
}

// Reported are the payments to this account that customers reported as fraud.
func Reported(c *model.Case) (payments []string) {
	for clue := range c.Considered {
		if clue.Kind == model.SignReport {
			payments = append(payments, clue.ID)
		}
	}
	return payments
}

// Knows says whether the same kind of sign was seen before in all of these.
func Knows(c *model.Case, kind string, seenIn []string) bool {
	return !slices.ContainsFunc(seenIn, func(id string) bool { return !c.Considered[model.Clue{Kind: kind, ID: id}] })
}

// MostMoneyFirst is the order in which a person looks at them.
func MostMoneyFirst(a, b *model.Case) int {
	return cmp.Or(cmp.Compare(b.Received, a.Received), cmp.Compare(a.Account, b.Account))
}

// see puts the account on watch, also after a person cleared it.
func see(c *model.Case, at time.Time, sign model.Sign) {
	c.Signs, c.WatchedFrom = put(c.Signs, sign), at
	if c.Verdict == model.Honest {
		c.Verdict = model.Open
	}
}

func hasStrongSign(c *model.Case, review settings.Review) bool {
	return slices.ContainsFunc(c.Signs, func(s model.Sign) bool { return slices.Contains(review.StrongSigns, s.Kind) })
}

// reviewIfEnough says whether a person must look now.
func reviewIfEnough(c *model.Case, review settings.Review, at time.Time) bool {
	if len(c.Signs) < review.SignsNeeded || !c.ReviewAt.IsZero() {
		return false
	}
	c.ReviewAt = at
	return c.Verdict != model.Mule
}

// OneOfEachKind keeps the latest reason for each kind of sign.
func OneOfEachKind(signs []model.Sign) (kept []model.Sign) {
	for _, sign := range signs {
		kept = put(kept, sign)
	}
	return kept
}

func put(signs []model.Sign, sign model.Sign) []model.Sign {
	place := slices.IndexFunc(signs, func(s model.Sign) bool { return s.Kind == sign.Kind })
	if place < 0 {
		return append(signs, sign)
	}
	signs[place] = sign
	return signs
}
