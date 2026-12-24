package bankfiles

import (
	"context"
	"fmt"
	"path/filepath"
	"time"

	"fraudengine/internal/model"
)

// sources are in the order of things that happen at the same second.
func sources(folder string, accounts map[string]string, to Listener) []*source {
	return []*source{
		{
			path:    filepath.Join(folder, "events.csv"),
			columns: []string{"timestamp", "customer_id", "event_type", "device_id", "beneficiary"},
			tell: func(ctx context.Context, at time.Time, found row) error {
				account, known := accounts[found["customer_id"]]
				if !known {
					return fmt.Errorf("customer %q is not in customers.csv", found["customer_id"])
				}
				return to.Event(ctx, Event{at, account, found["event_type"], found["device_id"], found["beneficiary"]})
			},
		},
		{
			path:    filepath.Join(folder, "fraud_reports.csv"),
			columns: []string{"reported_at", "transaction_id"},
			tell: func(ctx context.Context, at time.Time, found row) error {
				return to.Reported(ctx, found["transaction_id"], at)
			},
		},
		{
			path:     filepath.Join(folder, "watchlist.csv"),
			columns:  []string{"listed_at", "account_id"},
			optional: true,
			tell: func(ctx context.Context, at time.Time, found row) error {
				return to.Listed(ctx, found["account_id"], at)
			},
		},
		{
			path: filepath.Join(folder, "transactions.csv"),
			columns: []string{"timestamp", "transaction_id", "from_account", "to_account", "amount_kobo", "type", "channel", "device_id",
				"status", "sender_balance_before_kobo"},
			tell: func(ctx context.Context, at time.Time, found row) error {
				p, err := payment(at, found)
				if err != nil {
					return err
				}
				return to.Payment(ctx, p)
			},
		},
	}
}

func payment(at time.Time, found row) (Payment, error) {
	amount, err := found.number("amount_kobo")
	if err != nil {
		return Payment{}, err
	}
	balance, err := balance(found)
	if err != nil {
		return Payment{}, err
	}
	return Payment{
		Payment: model.Payment{Txn: found["transaction_id"], At: at, Source: found["from_account"], Dest: found["to_account"], Amount: amount,
			Kind: found["type"], Device: found["device_id"], Balance: balance},
		Leaves: found["channel"] != "INTERBANK" && found["type"] != model.Loan,
		Paid:   found["status"] == "SUCCESS",
	}, nil
}

// balance is 0 when the bank does not know it, because the sender is at another bank.
func balance(found row) (int64, error) {
	if found["sender_balance_before_kobo"] == "" {
		return 0, nil
	}
	return found.number("sender_balance_before_kobo")
}
