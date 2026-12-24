package service

import (
	"context"
	"errors"
	"time"

	"fraudengine/internal/logic/cases"
	"fraudengine/internal/logic/learned"
	"fraudengine/internal/logic/rules"
	"fraudengine/internal/model"
	"fraudengine/internal/model/settings"
	"fraudengine/internal/repository"
)

// FraudService says whether a payment is safe.
type FraudService struct {
	now         *inUse
	customers   *repository.CustomerRepository
	signs       *warningSigns
	connections *Connections
	held        Holding
	facts       *factFinder
}

// Holding keeps payments until a person decides.
type Holding interface {
	Hold(ctx context.Context, p model.Payment, d model.Decision, chosen settings.Settings) error
}

type notHeld struct{}

func (notHeld) Hold(context.Context, model.Payment, model.Decision, settings.Settings) error {
	return nil
}

// Check says what the bank should do with a payment, before the money leaves. After an error, the payment must not go.
func (f *FraudService) Check(ctx context.Context, p model.Payment) (model.Decision, error) {
	if f.now.learned != nil {
		decision, _, err := f.CheckWithFacts(ctx, p)
		return decision, err
	}
	f.now.follow(ctx)
	found, _, err := f.evidence(ctx, p)
	if err != nil {
		return model.Decision{}, err
	}
	decision := f.now.judge.Decide(found)
	return decision, f.hold(ctx, p, decision)
}

// CheckWithFacts also gives the numbers that describe the payment to the learned model. It decides as Check does.
func (f *FraudService) CheckWithFacts(ctx context.Context, p model.Payment) (model.Decision, map[string]float64, error) {
	f.now.follow(ctx)
	found, sender, err := f.evidence(ctx, p)
	if err != nil {
		return model.Decision{}, nil, err
	}
	facts, err := f.facts.facts(ctx, p, sender, found)
	if err != nil {
		return model.Decision{}, nil, err
	}
	decision, err := f.decide(ctx, p, found, facts)
	if err != nil {
		return model.Decision{}, nil, err
	}
	return decision, facts, f.hold(ctx, p, decision)
}

// decide lets the learned model, when there is one, change what the rules say.
func (f *FraudService) decide(ctx context.Context, p model.Payment, found model.Evidence, facts map[string]float64) (model.Decision, error) {
	decision := f.now.judge.Decide(found)
	if f.now.learned == nil {
		return decision, nil
	}
	probability, err := learned.Probability(f.now.learned, facts)
	if err != nil {
		return decision, err
	}
	inReview := false
	if f.now.judge.IsDoubtedRefusal(decision, probability) {
		inReview, err = f.signs.reviews.ShowDoubted(ctx, p)
	}
	return f.now.judge.WithModel(decision, probability, inReview), err
}

// hold saves a payment that must wait for a person. Asking about the same payment twice saves it once.
func (f *FraudService) hold(ctx context.Context, p model.Payment, d model.Decision) error {
	if d.Action != model.Hold {
		return nil
	}
	err := f.held.Hold(ctx, p, d, f.now.settings)
	if errors.Is(err, model.ErrAlreadyHeld) {
		return nil
	}
	return err
}

// evidence asks every rule that scores about one payment. It also puts both accounts on watch if they are in a ring.
func (f *FraudService) evidence(ctx context.Context, p model.Payment) (found model.Evidence, customer model.Customer, err error) {
	sender, err := f.connections.Findings(ctx, p.Source)
	if err != nil {
		return found, customer, err
	}
	receiver, err := f.receiver(ctx, p)
	if err != nil {
		return found, customer, err
	}
	onPhone, err := f.connections.ReportedUsers(ctx, p.Device, p.Source)
	if err != nil {
		return found, customer, err
	}
	customer, err = f.customers.Sender(ctx, p)
	if err != nil {
		return found, customer, err
	}
	watched, err := f.signs.read(ctx, p.Source, p.Dest)
	if err != nil {
		return found, customer, err
	}
	if err := errors.Join(f.watchRing(ctx, watched[p.Dest], p.At, receiver), f.watchRing(ctx, watched[p.Source], p.At, sender)); err != nil {
		return found, customer, err
	}
	found = f.now.behaviour(p, customer)
	from := watched[p.Source]
	found.Sender = f.now.rules.Watched.Ask(rules.OnWatch{At: p.At, Signs: cases.Kinds(from), From: from.WatchedFrom})
	found.Receiver = f.about("receiver", receiver)
	found.ReportedPhone = f.now.rules.ReportedPhone.Ask(onPhone)
	if len(found.ReportedPhone) > 0 {
		sender.PhoneWithReported = 0 // the same shared phone must not count twice
	}
	found.Sender = append(found.Sender, f.about("sender", sender)...)
	return found, customer, nil
}

// receiver is what the graph finds about the account a transfer goes to. Shops, billers and cash machines are not looked up.
func (f *FraudService) receiver(ctx context.Context, p model.Payment) (model.Findings, error) {
	if p.Kind != model.Transfer {
		return model.Findings{}, nil
	}
	return f.connections.Findings(ctx, p.Dest)
}

// watchRing changes only the database, so the case that was read stays as it was before this payment.
func (f *FraudService) watchRing(ctx context.Context, before *model.Case, at time.Time, found model.Findings) error {
	news := model.News{Account: before.Account, At: at}
	for _, sign := range f.now.rules.Ring.Ask(found) {
		if !cases.Knows(before, sign.Kind, found.Ring.Members) {
			news.Signs = append(news.Signs, model.Seen{Sign: sign, In: found.Ring.Members})
		}
	}
	if len(news.Signs) == 0 {
		return nil
	}
	return f.signs.save(ctx, news)
}

// about says in each reason whose account it is.
func (f *FraudService) about(who string, found model.Findings) (hits []model.Hit) {
	for _, hit := range f.now.rules.Account.Ask(found) {
		hits = append(hits, model.Hit{Points: hit.Points, Reason: who + " " + hit.Reason})
	}
	return hits
}
