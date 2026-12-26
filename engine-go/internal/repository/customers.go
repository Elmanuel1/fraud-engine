package repository

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"fraudengine/internal/model"
)

// CustomerRepository is the customers and customer_events tables.
type CustomerRepository struct {
	db *pgxpool.Pool
}

// Add saves an account at this bank. For one that is known, it corrects the type and the birth date.
func (r *CustomerRepository) Add(ctx context.Context, account string, p model.Profile) error {
	_, err := r.db.Exec(ctx, `INSERT INTO customers (account_id, opened_at, customer_type, born_on) VALUES ($1, $2, $3, $4)
		ON CONFLICT (account_id) DO UPDATE SET customer_type = excluded.customer_type, born_on = excluded.born_on
		WHERE (customers.customer_type, customers.born_on) IS DISTINCT FROM (excluded.customer_type, excluded.born_on)`,
		account, p.OpenedAt, p.Segment, known(p.Born))
	if err != nil {
		return fmt.Errorf("save customer %s: %w", account, err)
	}
	return nil
}

// known is nil for a zero time, which the database keeps as empty.
func known(at time.Time) *time.Time {
	if at.IsZero() {
		return nil
	}
	return &at
}

func readProfile(b *pgx.Batch, account string, into *model.Profile) {
	b.Queue(`SELECT opened_at, customer_type, born_on FROM customers WHERE account_id = $1`, account).QueryRow(func(row pgx.Row) error {
		var born *time.Time
		if err := ifAny(row, &into.OpenedAt, &into.Segment, &born); err != nil || born == nil {
			return err
		}
		into.Born = *born
		return nil
	})
}

// Sender is what the rules ask about the customer who makes this payment.
func (r *CustomerRepository) Sender(ctx context.Context, p model.Payment) (model.Customer, error) {
	var found model.Customer
	b := &pgx.Batch{}
	readHistory(b, p, &found.History)
	readSent(b, p.Source, &found)
	if err := run(ctx, r.db, b); err != nil {
		return model.Customer{}, fmt.Errorf("read customer %s: %w", p.Source, err)
	}
	return found, nil
}
