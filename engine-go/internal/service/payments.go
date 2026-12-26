package service

import (
	"context"
	"fmt"
	"slices"

	"fraudengine/internal/logic/cases"
	"fraudengine/internal/logic/passing"
	"fraudengine/internal/logic/rules"
	"fraudengine/internal/model"
	"fraudengine/internal/repository"
)

// PaymentService records what happened to payments.
type PaymentService struct {
	now          *inUse
	transactions repository.Transactions
	payments     *repository.PaymentRepository
	customers    *repository.CustomerRepository
	signs        *warningSigns
	connections  *Connections
}

// Record saves a payment that went through, in either direction. After an error, call it again: nothing counts twice.
func (s *PaymentService) Record(ctx context.Context, p model.Payment) error {
	s.now.follow(ctx)
	connects, saved, err := s.payments.Connects(ctx, p.Txn)
	if err == nil && !saved {
		connects, err = s.recordNew(ctx, p)
	}
	if err != nil || !connects {
		return err
	}
	// The graph comes last and goes by what was saved, so a second attempt completes the first.
	return s.connections.graph.AddPass(ctx, p.Source, p.Dest)
}

func (s *PaymentService) recordNew(ctx context.Context, p model.Payment) (passedOn bool, err error) {
	if passedOn, err = s.passesOn(ctx, p); err != nil {
		return false, err
	}
	with, err := s.sharedBy(ctx, p)
	if err != nil {
		return false, err
	}
	err = s.transactions.Run(ctx, func(tx repository.Tx) error { return s.save(ctx, tx, p, passedOn, with) })
	if err != nil {
		return false, fmt.Errorf("save payment %s: %w", p.Txn, err)
	}
	return passedOn, nil
}

// passesOn is never true for loans, and payments to shops and billers.
func (s *PaymentService) passesOn(ctx context.Context, p model.Payment) (passedOn bool, err error) {
	if !slices.Contains(model.QuickKinds, p.Kind) {
		return false, nil
	}
	return s.connections.PassesOn(ctx, p)
}

// save adds the payment and its warning signs together, going by what was known before it.
func (s *PaymentService) save(ctx context.Context, tx repository.Tx, p model.Payment, passedOn bool, with shared) error {
	before, err := s.payments.Before(ctx, tx, p, s.now.chains.Arrived)
	if err != nil {
		return err
	}
	added, err := s.payments.Add(ctx, tx, p, model.WorkedOut{
		PassedOn:    passedOn,
		NewPayer:    before.Between == 0,
		TimesUsual:  passing.TimesUsual(p.Amount, before.Sender.Sent, int64(s.now.settings.PaymentPattern.UsualAfterPayments)),
		ChainLength: s.now.chains.Length(p.Amount, before.Arrived),
	})
	if err != nil || !added {
		return err
	}
	return s.signs.saveIn(ctx, tx, s.warnings(p, before, with))
}

// shared is what the graph knows about the account that gets the money.
type shared struct {
	phone    bool
	accounts int // held by the same owner
}

// sharedBy asks the graph only about payments that the warning rules look at.
func (s *PaymentService) sharedBy(ctx context.Context, p model.Payment) (with shared, err error) {
	if p.Kind != model.Transfer || p.Amount < s.now.settings.SmallestIncoming() {
		return with, nil
	}
	if with.phone, err = s.connections.graph.SharesPhone(ctx, p.Dest); err != nil {
		return with, err
	}
	with.accounts, err = s.connections.graph.AccountsHeld(ctx, p.Dest)
	return with, err
}

// warnings are the signs on the account that got the money. Money always arrives: a sign only puts it on watch.
func (s *PaymentService) warnings(p model.Payment, before model.Before, with shared) model.News {
	news := model.News{Account: p.Dest, At: p.At, Payment: p.Txn}
	if p.Kind != model.Transfer || !before.Receiver.IsOurs() {
		return news
	}
	var signs []model.Sign
	if before.Sender.IsOurs() {
		signs = s.now.rules.Payer.Ask(rules.Scored{Payment: p, Points: s.now.behaviourPoints(p, before.Sender)})
	}
	c := rules.Incoming{Payment: p, Customer: before.Receiver, SharesPhone: with.phone, AccountsHeld: with.accounts,
		RecordsStart: before.RecordsStart}
	if !before.KnownPayer {
		signs = append(signs, cases.OneOfEachKind(s.now.rules.Warnings.Ask(c))...)
	}
	for _, sign := range signs {
		news.Signs = append(news.Signs, model.Seen{Sign: sign, In: []string{p.Txn}})
	}
	news.Background = s.now.rules.Background.Ask(c)
	return news
}
