package repository

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"fraudengine/internal/model"
)

// PaymentRepository is the payments table.
type PaymentRepository struct {
	db *pgxpool.Pool
}

// Find returns a payment that went through, without the balance, which is not kept.
func (r *PaymentRepository) Find(ctx context.Context, txn string) (p model.Payment, found bool, err error) {
	row := r.db.QueryRow(ctx, `SELECT payment_id, paid_at, from_account, to_account, amount, kind, coalesce(device_id, '')
		FROM payments WHERE payment_id = $1`, txn)
	if err := ifAny(row, &p.Txn, &p.At, &p.Source, &p.Dest, &p.Amount, &p.Kind, &p.Device); err != nil {
		return model.Payment{}, false, fmt.Errorf("find payment %s: %w", txn, err)
	}
	return p, p.Txn != "", nil
}

// Add saves a payment that went through. It says false for one that was saved already, which stays as it is.
func (r *PaymentRepository) Add(ctx context.Context, tx Tx, p model.Payment, found model.WorkedOut) (added bool, err error) {
	done, err := tx.Exec(ctx, `INSERT INTO payments (payment_id, paid_at, from_account, to_account, amount, kind, device_id,
			passed_on, new_payer, times_usual, chain_length)
			VALUES ($1, $2, $3, $4, $5, $6, nullif($7, ''), $8, $9, $10, $11) ON CONFLICT (payment_id) DO NOTHING`,
		p.Txn, p.At, p.Source, p.Dest, p.Amount, p.Kind, p.Device,
		found.PassedOn, found.NewPayer, found.TimesUsual, found.ChainLength)
	return done.RowsAffected() > 0, err
}

// payerLock keeps two payments by one account from being worked out at the same time.
const payerLock = 1

// Before reads what is known just before a payment, and holds back other payments by the same account until the
// transaction ends. Of the money that arrived, it reads only what is within reach.
func (r *PaymentRepository) Before(ctx context.Context, tx Tx, p model.Payment, arrived model.Reach) (model.Before, error) {
	found, b := model.Before{RecordsStart: p.At}, &pgx.Batch{}
	b.Queue(`SELECT pg_advisory_xact_lock($1, hashtext($2))`, payerLock, p.Source)
	readProfile(b, p.Source, &found.Sender.Profile)
	readProfile(b, p.Dest, &found.Receiver.Profile)
	readHistory(b, p, &found.Sender.History)
	readSent(b, p.Source, &found.Sender)
	readLast(b, p.Dest, &found.Receiver.LastPayment)
	readBetween(b, p, &found)
	readArrived(b, p.Source, p.At, arrived, &found.Arrived)
	b.Queue(`SELECT paid_at FROM payments ORDER BY arrival LIMIT 1`).QueryRow(func(row pgx.Row) error {
		return ifAny(row, &found.RecordsStart)
	})
	return found, run(ctx, tx, b)
}
