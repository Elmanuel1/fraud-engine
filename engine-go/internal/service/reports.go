package service

import (
	"context"
	"time"

	"fraudengine/internal/model"
)

// Reported records that a customer says a payment was fraud. A payment that never went through is ignored, and a second
// report of the same payment counts nothing twice.
func (s *PaymentService) Reported(ctx context.Context, txn string, at time.Time) error {
	p, known, err := s.payments.Find(ctx, txn)
	if err != nil || !known || p.Kind != model.Transfer {
		return err
	}
	sign := model.Sign{Kind: model.SignReport, Reason: "received a payment reported as fraud"}
	if err := s.signs.save(ctx, model.News{Account: p.Dest, At: at, Signs: []model.Seen{{Sign: sign, In: []string{txn}}}}); err != nil {
		return err
	}
	return s.clearVictim(ctx, p)
}

// clearVictim cuts the victim's connection to the fraudster. A suspect cannot clear itself by reporting a payment.
func (s *PaymentService) clearVictim(ctx context.Context, p model.Payment) error {
	suspect, err := s.connections.Suspicious(ctx, p.Source)
	if err != nil || suspect {
		return err
	}
	victim, err := s.customers.Sender(ctx, p)
	if err != nil {
		return err
	}
	stolenWith := ""
	added, found := victim.History.WhenPhoneAdded(p.Device)
	if recent := time.Duration(s.now.settings.Rules.NewPhone.WithinHours) * time.Hour; found && p.At.Sub(added) < recent {
		stolenWith = p.Device
	}
	return s.connections.ClearVictim(ctx, p.Source, p.Dest, stolenWith)
}
