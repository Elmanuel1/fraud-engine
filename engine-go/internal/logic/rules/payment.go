package rules

import (
	"fmt"

	"fraudengine/internal/logic/exact"
	"fraudengine/internal/model"
	"fraudengine/internal/model/settings"
)

// The payment itself: how large it is and where it goes.

type loanSentOut struct {
	settings.LoanSentOut
}

func (r loanSentOut) Check(c Outgoing) (model.Hit, bool) {
	loan, found := model.Last[model.LoanTaken](c.Customer.History)
	if !found || !within(loan.At, c.Payment.At, r.WithinHours) || exact.ComparePercent(c.Payment.Amount, r.LoanPercent, loan.Amount) < 0 {
		return model.Hit{}, false
	}
	return model.Hit{Points: r.Points, Reason: "sends out a loan taken in the last " + last(r.WithinHours)}, true
}

type newBeneficiary struct {
	settings.Timed
}

func (r newBeneficiary) Check(c Outgoing) (model.Hit, bool) {
	added, found := model.LastWhere(c.Customer.History, func(b model.BeneficiaryAdded) bool { return b.Account == c.Payment.Dest })
	if !found || !within(added.At, c.Payment.At, r.WithinHours) {
		return model.Hit{}, false
	}
	return model.Hit{Points: r.Points, Reason: "beneficiary was just added"}, true
}

type shareOfBalance struct {
	settings.ShareOfBalance
}

func (r shareOfBalance) Check(c Outgoing) (model.Hit, bool) {
	share := float64(c.Payment.Amount) / float64(max(1, c.Payment.Balance))
	if share <= float64(r.OverPercent)/100 {
		return model.Hit{}, false
	}
	points := r.Points
	if share > float64(r.LargeOverPercent)/100 {
		points = r.LargePoints
	}
	return model.Hit{Points: points, Reason: fmt.Sprintf("sends %.0f%% of the balance", min(share, 1)*100)}, true
}

type unusualAmount struct {
	settings.UnusualAmount
}

func (r unusualAmount) Check(c Outgoing) (model.Hit, bool) {
	customer := c.Customer
	if customer.Payments < r.AfterPayments ||
		float64(c.Payment.Amount) <= exact.Product(int64(r.TimesUsual), customer.Total)/float64(customer.Payments) {
		return model.Hit{}, false
	}
	return model.Hit{Points: r.Points, Reason: "more than " + words(r.TimesUsual) + " times the usual amount"}, true
}

// riskyPayer: a payment that is unusual for the customer making it is a warning about the account it goes to.
type riskyPayer struct {
	settings.RiskyPayer
}

func (r riskyPayer) Check(c Scored) (model.Sign, bool) {
	if c.Points < r.FromPoints {
		return model.Sign{}, false
	}
	return model.Sign{Kind: model.SignRiskyPayer, Reason: "received a payment that was unusual for its sender"}, true
}
