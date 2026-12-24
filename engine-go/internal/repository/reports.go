package repository

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	"fraudengine/internal/model"
)

// Reports says how many payments to each account were reported as fraud, and which accounts are on the watchlist.
// Unlike a case, it still counts what a person has answered.
func (r *ReviewRepository) Reports(ctx context.Context, accounts []string) (reported map[string]int, listed map[string]bool, err error) {
	rows, err := r.db.Query(ctx, `SELECT account_id, count(*) FILTER (WHERE kind = $2), bool_or(kind = $3) FROM warning_signs
		WHERE account_id = ANY($1) AND kind IN ($2, $3) AND standing = 'SIGN' GROUP BY account_id`,
		accounts, model.SignReport, model.SignWatchlist)
	if err != nil {
		return nil, nil, fmt.Errorf("read the reports of %v: %w", accounts, err)
	}
	reported, listed = map[string]int{}, map[string]bool{}
	var account string
	var count int
	var onList bool
	_, err = pgx.ForEachRow(rows, []any{&account, &count, &onList}, func() error {
		reported[account], listed[account] = count, onList
		return nil
	})
	if err != nil {
		return nil, nil, fmt.Errorf("read the reports of %v: %w", accounts, err)
	}
	return reported, listed, nil
}
