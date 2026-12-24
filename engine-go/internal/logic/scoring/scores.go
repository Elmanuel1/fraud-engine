package scoring

import (
	"slices"

	"fraudengine/internal/model"
)

// score is how much points to one kind of fraud. Each kind has its own, so weak signs of different kinds never add up.
type score struct {
	fraud  model.Fraud
	points int
	hits   []model.Hit
}

// scores leaves out a kind of fraud without a sign of its own. When two are equal, the first one counts.
func (j Judge) scores(e model.Evidence) (all []score) {
	unusual := slices.Concat(e.Spending, e.Amount, e.Receiver)
	if len(e.Access)+len(e.Control)+len(e.ReportedPhone) > 0 {
		hits := slices.Concat(e.Access, e.Control, e.ReportedPhone, unusual)
		all = append(all, score{model.TakeoverFraud, j.takeover(e, Total(hits)), hits})
	}
	if len(e.Sender) > 0 {
		hits := slices.Concat(e.Sender, e.Spending, e.Receiver)
		all = append(all, score{model.MuleFraud, Total(hits), hits})
	}
	if len(unusual) > 0 {
		all = append(all, score{model.ScamFraud, Total(unusual), unusual})
	}
	for i := range all {
		all[i].points = min(100, all[i].points)
	}
	return all
}

// takeover keeps too few signs of control from stopping a payment, because people really do swap SIMs and raise limits.
// They can stop it when the graph ties the payment to a suspicious account.
func (j Judge) takeover(e model.Evidence, points int) int {
	tied := len(e.Receiver)+len(e.ReportedPhone) > 0
	if len(e.Control) == 0 || len(e.Control) >= j.controlSignsToStop || tied {
		return points
	}
	return max(points-Total(e.Control), min(points, j.levels.HoldAt-1))
}

// Total adds up the points.
func Total(hits []model.Hit) (points int) {
	for _, hit := range hits {
		points += hit.Points
	}
	return points
}
