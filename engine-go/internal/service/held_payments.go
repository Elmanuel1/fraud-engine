package service

import (
	"context"
	"time"

	"fraudengine/internal/logic/choices"
	"fraudengine/internal/model"
	"fraudengine/internal/model/settings"
	"fraudengine/internal/repository"
)

// HeldPaymentService keeps the payments that wait for a person, who releases or refuses them.
type HeldPaymentService struct {
	held *repository.HeldPaymentRepository
}

func NewHeldPaymentService(known repository.Repositories) *HeldPaymentService {
	return &HeldPaymentService{known.HeldPayments}
}

// Hold makes a payment wait for as long as the bank's settings allow. One that was held before is left as it is.
func (s *HeldPaymentService) Hold(ctx context.Context, p model.Payment, d model.Decision, chosen settings.Settings) error {
	if p.Txn == "" || p.Source == "" || len(d.Reasons) == 0 {
		return model.ErrHeldIncomplete
	}
	added, err := s.held.Add(ctx, model.HeldPayment{ID: p.Txn, Account: p.Source, Score: d.Score, Reasons: d.Reasons,
		Fingerprint: choices.Fingerprint(chosen), HeldAt: p.At, Status: model.HeldWaiting,
		ExpiresAt: p.At.Add(time.Duration(chosen.Decisions.HoldHours) * time.Hour)})
	if err == nil && !added {
		return model.ErrAlreadyHeld
	}
	return err
}

// Waiting gives the payment with the least time left first.
func (s *HeldPaymentService) Waiting(ctx context.Context) ([]model.HeldPayment, error) {
	return s.held.Waiting(ctx)
}

func (s *HeldPaymentService) Find(ctx context.Context, id string) (model.HeldPayment, error) {
	return s.held.Find(ctx, id)
}

// Release lets the payment go.
func (s *HeldPaymentService) Release(ctx context.Context, id string, d model.HeldDecision) error {
	return s.decide(ctx, id, model.HeldReleased, d)
}

// Refuse stops the payment for good.
func (s *HeldPaymentService) Refuse(ctx context.Context, id string, d model.HeldDecision) error {
	return s.decide(ctx, id, model.HeldRefused, d)
}

func (s *HeldPaymentService) decide(ctx context.Context, id string, status model.HeldStatus, d model.HeldDecision) error {
	if d.By == "" || d.Note == "" || d.At.IsZero() {
		return model.ErrHeldIncomplete
	}
	decided, err := s.held.Decide(ctx, id, status, d)
	if err != nil || decided {
		return err
	}
	return s.whyNot(ctx, id)
}

func (s *HeldPaymentService) whyNot(ctx context.Context, id string) error {
	payment, err := s.held.Find(ctx, id)
	if err != nil {
		return err
	}
	if payment.Status == model.HeldWaiting {
		return model.ErrHeldTooLate
	}
	return model.ErrHeldDecided
}

// Expire cancels the payments whose time has run out, and returns their ids. The money stays with the customer.
func (s *HeldPaymentService) Expire(ctx context.Context, now time.Time) ([]string, error) {
	return s.held.Expire(ctx, now)
}
