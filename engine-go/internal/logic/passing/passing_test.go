package passing

import (
	"testing"
	"time"

	"fraudengine/internal/model"
)

func TestOnlyMoneyThatHadArrivedIsPassedOn(t *testing.T) {
	limits, noon := Limits{Within: 24 * time.Hour, Percent: 80}, time.Date(2026, 3, 2, 12, 0, 0, 0, time.UTC)
	for name, c := range map[string]struct {
		arrived time.Duration
		want    bool
	}{
		"an hour before":           {-time.Hour, true},
		"at the same time":         {0, true},
		"five minutes later":       {5 * time.Minute, false},
		"just within the limit":    {time.Second - 24*time.Hour, true},
		"exactly the limit before": {-24 * time.Hour, false},
	} {
		latest := []model.Movement{{At: noon.Add(c.arrived), Amount: 50_000}}
		if got := limits.PassesOn(model.Payment{At: noon, Amount: 48_000}, latest); got != c.want {
			t.Errorf("%s: got %v", name, got)
		}
	}
}
