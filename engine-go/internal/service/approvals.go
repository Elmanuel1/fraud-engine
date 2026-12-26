package service

import (
	"context"
	"fmt"

	"fraudengine/internal/logic/choices"
	"fraudengine/internal/model/settings"
)

// Approve puts a draft in use. Somebody other than its writer must do it.
func (s *SettingsService) Approve(ctx context.Context, id int64, act settings.Act) error {
	draft, err := s.waiting(ctx, id, act)
	if err != nil {
		return err
	}
	if _, err := choices.Stored(draft.Stored); err != nil {
		return err
	}
	return s.versions.Approve(ctx, draft, act)
}

// Reject closes a draft without using it. Somebody other than its writer must do it.
func (s *SettingsService) Reject(ctx context.Context, id int64, act settings.Act) error {
	if _, err := s.waiting(ctx, id, act); err != nil {
		return err
	}
	return s.versions.Reject(ctx, id, act)
}

func (s *SettingsService) waiting(ctx context.Context, id int64, act settings.Act) (settings.Version, error) {
	if act.By == "" {
		return settings.Version{}, settings.ErrIncomplete
	}
	draft, err := s.versions.Find(ctx, id)
	if err != nil {
		return settings.Version{}, err
	}
	if draft.Status != settings.Draft {
		return settings.Version{}, settings.ErrNotDraft
	}
	if draft.WrittenBy == act.By {
		return settings.Version{}, settings.ErrSamePerson
	}
	return draft, nil
}

// Rollback puts an earlier version back in use at once, as a new version. It was approved the first time.
func (s *SettingsService) Rollback(ctx context.Context, id int64, act settings.Act) (int64, error) {
	if act.By == "" || act.Note == "" {
		return 0, settings.ErrIncomplete
	}
	earlier, err := s.versions.Find(ctx, id)
	if err != nil {
		return 0, err
	}
	if earlier.Status != settings.Replaced {
		return 0, settings.ErrNeverReplaced
	}
	before, err := choices.Stored(earlier.Stored)
	if err != nil {
		return 0, err
	}
	_, basedOn, err := s.inUse(ctx)
	if err != nil {
		return 0, err
	}
	act.Note = fmt.Sprintf("Back to version %d: %s", id, act.Note)
	version, err := written(before, basedOn, settings.Rollback, act)
	if err != nil {
		return 0, err
	}
	return s.versions.AddLive(ctx, version)
}
