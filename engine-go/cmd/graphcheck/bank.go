package main

import (
	"context"
	"time"

	"fraudengine/internal/model"
	"fraudengine/internal/model/settings"
	"fraudengine/internal/postgrestest"
	"fraudengine/internal/repository"
	"fraudengine/internal/service"
)

// bankWithGraph saves payments and reports as the engine does, because the graph's findings need them.
type bankWithGraph struct {
	known       repository.Repositories
	connections *service.Connections
	customers   *service.CustomerService
}

// signed is the time of every warning sign. The recording has none, and the answers do not depend on it.
var signed = time.Date(2026, 8, 1, 12, 0, 0, 0, time.UTC)

func newBank(s settings.Settings, db postgrestest.Database, connections repository.GraphDatabase) bankWithGraph {
	known := repository.New(db.Engine, connections)
	return bankWithGraph{known, service.NewConnections(s, known), service.New(s, known, nil).Customers}
}

func (b bankWithGraph) pay(ctx context.Context, p model.Payment) error {
	passedOn, err := b.connections.PassesOn(ctx, p)
	if err != nil {
		return err
	}
	err = b.known.Transactions.Run(ctx, func(tx repository.Tx) error {
		_, err := b.known.Payments.Add(ctx, tx, p, model.WorkedOut{PassedOn: passedOn, TimesUsual: 1, ChainLength: 1})
		return err
	})
	if err != nil || !passedOn {
		return err
	}
	return b.known.Graph.AddPass(ctx, p.Source, p.Dest)
}

func (b bankWithGraph) report(ctx context.Context, account, seenIn string) error {
	sign := model.SavedSign{Sign: model.Sign{Kind: model.SignReport, Reason: "recorded"}, Standing: model.AsSign, SeenIn: seenIn, At: signed}
	return b.known.Transactions.Run(ctx, func(tx repository.Tx) error {
		return b.known.Reviews.AddSigns(ctx, tx, account, []model.SavedSign{sign}, nil)
	})
}
