// Package service runs the steps of everything the engine offers: read, work out, save. What it reads and saves goes
// through repository, and what it works out through logic.
package service

import (
	"context"

	"fraudengine/internal/model"
	"fraudengine/internal/model/settings"
	"fraudengine/internal/repository"
)

// Services share the settings in use, so they are not safe for use by several goroutines at once.
type Services struct {
	Fraud     *FraudService
	Payments  *PaymentService
	Customers *CustomerService
	Reviews   *ReviewService
}

// Open follows the settings the bank approves, and saves the payments that must wait for a person. Without a model, the
// rules decide alone.
func Open(ctx context.Context, known repository.Repositories, live LiveSettings, held Holding, m *model.Forest) (Services, error) {
	id, err := live.LiveID(ctx)
	if err != nil {
		return Services{}, err
	}
	s, err := live.InUse(ctx)
	if err != nil {
		return Services{}, err
	}
	now := &inUse{live: live, liveID: id, learned: m}
	if err := now.use(ctx, s); err != nil {
		return Services{}, err
	}
	return newServices(known, now, held), nil
}

// New is for a replay: its settings never change, and it saves no held payments.
func New(s settings.Settings, known repository.Repositories, m *model.Forest) Services {
	return newServices(known, &inUse{live: neverChanges{}, learned: m, choice: choose(s)}, notHeld{})
}

func newServices(known repository.Repositories, now *inUse, held Holding) Services {
	signs := &warningSigns{known.Reviews, known.Transactions, now}
	connections := &Connections{known.Payments, known.Reviews, known.Graph, now}
	return Services{
		Fraud:     &FraudService{now, known.Customers, signs, connections, held, &factFinder{now, known.Payments, known.Graph, signs}},
		Payments:  &PaymentService{now, known.Transactions, known.Payments, known.Customers, signs, connections},
		Customers: &CustomerService{now, known.Customers, known.Graph, signs},
		Reviews:   &ReviewService{signs, known.Payments},
	}
}
