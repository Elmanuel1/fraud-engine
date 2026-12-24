package repository

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	"fraudengine/internal/model"
)

// ShowDoubted adds a refused payment to the reviews of its two accounts that wait for a person. It is false when none waits.
func (r *ReviewRepository) ShowDoubted(ctx context.Context, p model.Payment) (bool, error) {
	rows, err := r.db.Query(ctx, `SELECT review_id FROM reviews WHERE account_id = ANY($1) AND verdict IS NULL`, []string{p.Source, p.Dest})
	if err != nil {
		return false, fmt.Errorf("find who looks at payment %s: %w", p.Txn, err)
	}
	reviews, err := pgx.CollectRows(rows, pgx.RowTo[int64])
	if err != nil {
		return false, fmt.Errorf("find who looks at payment %s: %w", p.Txn, err)
	}
	if len(reviews) == 0 {
		return false, nil
	}
	b := &pgx.Batch{}
	for _, review := range reviews {
		b.Queue(`INSERT INTO doubted_payments (review_id, payment_id, added_at) VALUES ($1, $2, $3) ON CONFLICT DO NOTHING`, review, p.Txn, p.At)
	}
	if err := run(ctx, r.db, b); err != nil {
		return false, fmt.Errorf("show payment %s to a person: %w", p.Txn, err)
	}
	return true, nil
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
