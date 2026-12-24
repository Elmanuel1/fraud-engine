package main

import (
	"fmt"

	"fraudengine/internal/logic/rules"
	"fraudengine/internal/model"
)

func ask(book rules.Rulebook, r record) ([][]any, error) {
	c := r.Case
	outgoing := rules.Outgoing{Payment: c.Payment.payment(), Customer: c.Sender.customer(c.Payment)}
	incoming := rules.Incoming{Payment: c.Payment.payment(), Customer: c.Receiver.customer(), SharesPhone: c.Shares,
		AccountsHeld: c.Held, RecordsStart: when(c.Start)}
	found := model.Findings{Reports: c.Links.Reports, Watchlisted: c.Links.Watchlisted, MovesMoneyFast: c.Links.Fast,
		PhoneWithReported: c.Links.Phone, OwnerWithReported: c.Links.Owner, MoneyFromReported: c.Links.From,
		DestinationWithReported: c.Links.Destination, Ring: model.Ring{Members: c.Links.Members, Kinds: c.Links.Kinds}}
	switch r.Group {
	case "phone":
		return hits(book.Access.Ask(outgoing)), nil
	case "control":
		return hits(book.Control.Ask(outgoing)), nil
	case "spending":
		return hits(book.Spending.Ask(outgoing)), nil
	case "amount":
		return hits(book.Amount.Ask(outgoing)), nil
	case "watched":
		return hits(book.Watched.Ask(rules.OnWatch{At: outgoing.Payment.At, Signs: c.Signs, From: when(c.From)})), nil
	case "account":
		return hits(book.Account.Ask(found)), nil
	case "reported_phone":
		return hits(book.ReportedPhone.Ask(c.Users)), nil
	case "ring":
		return signs(book.Ring.Ask(found)), nil
	case "payer":
		return signs(book.Payer.Ask(rules.Scored{Payment: outgoing.Payment, Points: c.Points})), nil
	case "incoming":
		return signs(book.Warnings.Ask(incoming)), nil
	case "background":
		return signs(book.Background.Ask(incoming)), nil
	}
	return nil, fmt.Errorf("unknown group %q", r.Group)
}

func hits(found []model.Hit) (answers [][]any) {
	for _, hit := range found {
		answers = append(answers, []any{float64(hit.Points), hit.Reason})
	}
	return answers
}

func signs(found []model.Sign) (answers [][]any) {
	for _, sign := range found {
		answers = append(answers, []any{sign.Kind, sign.Reason})
	}
	return answers
}
