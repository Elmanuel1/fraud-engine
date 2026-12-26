package repository

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	"fraudengine/internal/model"
)

type numbered struct {
	Arrival int64
	model.Movement
}

// Latest are the last payments of each account, in and out together, of the kinds that can pass money on. They go by the
// time of the payment, as the indexes do.
func (r *PaymentRepository) Latest(ctx context.Context, accounts []string, most int) (map[string][]model.Movement, error) {
	found, b := make(map[string][]model.Movement, len(accounts)), &pgx.Batch{}
	for _, account := range accounts {
		b.Queue(`(SELECT arrival, paid_at, amount, true AS sent, passed_on FROM payments
				WHERE from_account = $1 AND kind = ANY($2) ORDER BY paid_at DESC, arrival DESC LIMIT $3)
			UNION ALL
			(SELECT arrival, paid_at, amount, false, false FROM payments
				WHERE to_account = $1 AND kind = ANY($2) ORDER BY paid_at DESC, arrival DESC LIMIT $3)
			ORDER BY paid_at DESC, arrival DESC, sent LIMIT $3`, account, model.QuickKinds, most).Query(func(rows pgx.Rows) error {
			latest, err := pgx.CollectRows(rows, pgx.RowToStructByPos[numbered])
			for _, one := range latest {
				found[account] = append(found[account], one.Movement)
			}
			return err
		})
	}
	if err := run(ctx, r.db, b); err != nil {
		return nil, fmt.Errorf("read the latest payments of %v: %w", accounts, err)
	}
	return found, nil
}
