package service

import (
	"context"
	"log/slog"

	"fraudengine/internal/logic/choices"
	"fraudengine/internal/logic/facts"
	"fraudengine/internal/logic/learned"
	"fraudengine/internal/logic/passing"
	"fraudengine/internal/logic/rules"
	"fraudengine/internal/logic/scoring"
	"fraudengine/internal/logic/suspicion"
	"fraudengine/internal/model"
	"fraudengine/internal/model/settings"
)

// LiveSettings are the settings the bank approved.
type LiveSettings interface {
	// LiveID changes whenever other settings come into use.
	LiveID(ctx context.Context) (int64, error)
	InUse(ctx context.Context) (settings.Settings, error)
}

// choice is one version of the settings, and what follows from it.
type choice struct {
	settings    settings.Settings
	fingerprint string
	rules       rules.Rulebook
	judge       scoring.Judge
	passing     passing.Limits
	chains      passing.ChainLimits
	suspicion   suspicion.Limits
	facts       facts.Maker
}

func choose(s settings.Settings) choice {
	return choice{s, choices.Fingerprint(s), rules.New(s), scoring.NewJudge(s), passing.LimitsFrom(s), passing.ChainLimitsFrom(s),
		suspicion.LimitsFrom(s), facts.NewMaker(s)}
}

// inUse is what all services go by. They share one, so new settings reach every service at once.
type inUse struct {
	live    LiveSettings
	liveID  int64
	learned *model.Forest // nil when the rules decide alone
	choice
}

// follow uses newly approved settings from this payment on. Payments must not stop because the settings cannot be read,
// so the engine then goes on with those it has, and tries again at the next payment.
func (now *inUse) follow(ctx context.Context) {
	id, err := now.live.LiveID(ctx)
	if err == nil && id == now.liveID {
		return
	}
	var latest settings.Settings
	if err == nil {
		latest, err = now.live.InUse(ctx)
	}
	if err != nil {
		slog.WarnContext(ctx, "cannot read the live settings, still using the earlier ones", "settings", now.fingerprint, "error", err)
		return
	}
	now.liveID = id // also when they are refused below, so the error is logged once
	if err := now.use(ctx, latest); err != nil {
		slog.ErrorContext(ctx, "the approved settings do not fit the model, still using the earlier ones", "settings", now.fingerprint, "error", err)
		return
	}
	slog.InfoContext(ctx, "using other settings", "settings", now.fingerprint)
}

// use refuses settings that take away a fact the model reads.
func (now *inUse) use(ctx context.Context, s settings.Settings) error {
	next := choose(s)
	if now.learned == nil {
		now.choice = next
		return nil
	}
	if err := learned.CanRead(now.learned, next.facts.Example()); err != nil {
		return err
	}
	if changed := learned.Changed(now.learned, s); len(changed) > 0 {
		slog.WarnContext(ctx, "train the model again: it learned with other settings", "settings", next.fingerprint, "changed", changed)
	}
	now.choice = next
	return nil
}

type neverChanges struct{}

func (neverChanges) LiveID(context.Context) (int64, error)                { return 0, nil }
func (neverChanges) InUse(context.Context) (s settings.Settings, _ error) { return s, nil }
