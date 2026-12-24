package repository

import (
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"

	"fraudengine/internal/model"
)

// Around reads what is known about both accounts of a payment, before it goes through.
func (r *PaymentRepository) Around(ctx context.Context, p model.Payment, recent, arrived model.Reach) (model.Around, error) {
	var found model.Around
	b := &pgx.Batch{}
	readParty(b, p.Source, p.At, recent, arrived, &found.Sender)
	readParty(b, p.Dest, p.At, recent, arrived, &found.Receiver)
	b.Queue(`SELECT count(*), coalesce(sum(amount), 0)::bigint, coalesce(max(amount), 0) FROM payments
		WHERE from_account = $1 AND to_account = $2`, p.Source, p.Dest).QueryRow(func(row pgx.Row) error {
		return row.Scan(&found.Between.Count, &found.Between.Total, &found.Between.Largest)
	})
	b.Queue(`SELECT happened_at FROM customer_events WHERE account_id = $1 AND device_id = $2 AND kind = 'PHONE_SEEN'`,
		p.Source, p.Device).QueryRow(func(row pgx.Row) error { return ifAny(row, &found.PhoneSeen) })
	if err := run(ctx, r.db, b); err != nil {
		return model.Around{}, fmt.Errorf("read what is around payment %s: %w", p.Txn, err)
	}
	return found, nil
}

func readParty(b *pgx.Batch, account string, until time.Time, recent, arrived model.Reach, into *model.Party) {
	readProfile(b, account, &into.Profile)
	readLast(b, account, &into.LastPayment)
	readArrived(b, account, until, arrived, &into.Arrived)
	for way := range model.BothWays {
		readPaid(b, way, account, until, recent, func(paid []model.Paid) { into.Paid[way] = paid })
	}
}

var paidBy = [model.BothWays]string{
	model.Out: `SELECT paid_at, amount, to_account, new_payer, times_usual FROM payments
		WHERE from_account = $1 AND paid_at BETWEEN $2 AND $3 ORDER BY paid_at DESC, arrival DESC LIMIT $4`,
	model.In: `SELECT paid_at, amount, from_account, new_payer, times_usual FROM payments
		WHERE to_account = $1 AND paid_at BETWEEN $2 AND $3 ORDER BY paid_at DESC, arrival DESC LIMIT $4`,
}

// readPaid gives the latest payments, oldest first.
func readPaid(b *pgx.Batch, way model.Way, account string, until time.Time, reach model.Reach, keep func([]model.Paid)) {
	b.Queue(paidBy[way], account, until.Add(-reach.Within), until, reach.Most).Query(func(rows pgx.Rows) error {
		paid, err := pgx.CollectRows(rows, pgx.RowToStructByPos[model.Paid])
		slices.Reverse(paid)
		keep(paid)
		return err
	})
}

// Paid reads the latest payments of several accounts, for each way the money went.
func (r *PaymentRepository) Paid(ctx context.Context, of [model.BothWays][]string, until time.Time, reach model.Reach) (found model.PaidBy, err error) {
	b := &pgx.Batch{}
	for way, accounts := range of {
		found[way] = make(map[string][]model.Paid, len(accounts))
		for _, account := range accounts {
			readPaid(b, model.Way(way), account, until, reach, func(paid []model.Paid) { found[way][account] = paid })
		}
	}
	if err := run(ctx, r.db, b); err != nil {
		return found, fmt.Errorf("follow the money of %v: %w", of, err)
	}
	return found, nil
}
