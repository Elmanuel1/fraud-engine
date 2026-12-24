// Package scoring turns what the rules found into a score and a decision.
package scoring

import (
	"cmp"
	"slices"

	"fraudengine/internal/logic/choices"
	"fraudengine/internal/model"
	"fraudengine/internal/model/settings"
)

// Judge decides with one version of the settings.
type Judge struct {
	levels             settings.Decisions
	learned            settings.LearnedModel
	controlSignsToStop int
	fingerprint        string
}

func NewJudge(s settings.Settings) Judge {
	return Judge{s.Decisions, s.LearnedModel, s.Combining.ControlSignsToStop, choices.Fingerprint(s)}
}

// Decide goes by the kind of fraud with the highest score.
func (j Judge) Decide(e model.Evidence) model.Decision {
	scores := j.scores(e)
	if len(scores) == 0 {
		return model.Decision{Action: model.Allow, Settings: j.fingerprint}
	}
	highest := slices.MaxFunc(scores, func(a, b score) int { return cmp.Compare(a.points, b.points) })
	decision := model.Decision{Action: j.action(highest.points), Score: highest.points, Reasons: reasons(highest.hits),
		Fraud: highest.fraud, Settings: j.fingerprint}
	if decision.Action == model.Allow {
		decision.Fraud = ""
	}
	return decision
}

func (j Judge) action(points int) model.Action {
	switch {
	case points >= j.levels.BlockAt:
		return model.Block
	case points >= j.levels.HoldAt:
		return model.Hold
	case points >= j.levels.VerifyAt:
		return model.Verify
	}
	return model.Allow
}

func reasons(hits []model.Hit) (all []string) {
	slices.SortFunc(hits, func(a, b model.Hit) int {
		return cmp.Or(cmp.Compare(b.Points, a.Points), cmp.Compare(b.Reason, a.Reason))
	})
	for _, hit := range hits {
		all = append(all, hit.Reason)
	}
	return all
}
