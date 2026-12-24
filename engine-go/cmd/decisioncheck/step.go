package main

import (
	"context"
	"slices"
	"time"

	"fraudengine/internal/bankfiles"
	"fraudengine/internal/model"
	"fraudengine/internal/service"
)

// step is one thing that happened at the bank. Times are in seconds since 1970.
type step struct {
	Do      string `json:"do"`
	At      int64  `json:"at"`
	Account string `json:"account"`

	Segment string `json:"segment"`
	Born    *int64 `json:"born"`
	Owner   string `json:"owner"`

	Kind        string `json:"kind"`
	Device      string `json:"device"`
	Beneficiary string `json:"beneficiary"`

	Txn     string          `json:"txn"`
	Dest    string          `json:"dest"`
	Amount  int64           `json:"amount"`
	Balance int64           `json:"balance"`
	Paid    bool            `json:"paid"`
	Want    *model.Decision `json:"want"`  // only when the money leaves the bank
	Facts   []float32       `json:"facts"` // in the order of the names, which come first in the file
	Names   []string        `json:"names"`

	Probability *float64 `json:"probability"` // only when the bank was recorded with a model

	Case *state `json:"case"`
}

// state is how a case stood at the end.
type state struct {
	Opened, Watched, Review, Received int64
	Signs                             []model.Sign
	ToCheck                           []string
}

// inOneOrder is needed because Python lists payments of the same second as they arrived, and Go by their id.
func (s state) inOneOrder() state {
	s.ToCheck = slices.Sorted(slices.Values(s.ToCheck))
	return s
}

func moment(seconds int64) time.Time { return time.Unix(seconds, 0).UTC() }

func (s step) profile() model.Profile {
	p := model.Profile{OpenedAt: moment(s.At), Segment: s.Segment}
	if s.Born != nil {
		p.Born = moment(*s.Born)
	}
	return p
}

func (s step) payment() model.Payment {
	return model.Payment{Txn: s.Txn, At: moment(s.At), Source: s.Account, Dest: s.Dest, Amount: s.Amount, Kind: s.Kind,
		Device: s.Device, Balance: s.Balance}
}

func (s step) event(ctx context.Context, e service.Services) error {
	return bankfiles.Event{At: moment(s.At), Account: s.Account, Kind: s.Kind, Device: s.Device, Payee: s.Beneficiary}.Save(ctx, e.Customers)
}
