package rules

import (
	"fmt"

	"fraudengine/internal/model"
	"fraudengine/internal/model/settings"
)

// The phone a payment is made on.

type newPhone struct {
	settings.Timed
}

func (r newPhone) Check(c Outgoing) (model.Hit, bool) {
	added, found := c.Customer.History.WhenPhoneAdded(c.Payment.Device)
	if !found || !within(added, c.Payment.At, r.WithinHours) {
		return model.Hit{}, false
	}
	return model.Hit{Points: r.Points, Reason: "phone was added in the last " + last(r.WithinHours)}, true
}

// newPhoneAfterCap: a new phone can send little on its first day, so thieves wait for the second.
type newPhoneAfterCap struct {
	settings.NewPhoneAfterCap
	capHours int
}

func (r newPhoneAfterCap) Check(c Outgoing) (model.Hit, bool) {
	added, found := c.Customer.History.WhenPhoneAdded(c.Payment.Device)
	at := c.Payment.At
	justAfterCap := found && within(added, at, r.WithinHours) && !within(added, at, r.capHours)
	if !justAfterCap || float64(c.Payment.Amount) <= float64(r.OverBalancePercent)/100*float64(c.Payment.Balance) {
		return model.Hit{}, false
	}
	return model.Hit{Points: r.Points, Reason: fmt.Sprintf("large payment soon after a new phone's %d-hour cap ended", r.capHours)}, true
}

type reportedPhone struct {
	settings.Scored
}

func (r reportedPhone) Check(c ReportedUsers) (model.Hit, bool) {
	if len(c) == 0 {
		return model.Hit{}, false
	}
	return model.Hit{Points: r.Points, Reason: "phone is also used by a reported account"}, true
}
