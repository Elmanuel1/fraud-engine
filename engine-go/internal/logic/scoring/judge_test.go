package scoring

import (
	"slices"
	"testing"

	"fraudengine/internal/logic/choices"
	"fraudengine/internal/model"
	"fraudengine/internal/model/settings"
)

func ours(t *testing.T) settings.Settings {
	t.Helper()
	s, err := choices.Default()
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func hits(points ...int) (all []model.Hit) {
	for _, p := range points {
		all = append(all, model.Hit{Points: p, Reason: "a reason"})
	}
	return all
}

func TestTheScoreSetsTheAction(t *testing.T) {
	judge := NewJudge(ours(t))
	for points, want := range map[int]model.Action{34: model.Allow, 35: model.Verify, 59: model.Verify, 60: model.Hold, 89: model.Hold, 90: model.Block, 300: model.Block} {
		got := judge.Decide(model.Evidence{Spending: hits(points)})
		if got.Action != want || got.Score != min(100, points) {
			t.Errorf("%d points gave %+v, want %s", points, got, want)
		}
	}
}

func TestNothingSuspiciousIsAllowed(t *testing.T) {
	s := ours(t)
	got := NewJudge(s).Decide(model.Evidence{})
	if got.Action != model.Allow || got.Score != 0 || got.Fraud != "" || got.Settings != choices.Fingerprint(s) {
		t.Errorf("got %+v", got)
	}
}

func TestSignsOfDifferentFraudsDoNotAddUp(t *testing.T) {
	got := NewJudge(ours(t)).Decide(model.Evidence{Access: hits(30), Sender: hits(40)})
	if got.Score != 40 || got.Fraud != model.MuleFraud {
		t.Errorf("got %+v", got)
	}
}

func TestOneSignOfControlCannotStopAPayment(t *testing.T) {
	judge := NewJudge(ours(t))
	for _, c := range []struct {
		name     string
		evidence model.Evidence
		want     int
	}{
		{"one sign", model.Evidence{Control: hits(30), Spending: hits(50)}, 59},
		{"enough without it", model.Evidence{Control: hits(30), Spending: hits(70)}, 70},
		{"two signs", model.Evidence{Control: hits(30, 30), Spending: hits(20)}, 80},
		{"tied to a suspicious account", model.Evidence{Control: hits(30), Receiver: hits(50)}, 80},
		{"made on a reported phone", model.Evidence{Control: hits(30), ReportedPhone: hits(50)}, 80},
	} {
		if got := judge.Decide(c.evidence); got.Score != c.want {
			t.Errorf("%s: got %+v, want %d", c.name, got, c.want)
		}
	}
}

func TestTheStrongestReasonComesFirst(t *testing.T) {
	got := NewJudge(ours(t)).Decide(model.Evidence{Spending: []model.Hit{{Points: 10, Reason: "small"}, {Points: 40, Reason: "large"}}})
	if !slices.Equal(got.Reasons, []string{"large", "small"}) {
		t.Errorf("got %v", got.Reasons)
	}
}
