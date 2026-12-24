package rules

import (
	"fmt"
	"slices"

	"fraudengine/internal/model"
	"fraudengine/internal/model/settings"
)

// What happened to a customer, and who the customer is.

type passwordReset struct {
	settings.Timed
}

func (r passwordReset) Check(c Outgoing) (model.Hit, bool) {
	reset, found := model.Last[model.PasswordReset](c.Customer.History)
	if !found || !within(reset.At, c.Payment.At, r.WithinHours) {
		return model.Hit{}, false
	}
	return model.Hit{Points: r.Points, Reason: "password was reset in the last " + last(r.WithinHours)}, true
}

type simSwap struct {
	settings.Timed
}

func (r simSwap) Check(c Outgoing) (model.Hit, bool) {
	swap, found := model.Last[model.SIMSwapped](c.Customer.History)
	if !found || !within(swap.At, c.Payment.At, r.WithinHours) {
		return model.Hit{}, false
	}
	return model.Hit{Points: r.Points, Reason: "SIM was swapped in the last " + last(r.WithinHours)}, true
}

type limitRaised struct {
	settings.Timed
}

func (r limitRaised) Check(c Outgoing) (model.Hit, bool) {
	raise, found := model.Last[model.LimitRaised](c.Customer.History)
	if !found || !within(raise.At, c.Payment.At, r.WithinHours) {
		return model.Hit{}, false
	}
	return model.Hit{Points: r.Points, Reason: "transfer limit was raised in the last " + last(r.WithinHours)}, true
}

type childOwner struct {
	settings.Switch
	business   []string
	adultYears int
}

func (r childOwner) Check(c Incoming) (model.Sign, bool) {
	born := c.Customer.Born
	if !slices.Contains(r.business, c.Customer.Segment) || born.IsZero() || c.Payment.At.Sub(born) >= years(r.adultYears) {
		return model.Sign{}, false
	}
	return model.Sign{Kind: model.SignChildOwner, Reason: fmt.Sprintf("business account whose owner is under %d", r.adultYears)}, true
}

type manyAccounts struct {
	settings.ManyAccounts
}

func (r manyAccounts) Check(c Incoming) (model.Sign, bool) {
	if c.AccountsHeld < r.FromAccounts {
		return model.Sign{}, false
	}
	return model.Sign{Kind: model.SignManyAccounts, Reason: fmt.Sprintf("owner holds %d accounts here", c.AccountsHeld)}, true
}

type outgrownStudent struct {
	settings.OutgrownStudent
	student []string
}

func (r outgrownStudent) Check(c Incoming) (model.Sign, bool) {
	since, limit := c.Customer.Born, r.FinishedByYears
	if since.IsZero() {
		since, limit = c.Customer.OpenedAt, r.AccountYears
	}
	if !slices.Contains(r.student, c.Customer.Segment) || c.Payment.At.Sub(since) <= years(limit) {
		return model.Sign{}, false
	}
	return model.Sign{Kind: model.SignOutgrown, Reason: "student account whose owner should have finished studying"}, true
}
