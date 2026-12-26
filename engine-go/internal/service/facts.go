package service

import (
	"context"

	"fraudengine/internal/logic/facts"
	"fraudengine/internal/model"
	"fraudengine/internal/repository"
)

// factFinder reads what the learned model is told about a payment. Every number is read live, and nothing is remembered.
type factFinder struct {
	now      *inUse
	payments *repository.PaymentRepository
	graph    *repository.GraphRepository
	signs    *warningSigns
}

func (f *factFinder) facts(ctx context.Context, p model.Payment, sender model.Customer, found model.Evidence) (map[string]float64, error) {
	around, err := f.around(ctx, p)
	if err != nil {
		return nil, err
	}
	trail := f.now.facts.NewTrail(p, around)
	if err := f.follow(ctx, trail, p); err != nil {
		return nil, err
	}
	return f.now.facts.Make(facts.Known{Payment: p, Sender: sender, Around: around, Trail: trail, Evidence: found}), nil
}

func (f *factFinder) around(ctx context.Context, p model.Payment) (found model.Around, err error) {
	if found, err = f.payments.Around(ctx, p, f.now.facts.Reach(), f.now.chains.Arrived); err != nil {
		return found, err
	}
	if found.Sender.AccountsHeld, err = f.graph.AccountsHeld(ctx, p.Source); err != nil {
		return found, err
	}
	found.Receiver.AccountsHeld, err = f.graph.AccountsHeld(ctx, p.Dest)
	return found, err
}

// follow reads one step of the trail at a time, for all its accounts together.
func (f *factFinder) follow(ctx context.Context, trail *facts.Trail, p model.Payment) error {
	if err := f.learn(ctx, trail); err != nil {
		return err
	}
	for range f.now.settings.MoneyTrail.Steps - 1 {
		paid, err := f.payments.Paid(ctx, trail.Further(), p.At, trail.Reach())
		if err != nil {
			return err
		}
		trail.Add(paid)
		if err := f.learn(ctx, trail); err != nil {
			return err
		}
	}
	return nil
}

func (f *factFinder) learn(ctx context.Context, trail *facts.Trail) error {
	unknown := trail.Unknown()
	if len(unknown) == 0 {
		return nil
	}
	found, err := f.signs.read(ctx, unknown...)
	if err != nil {
		return err
	}
	trail.Learn(found)
	return nil
}
