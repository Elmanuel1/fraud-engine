// Package rules decides what is suspicious. Start here: this file lists every rule.
// The rules themselves are in account.go, customer.go, payment.go and phone.go, by what they look at.
package rules

import (
	"fraudengine/internal/model"
	"fraudengine/internal/model/settings"
)

// Rulebook has the rules that are switched on, in the groups that are scored or counted together.
type Rulebook struct {
	// These add points to a payment
	Access        Group[Outgoing, model.Hit] // a new phone or password
	Control       Group[Outgoing, model.Hit] // somebody else may control the account
	Spending      Group[Outgoing, model.Hit] // where the money goes, and how much of it
	Amount        Group[Outgoing, model.Hit] // compared with the customer's usual payments
	ReportedPhone Group[ReportedUsers, model.Hit]
	Account       Group[model.Findings, model.Hit] // signs of a mule
	Watched       Group[OnWatch, model.Hit]

	// These put an account on watch, and add no points
	Ring       Group[model.Findings, model.Sign]
	Payer      Group[Scored, model.Sign]
	Warnings   Group[Incoming, model.Sign]
	Background Group[Incoming, model.Sign] // true of many honest people, so these count only next to a strong sign
}

func New(s settings.Settings) Rulebook {
	r, payment, incoming := s.Rules, s.SmallestPayment(), s.SmallestIncoming()
	return Rulebook{
		Access: group(
			newPhone{r.NewPhone},
			passwordReset{r.PasswordReset},
		),
		Control: groupFrom(payment,
			simSwap{r.SIMSwap},
			limitRaised{r.LimitRaised},
			newPhoneAfterCap{r.NewPhoneAfterCap, s.Country.NewPhoneCapHours},
			loanSentOut{r.LoanSentOut},
		),
		Spending: groupFrom(payment,
			newBeneficiary{r.NewBeneficiary},
			shareOfBalance{r.ShareOfBalance},
		),
		Amount:        groupFrom(payment, unusualAmount{r.UnusualAmount}),
		ReportedPhone: group(reportedPhone{r.ReportedPhone}),
		Account: group(
			reported{r.Reported},
			watchlist{r.Watchlist},
			phoneWithReported{r.PhoneWithReported},
			ownerWithReported{r.OwnerWithReported},
			moneyFromReported{r.MoneyFromReported},
			destinationWithReported{r.DestinationWithReported},
			movesMoneyFast{r.MovesMoneyFast, s.PassingOn.WithinHours},
		),
		Watched: group(watchedSender{r.WatchedSender}),

		Ring:  group(ring{r.Ring}),
		Payer: groupFrom(payment, riskyPayer{r.RiskyPayer}),
		Warnings: groupFrom(incoming,
			newAccountLargePayment{r.NewAccountLargePayment, s.Country},
			childOwner{r.ChildOwner, s.CustomerTypes.Business, s.Country.AdultYears},
			newAccountSharesPhone{r.NewAccountSharesPhone},
			dormant{r.Dormant},
		),
		Background: groupFrom(incoming,
			manyAccounts{r.ManyAccounts},
			outgrownStudent{r.OutgrownStudent, s.CustomerTypes.Student},
		),
	}
}
