package service

import (
	"context"
	"slices"

	"fraudengine/internal/logic/suspicion"
	"fraudengine/internal/model"
	"fraudengine/internal/model/settings"
	"fraudengine/internal/repository"
)

// Connections is how the services ask the graph about an account. Every question is asked live, and nothing is remembered.
type Connections struct {
	payments *repository.PaymentRepository
	reviews  *repository.ReviewRepository
	graph    *repository.GraphRepository
	now      *inUse
}

// NewConnections is for a replay that asks only the graph.
func NewConnections(s settings.Settings, known repository.Repositories) *Connections {
	return &Connections{known.Payments, known.Reviews, known.Graph, &inUse{choice: choose(s)}}
}

// Findings is everything the rules need to know about one account, right now.
func (c *Connections) Findings(ctx context.Context, account string) (model.Findings, error) {
	seen := suspicion.NewAccounts(c.now.suspicion)
	near, err := c.neighbours(ctx, seen, account)
	if err != nil {
		return model.Findings{}, err
	}
	ring, err := c.ring(ctx, seen, account, near)
	if err != nil {
		return model.Findings{}, err
	}
	if err := c.learn(ctx, seen, account); err != nil {
		return model.Findings{}, err
	}
	return seen.Findings(account, near, ring), nil
}

func (c *Connections) neighbours(ctx context.Context, seen suspicion.Accounts, account string) (model.Neighbours, error) {
	near, err := c.graph.Neighbours(ctx, account)
	if err != nil {
		return near, err
	}
	if err := c.learn(ctx, seen, slices.Concat(near[:]...)...); err != nil {
		return near, err
	}
	return seen.Worst(near), nil
}

// ring follows connections from one suspicious account to the next.
func (c *Connections) ring(ctx context.Context, seen suspicion.Accounts, account string, near model.Neighbours) (model.Ring, error) {
	ring, waiting := seen.NewRing(account), []model.Neighbours{near}
	for len(waiting) > 0 && !ring.IsFull() {
		next := waiting[len(waiting)-1]
		waiting = waiting[:len(waiting)-1]
		for _, joined := range ring.Join(next) {
			further, err := c.neighbours(ctx, seen, joined)
			if err != nil {
				return model.Ring{}, err
			}
			waiting = append(waiting, further)
		}
	}
	return ring.Found(), nil
}

// learn reads the accounts that have not come up in this question yet.
func (c *Connections) learn(ctx context.Context, seen suspicion.Accounts, accounts ...string) error {
	unknown := seen.Unknown(accounts)
	if len(unknown) == 0 {
		return nil
	}
	latest, err := c.payments.Latest(ctx, unknown, c.now.suspicion.RecentPayments)
	if err != nil {
		return err
	}
	reported, listed, err := c.reviews.Reports(ctx, unknown)
	if err != nil {
		return err
	}
	useList := c.now.settings.Rules.Watchlist.Enabled
	for _, id := range unknown {
		seen.Learn(id, latest[id], reported[id], useList && listed[id])
	}
	return nil
}

// Suspicious says whether an account was reported or passes most of its money on.
func (c *Connections) Suspicious(ctx context.Context, account string) (bool, error) {
	seen := suspicion.NewAccounts(c.now.suspicion)
	err := c.learn(ctx, seen, account)
	return seen.Suspicious(account), err
}

// MovesMoneyFast says whether most money that reaches the account soon leaves again.
func (c *Connections) MovesMoneyFast(ctx context.Context, account string) (bool, error) {
	seen := suspicion.NewAccounts(c.now.suspicion)
	err := c.learn(ctx, seen, account)
	return seen.MovesMoneyFast(account), err
}

// ReportedUsers are the reported accounts that used this phone, other than the one paying now.
func (c *Connections) ReportedUsers(ctx context.Context, device, besides string) ([]string, error) {
	users, err := c.graph.PhoneUsers(ctx, device)
	if err != nil {
		return nil, err
	}
	seen := suspicion.NewAccounts(c.now.suspicion)
	users = slices.DeleteFunc(users, func(id string) bool { return id == besides })
	if err := c.learn(ctx, seen, users...); err != nil {
		return nil, err
	}
	users = slices.DeleteFunc(users, func(id string) bool { return !seen.Reported(id) })
	slices.Sort(users)
	return users, nil
}

// AddPayment says whether a payment passes on money that had just arrived. Only then does it go into the graph.
// Call it before the payment is saved, and again after an error: the same payment twice counts once.
func (c *Connections) AddPayment(ctx context.Context, p model.Payment) (passedOn bool, err error) {
	if p.Amount < c.now.passing.Smallest {
		return false, nil
	}
	latest, err := c.payments.Latest(ctx, []string{p.Source}, c.now.suspicion.RecentPayments)
	if err != nil || !c.now.passing.PassesOn(p, latest[p.Source]) {
		return false, err
	}
	return true, c.graph.AddPass(ctx, p.Source, p.Dest)
}

// ClearVictim forgets the payment to the fraudster, and the fraudster's phone when stolenWith is given.
func (c *Connections) ClearVictim(ctx context.Context, account, paidTo, stolenWith string) error {
	if err := c.graph.ForgetPass(ctx, account, paidTo); err != nil || stolenWith == "" {
		return err
	}
	return c.graph.ForgetPhone(ctx, account, stolenWith)
}
