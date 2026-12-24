package scoring

import (
	"fmt"
	"slices"

	"fraudengine/internal/model"
)

// IsDoubtedRefusal says whether the learned model doubts that a refused payment is fraud.
func (j Judge) IsDoubtedRefusal(d model.Decision, probability float64) bool {
	return d.Action == model.Block && j.doubts(probability)
}

// WithModel lets the learned model stop a payment that the rules missed, and turn a stop it doubts into a request for
// proof. A refusal needs a person: it becomes a request only when one is about to look at an account of the payment.
func (j Judge) WithModel(d model.Decision, probability float64, inReview bool) model.Decision {
	note := fmt.Sprintf("learned model: %.0f%% likely to be fraud", probability*100)
	switch {
	case !stopped(d) && probability >= share(j.learned.StopPercent):
		d.Action, d.Score, d.Reasons = model.Hold, max(j.levels.HoldAt, d.Score), slices.Concat([]string{note}, d.Reasons)
		if d.Fraud == "" {
			d.Fraud = model.UnusualFraud
		}
	case j.IsDoubtedRefusal(d, probability) && !inReview:
		d.Action, d.Score, d.Reasons = model.Hold, min(d.Score, j.levels.BlockAt-1), slices.Concat(d.Reasons, []string{note})
	case stopped(d) && j.doubts(probability):
		d.Action, d.Score, d.Reasons = model.Verify, j.levels.HoldAt-1, slices.Concat(d.Reasons, []string{note})
	}
	d.Warn = !stopped(d) && probability >= share(j.learned.WarnPercent)
	return d
}

func (j Judge) doubts(probability float64) bool { return probability < share(j.learned.AgreePercent) }

func stopped(d model.Decision) bool { return d.Action == model.Hold || d.Action == model.Block }

func share(percent int) float64 { return float64(percent) / 100 }
