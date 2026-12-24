package repository

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"fraudengine/internal/model"
)

func readSent(b *pgx.Batch, account string, into *model.Customer) {
	b.Queue(`SELECT count(*), coalesce(sum(amount), 0)::bigint, coalesce(max(amount), 0), count(*) FILTER (WHERE kind = 'TRANSFER'),
		coalesce(sum(amount) FILTER (WHERE kind = 'TRANSFER'), 0)::bigint FROM payments WHERE from_account = $1`, account).
		QueryRow(func(row pgx.Row) error {
			return row.Scan(&into.Sent.Count, &into.Sent.Total, &into.Sent.Largest, &into.Payments, &into.Total)
		})
}

// readLast finds the latest payment in either direction. Each has its own index.
func readLast(b *pgx.Batch, account string, into *time.Time) {
	later := func(row pgx.Row) error {
		var at time.Time
		if err := ifAny(row, &at); err != nil {
			return err
		}
		if at.After(*into) {
			*into = at
		}
		return nil
	}
	b.Queue(`SELECT paid_at FROM payments WHERE from_account = $1 ORDER BY paid_at DESC, arrival DESC LIMIT 1`, account).QueryRow(later)
	b.Queue(`SELECT paid_at FROM payments WHERE to_account = $1 ORDER BY paid_at DESC, arrival DESC LIMIT 1`, account).QueryRow(later)
}

func readBetween(b *pgx.Batch, p model.Payment, into *model.Before) {
	b.Queue(`SELECT count(*), count(*) FILTER (WHERE kind = 'TRANSFER') > 0 FROM payments WHERE from_account = $1 AND to_account = $2`,
		p.Source, p.Dest).QueryRow(func(row pgx.Row) error { return row.Scan(&into.Between, &into.KnownPayer) })
}

// Received is the money each account got since its first warning sign, and reported payments from before it.
// For an account at another bank, only the reported payments are counted.
func (r *PaymentRepository) Received(ctx context.Context, cases map[string]model.CountFrom) (map[string]int64, error) {
	var accounts, reported []string
	var opened []time.Time
	for account, c := range cases {
		accounts, opened, reported = append(accounts, account), append(opened, c.OpenedAt), append(reported, c.Reported...)
	}
	rows, err := r.db.Query(ctx, `SELECT p.to_account, sum(p.amount)::bigint
		FROM unnest($1::text[], $2::timestamptz[]) AS of_case (account_id, opened_at)
		JOIN payments p ON p.to_account = of_case.account_id AND p.kind = 'TRANSFER'
		LEFT JOIN customers c ON c.account_id = of_case.account_id
		WHERE (p.paid_at >= of_case.opened_at AND c.account_id IS NOT NULL)
			OR (p.paid_at < of_case.opened_at AND p.payment_id = ANY($3))
		GROUP BY p.to_account`, accounts, opened, reported)
	if err != nil {
		return nil, fmt.Errorf("read the money received: %w", err)
	}
	received, account, amount := make(map[string]int64, len(cases)), "", int64(0)
	_, err = pgx.ForEachRow(rows, []any{&account, &amount}, func() error {
		received[account] = amount
		return nil
	})
	return received, err
}

// readArrived reads the latest payments to an account, up to this time.
func readArrived(b *pgx.Batch, account string, until time.Time, reach model.Reach, into *[]model.Arrived) {
	b.Queue(`SELECT amount, chain_length FROM payments WHERE to_account = $1 AND paid_at BETWEEN $2 AND $3
		ORDER BY paid_at DESC, arrival DESC LIMIT $4`, account, until.Add(-reach.Within), until, reach.Most).
		Query(func(rows pgx.Rows) (err error) {
			*into, err = pgx.CollectRows(rows, pgx.RowToStructByPos[model.Arrived])
			return err
		})
}
