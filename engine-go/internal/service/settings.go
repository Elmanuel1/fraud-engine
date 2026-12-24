package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"fraudengine/internal/logic/choices"
	"fraudengine/internal/model/settings"
	"fraudengine/internal/repository"
)

// SettingsService lets the bank change its settings. One person writes a change, and another approves it.
type SettingsService struct {
	versions *repository.SettingsRepository
}

func NewSettingsService(known repository.Repositories) *SettingsService {
	return &SettingsService{known.Settings}
}

// All gives the newest version first.
func (s *SettingsService) All(ctx context.Context) ([]settings.Version, error) {
	return s.versions.All(ctx)
}

func (s *SettingsService) Find(ctx context.Context, id int64) (settings.Version, error) {
	return s.versions.Find(ctx, id)
}

// InUse gives our defaults until the bank has a live version.
func (s *SettingsService) InUse(ctx context.Context) (settings.Settings, error) {
	live, _, err := s.inUse(ctx)
	return live, err
}

// LiveID is quick to ask, and changes whenever other settings come into use. It is 0 for our defaults.
func (s *SettingsService) LiveID(ctx context.Context) (int64, error) { return s.versions.LiveID(ctx) }

// inUse also gives the live version's id, or nil when our defaults are in use.
func (s *SettingsService) inUse(ctx context.Context) (settings.Settings, *int64, error) {
	live, err := s.versions.Live(ctx)
	if errors.Is(err, settings.ErrNotFound) {
		defaults, err := choices.Default()
		return defaults, nil, err
	}
	if err != nil {
		return settings.Settings{}, nil, err
	}
	stored, err := choices.Stored(live.Stored)
	return stored, &live.ID, err
}

// Change writes a draft of the settings in use with these changes.
func (s *SettingsService) Change(ctx context.Context, changes map[string]any, act settings.Act) (int64, error) {
	return s.draft(ctx, settings.Change, act, func(inUse settings.Settings) (settings.Settings, error) {
		return choices.Change(inUse, changes)
	})
}

// Reset writes a draft of our defaults.
func (s *SettingsService) Reset(ctx context.Context, act settings.Act) (int64, error) {
	return s.draft(ctx, settings.Reset, act, func(settings.Settings) (settings.Settings, error) { return choices.Default() })
}

// BringBackOne writes a draft with one setting, such as rules.sim_swap.points, as it was in an earlier version.
func (s *SettingsService) BringBackOne(ctx context.Context, name string, id int64, act settings.Act) (int64, error) {
	earlier, err := s.versions.Find(ctx, id)
	if err != nil {
		return 0, err
	}
	before, err := choices.Stored(earlier.Stored)
	if err != nil {
		return 0, err
	}
	return s.draft(ctx, settings.Change, act, func(inUse settings.Settings) (settings.Settings, error) {
		return choices.Take(inUse, name, before)
	})
}

type rewrite func(inUse settings.Settings) (settings.Settings, error)

func (s *SettingsService) draft(ctx context.Context, source settings.Source, act settings.Act, change rewrite) (int64, error) {
	if act.By == "" || act.Note == "" {
		return 0, settings.ErrIncomplete
	}
	inUse, basedOn, err := s.inUse(ctx)
	if err != nil {
		return 0, err
	}
	changed, err := change(inUse)
	if err != nil {
		return 0, err
	}
	if choices.Fingerprint(changed) == choices.Fingerprint(inUse) {
		return 0, settings.ErrNothingNew
	}
	version, err := written(changed, basedOn, source, act)
	if err != nil {
		return 0, err
	}
	return s.versions.AddDraft(ctx, version)
}

func written(s settings.Settings, basedOn *int64, source settings.Source, act settings.Act) (settings.Version, error) {
	text, err := json.Marshal(s)
	if err != nil {
		return settings.Version{}, fmt.Errorf("write the settings: %w", err)
	}
	return settings.Version{BasedOn: basedOn, Stored: text, Fingerprint: choices.Fingerprint(s), Source: source, Note: act.Note,
		WrittenBy: act.By, WrittenAt: act.At}, nil
}
