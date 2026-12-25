// Package bankfiles reads the CSV files of a bank, and plays them in the same order as fraudengine/replay.py.
package bankfiles

import (
	"context"
	"path/filepath"
	"time"

	"fraudengine/internal/model"
)

// Payment is one the bank was asked for or received.
type Payment struct {
	model.Payment
	Leaves bool // the bank's own customer sent it, so the engine decides about it
	Paid   bool
}

// Listener is told everything that happened at a bank, one thing at a time.
type Listener interface {
	Customer(ctx context.Context, c Customer) error
	Event(ctx context.Context, e Event) error
	Reported(ctx context.Context, txn string, at time.Time) error
	Listed(ctx context.Context, account string, at time.Time) error
	Payment(ctx context.Context, p Payment) error
}

// Play tells everything by time. At the same second, new accounts come first, then events, then reports, then the
// watchlist, if the bank has one, then payments.
func Play(ctx context.Context, folder string, to Listener) error {
	known, err := readCustomers(filepath.Join(folder, "customers.csv"))
	if err != nil {
		return err
	}
	return inOrder(ctx, &opening{known.byOpening(), to}, sources(folder, known.accounts, to))
}
