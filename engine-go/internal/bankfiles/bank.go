// Package bankfiles reads the CSV files of a bank, and plays them in the same order as fraudengine/replay.py.
package bankfiles

import (
	"context"
	"errors"
	"io"
	"path/filepath"
	"time"

	"fraudengine/internal/model"
)

// Customer is an account at the bank.
type Customer struct {
	model.Profile
	Account string
	Owner   string // the person's BVN, or empty when unknown
}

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

// Play tells every customer first, and then the rest by time. At the same second, events come first, then reports, then
// the watchlist, if the bank has one, then payments.
func Play(ctx context.Context, folder string, to Listener) error {
	accounts, err := customers(ctx, filepath.Join(folder, "customers.csv"), to)
	if err != nil {
		return err
	}
	return inOrder(ctx, sources(folder, accounts, to))
}

// customers gives {customer: account}, because events only name the customer.
func customers(ctx context.Context, path string, to Listener) (accounts map[string]string, err error) {
	all, err := open(path, "customer_id", "account_id", "segment", "opened_at")
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, all.file.Close()) }()
	accounts = map[string]string{}
	for {
		found, err := all.next()
		if errors.Is(err, io.EOF) {
			return accounts, nil
		}
		if err != nil {
			return nil, err
		}
		accounts[found["customer_id"]] = found["account_id"]
		if err := all.wrong(tellCustomer(ctx, found, to)); err != nil {
			return nil, err
		}
	}
}

func tellCustomer(ctx context.Context, found row, to Listener) error {
	opened, err := found.moment("opened_at")
	if err != nil {
		return err
	}
	born, err := found.day("born")
	if err != nil {
		return err
	}
	return to.Customer(ctx, Customer{
		Profile: model.Profile{OpenedAt: opened, Segment: found["segment"], Born: born}, Account: found["account_id"], Owner: found["bvn"],
	})
}
