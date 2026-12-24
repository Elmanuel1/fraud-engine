package repository

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"fraudengine/internal/model/settings"
)

// SettingsRepository is the settings_versions table.
type SettingsRepository struct {
	db *pgxpool.Pool
}

const selectVersions = `SELECT id, status, based_on, settings, fingerprint, source, note, written_by, written_at,
	decided_by, decided_at FROM settings_versions `

// All gives the newest version first.
func (r *SettingsRepository) All(ctx context.Context) ([]settings.Version, error) {
	rows, err := r.db.Query(ctx, selectVersions+`ORDER BY id DESC`)
	if err != nil {
		return nil, fmt.Errorf("list the settings versions: %w", err)
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[settings.Version])
}

func (r *SettingsRepository) Find(ctx context.Context, id int64) (settings.Version, error) {
	return r.one(ctx, selectVersions+`WHERE id = $1`, id)
}

// Live gives settings.ErrNotFound until the bank has approved a version.
func (r *SettingsRepository) Live(ctx context.Context) (settings.Version, error) {
	return r.one(ctx, selectVersions+`WHERE status = $1`, settings.Live)
}

// LiveID is quick to ask. It is 0 until the bank has approved a version.
func (r *SettingsRepository) LiveID(ctx context.Context) (id int64, err error) {
	if err := ifAny(r.db.QueryRow(ctx, `SELECT id FROM settings_versions WHERE status = 'LIVE'`), &id); err != nil {
		return 0, fmt.Errorf("find the live settings: %w", err)
	}
	return id, nil
}

func (r *SettingsRepository) one(ctx context.Context, query string, with any) (settings.Version, error) {
	rows, err := r.db.Query(ctx, query, with)
	if err != nil {
		return settings.Version{}, fmt.Errorf("find a settings version: %w", err)
	}
	version, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByPos[settings.Version])
	if errors.Is(err, pgx.ErrNoRows) {
		return settings.Version{}, settings.ErrNotFound
	}
	return version, err
}

// AddDraft saves a version that waits for a second person.
func (r *SettingsRepository) AddDraft(ctx context.Context, v settings.Version) (id int64, err error) {
	err = r.db.QueryRow(ctx, `INSERT INTO settings_versions
		(status, based_on, settings, fingerprint, source, note, written_by, written_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8) RETURNING id`,
		settings.Draft, v.BasedOn, v.Stored, v.Fingerprint, v.Source, v.Note, v.WrittenBy, v.WrittenAt).Scan(&id)
	if err != nil {
		return 0, fmt.Errorf("write the draft: %w", err)
	}
	return id, nil
}

// AddLive puts a new version in use at once, in place of the one it is based on.
func (r *SettingsRepository) AddLive(ctx context.Context, v settings.Version) (id int64, err error) {
	err = pgx.BeginFunc(ctx, r.db, func(tx pgx.Tx) error {
		if err := replace(ctx, tx, v.BasedOn); err != nil {
			return err
		}
		return tx.QueryRow(ctx, `INSERT INTO settings_versions
			(status, based_on, settings, fingerprint, source, note, written_by, written_at, decided_by, decided_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $7, $8) RETURNING id`,
			settings.Live, v.BasedOn, v.Stored, v.Fingerprint, v.Source, v.Note, v.WrittenBy, v.WrittenAt).Scan(&id)
	})
	return id, outdatedIfTwoLive(err)
}

// Approve puts a draft in use, in place of the version it is based on.
func (r *SettingsRepository) Approve(ctx context.Context, draft settings.Version, act settings.Act) error {
	err := pgx.BeginFunc(ctx, r.db, func(tx pgx.Tx) error {
		if err := replace(ctx, tx, draft.BasedOn); err != nil {
			return err
		}
		return decide(ctx, tx, draft.ID, settings.Live, act)
	})
	return outdatedIfTwoLive(err)
}

// Reject closes a draft without using it.
func (r *SettingsRepository) Reject(ctx context.Context, id int64, act settings.Act) error {
	return pgx.BeginFunc(ctx, r.db, func(tx pgx.Tx) error { return decide(ctx, tx, id, settings.Rejected, act) })
}

const uniqueViolation = "23505"

func decide(ctx context.Context, tx pgx.Tx, id int64, status settings.Status, act settings.Act) error {
	// Two people can decide at once. Only the first still finds a draft.
	done, err := tx.Exec(ctx, `UPDATE settings_versions SET status = $1, decided_by = $2, decided_at = $3
		WHERE id = $4 AND status = $5`, status, act.By, act.At, id, settings.Draft)
	if err != nil {
		return fmt.Errorf("decide on settings version %d: %w", id, err)
	}
	if done.RowsAffected() == 0 {
		return settings.ErrNotDraft
	}
	return nil
}

// replace takes the version in use out of use. It must still be the one the new version was based on.
func replace(ctx context.Context, tx pgx.Tx, basedOn *int64) error {
	if basedOn == nil {
		return nil // if another version went live first, the index one_live_version refuses the second
	}
	done, err := tx.Exec(ctx, `UPDATE settings_versions SET status = $1 WHERE id = $2 AND status = $3`, settings.Replaced, *basedOn, settings.Live)
	if err != nil {
		return fmt.Errorf("replace settings version %d: %w", *basedOn, err)
	}
	if done.RowsAffected() == 0 {
		return settings.ErrOutdated
	}
	return nil
}

func outdatedIfTwoLive(err error) error {
	var refused *pgconn.PgError
	if errors.As(err, &refused) && refused.Code == uniqueViolation {
		return settings.ErrOutdated
	}
	return err
}
