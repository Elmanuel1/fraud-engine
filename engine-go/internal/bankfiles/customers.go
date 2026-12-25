package bankfiles

import (
	"context"
	"errors"
	"io"
	"slices"
	"time"

	"fraudengine/internal/model"
)

// Customer is an account at the bank.
type Customer struct {
	model.Profile
	Account string
	Owner   string // the person's BVN, or empty when unknown
}

type customers struct {
	all      []Customer
	accounts map[string]string // {customer: account}, because events only name the customer
}

func readCustomers(path string) (known customers, err error) {
	rows, err := open(path, "customer_id", "account_id", "segment", "opened_at")
	if err != nil {
		return customers{}, err
	}
	defer func() { err = errors.Join(err, rows.file.Close()) }()
	known.accounts = map[string]string{}
	for {
		found, err := rows.next()
		if errors.Is(err, io.EOF) {
			return known, nil
		}
		if err != nil {
			return customers{}, err
		}
		c, err := customer(found)
		if err != nil {
			return customers{}, rows.wrong(err)
		}
		known.accounts[found["customer_id"]] = c.Account
		known.all = append(known.all, c)
	}
}

func customer(found row) (Customer, error) {
	opened, err := found.moment("opened_at")
	if err != nil {
		return Customer{}, err
	}
	born, err := found.day("born")
	if err != nil {
		return Customer{}, err
	}
	profile := model.Profile{OpenedAt: opened, Segment: found["segment"], Born: born}
	return Customer{Profile: profile, Account: found["account_id"], Owner: found["bvn"]}, nil
}

func (c customers) byOpening() []Customer {
	return slices.SortedStableFunc(slices.Values(c.all), func(a, b Customer) int { return a.OpenedAt.Compare(b.OpenedAt) })
}

// opening tells of each account when it opens.
type opening struct {
	waiting []Customer
	to      Listener
}

func (o *opening) until(ctx context.Context, at time.Time) error {
	for len(o.waiting) > 0 && !o.waiting[0].OpenedAt.After(at) {
		if err := o.next(ctx); err != nil {
			return err
		}
	}
	return nil
}

func (o *opening) rest(ctx context.Context) error {
	for len(o.waiting) > 0 {
		if err := o.next(ctx); err != nil {
			return err
		}
	}
	return nil
}

func (o *opening) next(ctx context.Context) error {
	c := o.waiting[0]
	o.waiting = o.waiting[1:]
	return o.to.Customer(ctx, c)
}
