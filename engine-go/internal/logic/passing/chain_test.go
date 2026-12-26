package passing

import (
	"testing"
	"time"

	"fraudengine/internal/logic/choices"
	"fraudengine/internal/model"
)

func TestAPaymentContinuesTheLongestChainItCanPassOn(t *testing.T) {
	limits := ChainLimits{LeastPercent: 50, MostPercent: 105}
	for name, c := range map[string]struct {
		amount  int64
		arrived []model.Arrived
		want    int
	}{
		"nothing arrived":       {48_000, nil, 1},
		"Bola passes it on":     {48_000, []model.Arrived{{Amount: 50_000, ChainLength: 1}}, 2},
		"exactly 50%":           {25_000, []model.Arrived{{Amount: 50_000, ChainLength: 1}}, 2},
		"just under 50%":        {24_999, []model.Arrived{{Amount: 50_000, ChainLength: 1}}, 1},
		"exactly 105%":          {52_500, []model.Arrived{{Amount: 50_000, ChainLength: 1}}, 2},
		"just over 105%":        {52_501, []model.Arrived{{Amount: 50_000, ChainLength: 1}}, 1},
		"the longest that fits": {50_000, []model.Arrived{{Amount: 50_000, ChainLength: 2}, {Amount: 50_000, ChainLength: 3}, {Amount: 500_000, ChainLength: 9}}, 4},
	} {
		if got := limits.Length(c.amount, c.arrived); got != c.want {
			t.Errorf("%s: got %d, want %d", name, got, c.want)
		}
	}
}

func TestTheChainFollowsTheSettings(t *testing.T) {
	s, err := choices.WithChanges(map[string]any{"money_chain": map[string]any{
		"within_hours": int64(48), "least_percent": int64(60), "most_percent": int64(110), "most_payments": int64(7)}})
	want := ChainLimits{model.Reach{Within: 48 * time.Hour, Most: 7}, 60, 110}
	if got := ChainLimitsFrom(s); err != nil || got != want {
		t.Errorf("got %+v, %v", got, err)
	}
}
