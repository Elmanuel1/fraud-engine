package repository

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"fraudengine/internal/model"
)

// HeldPaymentRepository is the paused_payments table.
type HeldPaymentRepository struct {
	db *pgxpool.Pool
}

// Add says false for a payment that was held before, which stays as it is.
func (r *HeldPaymentRepository) Add(ctx context.Context, p model.HeldPayment) (added bool, err error) {
	done, err := r.db.Exec(ctx, `INSERT INTO paused_payments
		(payment_id, account_id, score, reasons, fingerprint, paused_at, expires_at, status)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8) ON CONFLICT (payment_id) DO NOTHING`,
		p.ID, p.Account, p.Score, p.Reasons, p.Fingerprint, p.HeldAt, p.ExpiresAt, p.Status)
	if err != nil {
		return false, fmt.Errorf("hold payment %s: %w", p.ID, err)
	}
	return done.RowsAffected() > 0, nil
}

const selectHeld = `SELECT payment_id, account_id, score, reasons, fingerprint, paused_at, expires_at, status,
	decided_by, decided_at, note FROM paused_payments `

// Waiting gives the payment with the least time left first.
func (r *HeldPaymentRepository) Waiting(ctx context.Context) ([]model.HeldPayment, error) {
	rows, err := r.db.Query(ctx, selectHeld+`WHERE status = 'WAITING' ORDER BY expires_at, payment_id`)
	if err != nil {
		return nil, fmt.Errorf("list the held payments: %w", err)
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[model.HeldPayment])
}

func (r *HeldPaymentRepository) Find(ctx context.Context, id string) (model.HeldPayment, error) {
	rows, err := r.db.Query(ctx, selectHeld+`WHERE payment_id = $1`, id)
	if err != nil {
		return model.HeldPayment{}, fmt.Errorf("find held payment %s: %w", id, err)
	}
	payment, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByPos[model.HeldPayment])
	if errors.Is(err, pgx.ErrNoRows) {
		return model.HeldPayment{}, model.ErrNeverHeld
	}
	return payment, err
}

// Decide says false when the payment no longer waits. Two people can decide at once, and only the first finds it waiting.
func (r *HeldPaymentRepository) Decide(ctx context.Context, id string, status model.HeldStatus, d model.HeldDecision) (decided bool, err error) {
	done, err := r.db.Exec(ctx, `UPDATE paused_payments SET status = $1, decided_by = $2, decided_at = $3, note = $4
		WHERE payment_id = $5 AND status = 'WAITING' AND expires_at > $3`, status, d.By, d.At, d.Note, id)
	if err != nil {
		return false, fmt.Errorf("decide on payment %s: %w", id, err)
	}
	return done.RowsAffected() > 0, nil
}

// Expire cancels the payments whose time has run out, and returns their ids.
func (r *HeldPaymentRepository) Expire(ctx context.Context, now time.Time) ([]string, error) {
	rows, err := r.db.Query(ctx, `UPDATE paused_payments SET status = $1, decided_at = $2
		WHERE status = 'WAITING' AND expires_at <= $2 RETURNING payment_id`, model.HeldCancelled, now)
	if err != nil {
		return nil, fmt.Errorf("cancel the payments nobody decided on: %w", err)
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}
