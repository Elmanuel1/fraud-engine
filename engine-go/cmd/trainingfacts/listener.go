package main

import (
	"context"
	"time"

	"fraudengine/internal/bankfiles"
	"fraudengine/internal/service"
)

// listener tells the engine everything that happened, and keeps the facts of each payment that left the bank.
type listener struct {
	engine service.Services
	facts  *factsFile
}

func (l listener) Customer(ctx context.Context, c bankfiles.Customer) error {
	return l.engine.Customers.Add(ctx, c.Account, c.Profile, c.Owner)
}

func (l listener) Event(ctx context.Context, e bankfiles.Event) error {
	return e.Save(ctx, l.engine.Customers)
}

func (l listener) Reported(ctx context.Context, txn string, at time.Time) error {
	return l.engine.Payments.Reported(ctx, txn, at)
}

func (l listener) Listed(ctx context.Context, account string, at time.Time) error {
	return l.engine.Customers.Listed(ctx, account, at)
}

// Payment also asks about a payment that did not go through, because the engine can put its accounts on watch.
func (l listener) Payment(ctx context.Context, p bankfiles.Payment) error {
	if err := l.decide(ctx, p); err != nil || !p.Paid {
		return err
	}
	return l.engine.Payments.Record(ctx, p.Payment)
}

func (l listener) decide(ctx context.Context, p bankfiles.Payment) error {
	if !p.Leaves {
		return nil
	}
	_, facts, err := l.engine.Fraud.CheckWithFacts(ctx, p.Payment)
	if err != nil || !p.Paid {
		return err
	}
	return l.facts.add(p.Txn, facts)
}
