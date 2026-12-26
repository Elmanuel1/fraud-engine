package service

import (
	"context"
	"log/slog"

	"fraudengine/internal/logic/choices"
	"fraudengine/internal/logic/facts"
	"fraudengine/internal/logic/passing"
	"fraudengine/internal/logic/rules"
	"fraudengine/internal/logic/scoring"
	"fraudengine/internal/logic/suspicion"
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
	live   LiveSettings
	liveID int64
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
	now.choice, now.liveID = choose(latest), id
	slog.InfoContext(ctx, "using other settings", "settings", now.fingerprint)
}

type neverChanges struct{}

func (neverChanges) LiveID(context.Context) (int64, error)                { return 0, nil }
func (neverChanges) InUse(context.Context) (s settings.Settings, _ error) { return s, nil }
