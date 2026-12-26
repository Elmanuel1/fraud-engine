package rules

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"fraudengine/internal/model"
	"fraudengine/internal/model/settings"
)

// What the graph found about an account, and warning signs on it.

type reported struct {
	settings.Reported
}

func (r reported) Check(c model.Findings) (model.Hit, bool) {
	if c.Reports == 0 {
		return model.Hit{}, false
	}
	points := r.Points
	if c.Reports >= r.RepeatFrom {
		points = r.RepeatPoints
	}
	return model.Hit{Points: points, Reason: fmt.Sprintf("received %d payment(s) reported as fraud", c.Reports)}, true
}

type watchlist struct {
	settings.Scored
}

func (r watchlist) Check(c model.Findings) (model.Hit, bool) {
	if !c.Watchlisted {
		return model.Hit{}, false
	}
	return model.Hit{Points: r.Points, Reason: "is on the national fraud watchlist"}, true
}

type phoneWithReported struct {
	settings.Scored
}

func (r phoneWithReported) Check(c model.Findings) (model.Hit, bool) {
	if c.PhoneWithReported == 0 {
		return model.Hit{}, false
	}
	return model.Hit{Points: r.Points, Reason: fmt.Sprintf("shares a phone with %d reported account(s)", c.PhoneWithReported)}, true
}

type ownerWithReported struct {
	settings.Scored
}

func (r ownerWithReported) Check(c model.Findings) (model.Hit, bool) {
	if c.OwnerWithReported == 0 {
		return model.Hit{}, false
	}
	return model.Hit{Points: r.Points, Reason: fmt.Sprintf("has the same owner as %d reported account(s)", c.OwnerWithReported)}, true
}

type moneyFromReported struct {
	settings.Scored
}

func (r moneyFromReported) Check(c model.Findings) (model.Hit, bool) {
	if c.MoneyFromReported == 0 {
		return model.Hit{}, false
	}
	return model.Hit{Points: r.Points, Reason: fmt.Sprintf("was passed money by %d reported account(s)", c.MoneyFromReported)}, true
}

type destinationWithReported struct {
	settings.Scored
}

func (r destinationWithReported) Check(c model.Findings) (model.Hit, bool) {
	if c.DestinationWithReported == 0 {
		return model.Hit{}, false
	}
	reason := fmt.Sprintf("sends money on to the same place as %d reported account(s)", c.DestinationWithReported)
	return model.Hit{Points: r.Points, Reason: reason}, true
}

type movesMoneyFast struct {
	settings.Scored
	withinHours int
}

func (r movesMoneyFast) Check(c model.Findings) (model.Hit, bool) {
	if !c.MovesMoneyFast {
		return model.Hit{}, false
	}
	return model.Hit{Points: r.Points, Reason: "most money leaves within " + spell(r.withinHours) + " of arriving"}, true
}

// watchedSender takes extra care with money leaving soon after a warning sign.
type watchedSender struct {
	settings.WatchedSender
}

func (r watchedSender) Check(c OnWatch) (model.Hit, bool) {
	named := slices.ContainsFunc(c.Signs, func(sign string) bool { return slices.Contains(r.Signs, sign) })
	if !named || !within(c.From, c.At, r.WithinHours) {
		return model.Hit{}, false
	}
	return model.Hit{Points: r.Points, Reason: "sender had a warning sign in the last " + last(r.WithinHours)}, true
}

// ring never adds to a score.
type ring struct {
	settings.Ring
}

func (r ring) Check(c model.Findings) (model.Sign, bool) {
	members, kinds := c.Ring.Members, slices.Sorted(slices.Values(c.Ring.Kinds))
	if len(members) < r.LeastMembers || len(kinds) < r.LeastKindsOfLink {
		return model.Sign{}, false
	}
	reason := fmt.Sprintf("tied to %d other suspicious accounts by %s", len(members), strings.Join(kinds, " and "))
	return model.Sign{Kind: model.SignRing, Reason: reason}, true
}

type newAccountLargePayment struct {
	settings.NewAccountLargePayment
	country settings.Country
}

func (r newAccountLargePayment) Check(c Incoming) (model.Sign, bool) {
	if c.Payment.Amount < r.FromAmount*r.country.SmallUnits || c.Payment.At.Sub(c.Customer.OpenedAt) >= days(r.NewerThanDays) {
		return model.Sign{}, false
	}
	reason := fmt.Sprintf("received over %s%s within %s of opening", r.country.Currency, brief(r.FromAmount), span(r.NewerThanDays))
	return model.Sign{Kind: model.SignNewAccount, Reason: reason}, true
}

type newAccountSharesPhone struct {
	settings.NewAccountSharesPhone
}

func (r newAccountSharesPhone) Check(c Incoming) (model.Sign, bool) {
	if !c.SharesPhone || c.Payment.At.Sub(c.Customer.OpenedAt) >= days(r.NewerThanDays) {
		return model.Sign{}, false
	}
	return model.Sign{Kind: model.SignNewAccount, Reason: "new account shares a phone and received a large payment"}, true
}

type dormant struct {
	settings.Dormant
}

func (r dormant) Check(c Incoming) (model.Sign, bool) {
	if c.Payment.At.Sub(quietSince(c)) < days(r.QuietDays) {
		return model.Sign{}, false
	}
	return model.Sign{Kind: model.SignDormant, Reason: "dormant account received a large payment"}, true
}

// quietSince is the last payment, or else the earliest day from which we would have seen one.
func quietSince(c Incoming) time.Time {
	if !c.Customer.LastPayment.IsZero() {
		return c.Customer.LastPayment
	}
	if c.RecordsStart.After(c.Customer.OpenedAt) {
		return c.RecordsStart
	}
	return c.Customer.OpenedAt
}
