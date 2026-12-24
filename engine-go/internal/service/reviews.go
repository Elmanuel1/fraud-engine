package service

import (
	"context"
	"slices"

	"fraudengine/internal/logic/cases"
	"fraudengine/internal/model"
	"fraudengine/internal/repository"
)

// ReviewService is for the bank's staff, who look at accounts with warning signs. It never decides on a payment.
type ReviewService struct {
	signs    *warningSigns
	payments *repository.PaymentRepository
}

// Case is what is known about one account. Case.Exists is false when it never had a warning sign.
func (s *ReviewService) Case(ctx context.Context, account string) (*model.Case, error) {
	found, err := s.list(ctx, []string{account})
	if err != nil {
		return nil, err
	}
	return found[0], nil
}

// Cases are those of every account that ever had a warning sign.
func (s *ReviewService) Cases(ctx context.Context) ([]*model.Case, error) {
	accounts, err := s.signs.reviews.All(ctx)
	if err != nil {
		return nil, err
	}
	return s.list(ctx, accounts)
}

// ToReview are the cases a person still has to answer, most money first.
func (s *ReviewService) ToReview(ctx context.Context) ([]*model.Case, error) {
	accounts, err := s.signs.reviews.Waiting(ctx)
	if err != nil {
		return nil, err
	}
	found, err := s.list(ctx, accounts)
	slices.SortFunc(found, cases.MostMoneyFirst)
	return found, err
}

func (s *ReviewService) list(ctx context.Context, accounts []string) (listed []*model.Case, err error) {
	found, err := s.signs.read(ctx, accounts...)
	if err != nil {
		return nil, err
	}
	count := map[string]model.CountFrom{}
	for _, account := range accounts {
		one := found[account]
		listed = append(listed, one)
		if one.Exists() {
			count[account] = model.CountFrom{OpenedAt: one.OpenedAt, Reported: cases.Reported(one)}
		}
	}
	received, err := s.payments.Received(ctx, count)
	if err != nil {
		return nil, err
	}
	doubted, err := s.signs.reviews.Doubted(ctx, accounts)
	if err != nil {
		return nil, err
	}
	for _, one := range listed {
		one.Received, one.ToCheck = received[one.Account], doubted[one.Account]
	}
	return listed, nil
}

// Answer records what a person decided about an account. An honest account is off watch until something new comes up.
func (s *ReviewService) Answer(ctx context.Context, account string, a model.Answer) error {
	if err := cases.CheckAnswer(a); err != nil {
		return err
	}
	return s.signs.transactions.Run(ctx, func(tx repository.Tx) error {
		found, err := s.signs.lock(ctx, tx, account)
		if err != nil {
			return err
		}
		if !found.Exists() {
			return model.ErrNoCase
		}
		if cases.SameAnswer(found.Answer, a) {
			return nil
		}
		return s.signs.reviews.AddAnswer(ctx, tx, account, a, found.LastSign)
	})
}
