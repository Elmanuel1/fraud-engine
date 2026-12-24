package service

import (
	"context"
	"time"

	"fraudengine/internal/model"
	"fraudengine/internal/repository"
)

// CustomerService records who the customers are, and what happens to them.
type CustomerService struct {
	now       *inUse
	customers *repository.CustomerRepository
	graph     *repository.GraphRepository
	signs     *warningSigns
}

// Add saves an account at this bank. The owner is the person's BVN, or empty when unknown.
func (s *CustomerService) Add(ctx context.Context, account string, profile model.Profile, owner string) error {
	if err := s.customers.Add(ctx, account, profile); err != nil || owner == "" {
		return err
	}
	return s.graph.AddOwner(ctx, account, owner)
}

// Happened adds something to a customer's history.
func (s *CustomerService) Happened(ctx context.Context, account string, event model.Event) error {
	return s.customers.AddEvent(ctx, account, event)
}

// UsedPhone says that a customer did something on this phone.
func (s *CustomerService) UsedPhone(ctx context.Context, account, device string, at time.Time) error {
	if err := s.customers.UsedPhone(ctx, account, device, at); err != nil {
		return err
	}
	return s.graph.AddPhone(ctx, account, device)
}

// Listed records that the account's owner is on the national fraud watchlist.
func (s *CustomerService) Listed(ctx context.Context, account string, at time.Time) error {
	if !s.now.settings.Rules.Watchlist.Enabled {
		return nil
	}
	sign := model.Sign{Kind: model.SignWatchlist, Reason: "is on the national fraud watchlist"}
	return s.signs.save(ctx, model.News{Account: account, At: at, Signs: []model.Seen{{Sign: sign, In: []string{account}}}})
}
