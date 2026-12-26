package main

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"time"

	"fraudengine/internal/model"
)

// call is one question or change that Python's graph was given, and its answer.
type call struct {
	Op   string `json:"op"`
	Args struct {
		Account, Device, Owner, Txn, Source, Dest, Besides string
		At                                                 time.Time
		Amount                                             int64
		PaidTo                                             string `json:"paid_to"`
		StolenWith                                         string `json:"stolen_with"`
	} `json:"args"`
	Answer json.RawMessage `json:"answer"`

	number int
}

func answered[T any](answer T, err error) (any, bool, error) { return answer, true, err }

func (b bankWithGraph) ask(ctx context.Context, c call) (answer any, asked bool, err error) {
	a, g := c.Args, b.known.Graph
	switch c.Op {
	case "add_device_use":
		return nil, false, g.AddPhone(ctx, a.Account, a.Device)
	case "add_owner":
		return nil, false, g.AddOwner(ctx, a.Account, a.Owner)
	case "add_payment":
		return nil, false, b.pay(ctx, model.Payment{Txn: a.Txn, At: a.At, Source: a.Source, Dest: a.Dest, Amount: a.Amount, Kind: model.Transfer})
	case "add_report":
		return nil, false, b.report(ctx, a.Account, "report "+strconv.Itoa(c.number))
	case "add_listed":
		return nil, false, b.customers.Listed(ctx, a.Account, signed)
	case "clear_victim":
		return nil, false, b.connections.ClearVictim(ctx, a.Account, a.PaidTo, a.StolenWith)
	case "accounts_held":
		return answered(g.AccountsHeld(ctx, a.Account))
	case "shares_phone":
		return answered(g.SharesPhone(ctx, a.Account))
	case "moves_money_fast":
		return answered(b.connections.MovesMoneyFast(ctx, a.Account))
	case "reported_users":
		users, err := b.connections.ReportedUsers(ctx, a.Device, a.Besides)
		return append([]string{}, users...), true, err
	case "links":
		l, err := b.connections.Findings(ctx, a.Account)
		fast := any(false)
		if l.MovesMoneyFast {
			fast = 3 // Python answers with the hours
		}
		return map[string]any{"reports": l.Reports, "watchlisted": l.Watchlisted, "moves_money_fast": fast,
			"phone_with_reported": l.PhoneWithReported, "owner_with_reported": l.OwnerWithReported,
			"money_from_reported": l.MoneyFromReported, "destination_with_reported": l.DestinationWithReported,
			"ring": [][]string{append([]string{}, l.Ring.Members...), append([]string{}, l.Ring.Kinds...)}}, true, err
	}
	return nil, false, fmt.Errorf("unknown call %q", c.Op)
}
