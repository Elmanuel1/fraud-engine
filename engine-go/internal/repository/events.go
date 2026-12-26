package repository

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"fraudengine/internal/model"
)

// The kinds in customer_events.
const (
	simSwapped       = "SIM_SWAPPED"
	passwordReset    = "PASSWORD_RESET"
	limitRaised      = "LIMIT_RAISED"
	phoneAdded       = "DEVICE_REGISTERED"
	beneficiaryAdded = "BENEFICIARY_ADDED"
	phoneSeen        = "PHONE_SEEN" // the first use of a phone, for whatever reason
)

const insertEvent = `INSERT INTO customer_events (account_id, kind, happened_at, device_id, beneficiary)
	VALUES ($1, $2, $3, nullif($4, ''), nullif($5, '')) ON CONFLICT DO NOTHING`

// AddEvent saves something that happened to a customer. The same event twice is saved once.
func (r *CustomerRepository) AddEvent(ctx context.Context, account string, event model.Event) error {
	b := &pgx.Batch{}
	switch e := event.(type) {
	case model.SIMSwapped:
		b.Queue(insertEvent, account, simSwapped, e.At, "", "")
	case model.LimitRaised:
		b.Queue(insertEvent, account, limitRaised, e.At, "", "")
	case model.PhoneAdded:
		b.Queue(insertEvent, account, phoneAdded, e.At, e.Device, "")
	case model.BeneficiaryAdded:
		b.Queue(insertEvent, account, beneficiaryAdded, e.At, "", e.Account)
	case model.PasswordReset:
		b.Queue(insertEvent, account, passwordReset, e.At, e.Device, "")
		addPhone(b, account, e.Device, e.At)
	default:
		return fmt.Errorf("%T is not saved as an event", event)
	}
	if err := run(ctx, r.db, b); err != nil {
		return fmt.Errorf("save what happened to %s: %w", account, err)
	}
	return nil
}

// UsedPhone saves the first time a customer used a phone. Later times change nothing.
func (r *CustomerRepository) UsedPhone(ctx context.Context, account, device string, at time.Time) error {
	b := &pgx.Batch{}
	addPhone(b, account, device, at)
	if err := run(ctx, r.db, b); err != nil {
		return fmt.Errorf("save a phone of %s: %w", account, err)
	}
	return nil
}

func addPhone(b *pgx.Batch, account, device string, at time.Time) {
	if device != "" {
		b.Queue(insertEvent, account, phoneSeen, at, device, "")
	}
}

// readHistory reads the latest event of each kind that matters for this payment: its phone, its receiver and the last loan.
func readHistory(b *pgx.Batch, p model.Payment, into *model.History) {
	b.Queue(`SELECT DISTINCT ON (kind) kind, happened_at FROM customer_events
		WHERE account_id = $1 AND (kind IN ('SIM_SWAPPED', 'PASSWORD_RESET', 'LIMIT_RAISED')
			OR (kind = 'DEVICE_REGISTERED' AND device_id = $2) OR (kind = 'BENEFICIARY_ADDED' AND beneficiary = $3))
		ORDER BY kind, happened_at DESC, event_id DESC`, p.Source, p.Device, p.Dest).Query(func(rows pgx.Rows) error {
		var kind string
		var at time.Time
		_, err := pgx.ForEachRow(rows, []any{&kind, &at}, func() error { return addTo(into, kind, at, p) })
		return err
	})
	b.Queue(`SELECT paid_at, amount FROM payments WHERE to_account = $1 AND kind = 'LOAN'
		ORDER BY paid_at DESC, arrival DESC LIMIT 1`, p.Source).QueryRow(func(row pgx.Row) error {
		var loan model.LoanTaken
		if err := ifAny(row, &loan.At, &loan.Amount); err != nil || loan.At.IsZero() {
			return err
		}
		into.Add(loan)
		return nil
	})
}

func addTo(history *model.History, kind string, at time.Time, p model.Payment) error {
	switch kind {
	case simSwapped:
		history.Add(model.SIMSwapped{At: at})
	case passwordReset:
		history.Add(model.PasswordReset{At: at})
	case limitRaised:
		history.Add(model.LimitRaised{At: at})
	case phoneAdded:
		history.Add(model.PhoneAdded{At: at, Device: p.Device})
	case beneficiaryAdded:
		history.Add(model.BeneficiaryAdded{At: at, Account: p.Dest})
	default:
		return fmt.Errorf("unknown kind of event %q", kind)
	}
	return nil
}
