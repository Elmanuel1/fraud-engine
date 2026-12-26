package service

import (
	"fraudengine/internal/logic/rules"
	"fraudengine/internal/logic/scoring"
	"fraudengine/internal/model"
)

// behaviour is the evidence that needs only the payment and the customer who makes it.
func (c choice) behaviour(p model.Payment, sender model.Customer) model.Evidence {
	asked := rules.Outgoing{Payment: p, Customer: sender}
	return model.Evidence{
		Access:   c.rules.Access.Ask(asked),
		Control:  c.rules.Control.Ask(asked),
		Spending: c.rules.Spending.Ask(asked),
		Amount:   c.rules.Amount.Ask(asked),
	}
}

// behaviourPoints leaves out signs of control when there are too few to stop a payment.
func (c choice) behaviourPoints(p model.Payment, sender model.Customer) int {
	found := c.behaviour(p, sender)
	if len(found.Control) < c.settings.Combining.ControlSignsToStop {
		found.Control = nil
	}
	return scoring.Total(found.Access) + scoring.Total(found.Control) + scoring.Total(found.Spending) + scoring.Total(found.Amount)
}
