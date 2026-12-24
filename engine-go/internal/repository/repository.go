// Package repository holds all the database code: SQL for PostgreSQL, and Cypher for the graph. Several servers can use
// the same databases at once.
package repository

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Repositories are everything the engine reads and saves.
type Repositories struct {
	Transactions Transactions
	Customers    *CustomerRepository
	Payments     *PaymentRepository
	Reviews      *ReviewRepository
	HeldPayments *HeldPaymentRepository
	Settings     *SettingsRepository
	Graph        *GraphRepository
}

func New(db *pgxpool.Pool, graph GraphDatabase) Repositories {
	return Repositories{Transactions{db}, &CustomerRepository{db}, &PaymentRepository{db}, &ReviewRepository{db},
		&HeldPaymentRepository{db}, &SettingsRepository{db}, &GraphRepository{graph}}
}

// Tx is a transaction that several repositories can take part in.
type Tx = pgx.Tx

type Transactions struct {
	db *pgxpool.Pool
}

// Run saves everything that work does, or nothing when it fails.
func (t Transactions) Run(ctx context.Context, work func(Tx) error) error {
	return pgx.BeginFunc(ctx, t.db, work)
}

type sender interface {
	SendBatch(ctx context.Context, b *pgx.Batch) pgx.BatchResults
}

func run(ctx context.Context, to sender, b *pgx.Batch) error { return to.SendBatch(ctx, b).Close() }

// ifAny leaves the values as they are when there is no row.
func ifAny(row pgx.Row, values ...any) error {
	err := row.Scan(values...)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	return err
}
