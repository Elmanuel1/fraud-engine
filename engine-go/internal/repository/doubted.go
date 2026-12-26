package repository

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	"fraudengine/internal/model"
)

// ShowDoubted adds a refused payment to the reviews of its two accounts that wait for a person. It is false when none waits.
func (r *ReviewRepository) ShowDoubted(ctx context.Context, p model.Payment) (shown bool, err error) {
	err = pgx.BeginFunc(ctx, r.db, func(tx pgx.Tx) error {
		reviews, err := lockWaiting(ctx, tx, p)
		if err != nil {
			return err
		}
		shown = len(reviews) > 0
		b := &pgx.Batch{}
		for _, review := range reviews {
			b.Queue(`INSERT INTO doubted_payments (review_id, payment_id, added_at) VALUES ($1, $2, $3) ON CONFLICT DO NOTHING`, review, p.Txn, p.At)
		}
		return run(ctx, tx, b)
	})
	if err != nil {
		return false, fmt.Errorf("show payment %s to a person: %w", p.Txn, err)
	}
	return shown, nil
}

// lockWaiting makes an answer to these reviews wait until the payment is in them. FOR SHARE lets other payments go on,
// and skips a review that was answered while this waited for it.
func lockWaiting(ctx context.Context, tx pgx.Tx, p model.Payment) ([]int64, error) {
	rows, err := tx.Query(ctx, `SELECT review_id FROM reviews WHERE account_id = ANY($1) AND verdict IS NULL FOR SHARE`, []string{p.Source, p.Dest})
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[int64])
}

// Doubted gives the payments to check in the waiting review of each account, oldest first.
func (r *ReviewRepository) Doubted(ctx context.Context, accounts []string) (map[string][]string, error) {
	rows, err := r.db.Query(ctx, `SELECT r.account_id, d.payment_id FROM reviews r JOIN doubted_payments d ON d.review_id = r.review_id
		WHERE r.account_id = ANY($1) AND r.verdict IS NULL ORDER BY d.added_at, d.payment_id`, accounts)
	if err != nil {
		return nil, fmt.Errorf("list the payments to check: %w", err)
	}
	var account, payment string
	found := map[string][]string{}
	_, err = pgx.ForEachRow(rows, []any{&account, &payment}, func() error {
		found[account] = append(found[account], payment)
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("list the payments to check: %w", err)
	}
	return found, nil
}
