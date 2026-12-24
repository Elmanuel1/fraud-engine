package repository

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"fraudengine/internal/model"
)

// ReviewRepository is the warning_signs and reviews tables.
type ReviewRepository struct {
	db *pgxpool.Pool
}

// Read gives what was saved about each account. It is empty for one that never had a warning sign.
func (r *ReviewRepository) Read(ctx context.Context, accounts ...string) (map[string]model.CaseHistory, error) {
	return readCases(ctx, r.db, accounts)
}

// accountLock keeps two servers from adding to one account at the same time.
const accountLock = 2

// Lock reads one account, which nobody else can change until the transaction ends.
func (r *ReviewRepository) Lock(ctx context.Context, tx Tx, account string) (model.CaseHistory, error) {
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock($1, hashtext($2))`, accountLock, account); err != nil {
		return model.CaseHistory{}, fmt.Errorf("lock account %s: %w", account, err)
	}
	found, err := readCases(ctx, tx, []string{account})
	return found[account], err
}

func readCases(ctx context.Context, from sender, accounts []string) (map[string]model.CaseHistory, error) {
	found, b := make(map[string]model.CaseHistory, len(accounts)), &pgx.Batch{}
	readReviews(b, accounts, found)
	readSigns(b, accounts, found)
	if err := run(ctx, from, b); err != nil {
		return nil, fmt.Errorf("read the warning signs of %v: %w", accounts, err)
	}
	return found, nil
}

func readReviews(b *pgx.Batch, accounts []string, into map[string]model.CaseHistory) {
	b.Queue(`SELECT account_id, sent_at, coalesce(verdict, ''), coalesce(decided_by, ''), decided_at, coalesce(note, ''),
		coalesce(last_sign_id, 0) FROM reviews WHERE account_id = ANY($1) ORDER BY review_id`, accounts).Query(func(rows pgx.Rows) error {
		var account string
		var one model.SavedReview
		a := &one.Answer
		_, err := pgx.ForEachRow(rows, []any{&account, &one.SentAt, &a.Verdict, &a.By, &one.DecidedAt, &a.Note, &one.Covers}, func() error {
			history := into[account]
			history.Reviews = append(history.Reviews, one)
			into[account] = history
			return nil
		})
		return err
	})
}

func readSigns(b *pgx.Batch, accounts []string, into map[string]model.CaseHistory) {
	b.Queue(`SELECT account_id, sign_id, kind, standing, reason, coalesce(seen_in, ''), seen_at FROM warning_signs
		WHERE account_id = ANY($1) ORDER BY sign_id`, accounts).Query(func(rows pgx.Rows) error {
		var account string
		var s model.SavedSign
		_, err := pgx.ForEachRow(rows, []any{&account, &s.ID, &s.Kind, &s.Standing, &s.Reason, &s.SeenIn, &s.At}, func() error {
			history := into[account]
			history.Signs = append(history.Signs, s)
			into[account] = history
			return nil
		})
		return err
	})
}

// AddSigns saves new warning signs of one account, and sends it to a person when sendAt is given.
func (r *ReviewRepository) AddSigns(ctx context.Context, tx Tx, account string, signs []model.SavedSign, sendAt *time.Time) error {
	b := &pgx.Batch{}
	for _, s := range signs {
		b.Queue(`INSERT INTO warning_signs (account_id, kind, standing, reason, seen_in, seen_at) VALUES ($1, $2, $3, $4, $5, $6)`,
			account, s.Kind, s.Standing, s.Reason, s.SeenIn, s.At)
	}
	if sendAt != nil {
		b.Queue(`INSERT INTO reviews (account_id, sent_at) VALUES ($1, $2)`, account, *sendAt)
	}
	if err := run(ctx, tx, b); err != nil {
		return fmt.Errorf("save the warning signs of %s: %w", account, err)
	}
	return nil
}

// AddAnswer fills in the review that waits, or adds one when nobody asked for it.
func (r *ReviewRepository) AddAnswer(ctx context.Context, tx Tx, account string, a model.Answer, covers int64) error {
	waiting, err := tx.Exec(ctx, `UPDATE reviews SET verdict = $2, decided_by = $3, decided_at = $4, note = $5, last_sign_id = $6
		WHERE account_id = $1 AND verdict IS NULL`, account, a.Verdict, a.By, a.At, a.Note, covers)
	if err == nil && waiting.RowsAffected() == 0 {
		_, err = tx.Exec(ctx, `INSERT INTO reviews (account_id, verdict, decided_by, decided_at, note, last_sign_id)
			VALUES ($1, $2, $3, $4, $5, $6)`, account, a.Verdict, a.By, a.At, a.Note, covers)
	}
	if err != nil {
		return fmt.Errorf("save the answer about %s: %w", account, err)
	}
	return nil
}

// Waiting are the accounts a person still has to answer about.
func (r *ReviewRepository) Waiting(ctx context.Context) ([]string, error) {
	return r.accounts(ctx, `SELECT account_id FROM reviews WHERE verdict IS NULL ORDER BY account_id`)
}

// All are the accounts that ever had a warning sign.
func (r *ReviewRepository) All(ctx context.Context) ([]string, error) {
	return r.accounts(ctx, `SELECT DISTINCT account_id FROM warning_signs WHERE standing = 'SIGN' ORDER BY account_id`)
}

func (r *ReviewRepository) accounts(ctx context.Context, query string) ([]string, error) {
	rows, err := r.db.Query(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("list the cases: %w", err)
	}
	accounts, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, fmt.Errorf("list the cases: %w", err)
	}
	return accounts, nil
}
