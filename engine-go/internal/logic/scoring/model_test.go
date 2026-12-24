package scoring

import (
	"reflect"
	"testing"

	"fraudengine/internal/model"
)

func TestWhatTheModelChanges(t *testing.T) {
	scam := func(action model.Action, score int, reasons ...string) model.Decision {
		return model.Decision{Action: action, Score: score, Reasons: reasons, Fraud: model.ScamFraud, Settings: "v1"}
	}
	warned := func(d model.Decision) model.Decision {
		d.Warn = true
		return d
	}
	allowed := model.Decision{Action: model.Allow, Settings: "v1"}
	unusual := model.Decision{Action: model.Hold, Score: 60, Reasons: []string{"learned model: 55% likely to be fraud"}, Fraud: model.UnusualFraud, Settings: "v1"}
	for name, c := range map[string]struct {
		rules       model.Decision
		probability float64
		inReview    bool
		want        model.Decision
	}{
		"allowed, no doubt":           {allowed, 0.149, false, allowed},
		"allowed, unsure":             {allowed, 0.15, false, warned(allowed)},
		"allowed, nearly stopped":     {allowed, 0.549, false, warned(allowed)},
		"allowed, stopped":            {allowed, 0.55, false, unusual},
		"proof, stopped":              {scam(model.Verify, 40, "r"), 0.55, false, scam(model.Hold, 60, "learned model: 55% likely to be fraud", "r")},
		"proof, unsure":               {scam(model.Verify, 40, "r"), 0.3, false, warned(scam(model.Verify, 40, "r"))},
		"held, agreed":                {scam(model.Hold, 70, "r"), 0.4, false, scam(model.Hold, 70, "r")},
		"held, surely agreed":         {scam(model.Hold, 70, "r"), 0.9, false, scam(model.Hold, 70, "r")},
		"held, doubted":               {scam(model.Hold, 70, "r"), 0.1, false, scam(model.Verify, 59, "r", "learned model: 10% likely to be fraud")},
		"held, doubted but unsure":    {scam(model.Hold, 70, "r"), 0.399, false, warned(scam(model.Verify, 59, "r", "learned model: 40% likely to be fraud"))},
		"refused, agreed":             {scam(model.Block, 95, "r"), 0.4, true, scam(model.Block, 95, "r")},
		"refused, doubted":            {scam(model.Block, 95, "r"), 0.3, false, scam(model.Hold, 89, "r", "learned model: 30% likely to be fraud")},
		"refused, doubted, in review": {scam(model.Block, 95, "r"), 0.1, true, scam(model.Verify, 59, "r", "learned model: 10% likely to be fraud")},
		"refused, unsure, in review":  {scam(model.Block, 95, "r"), 0.3, true, warned(scam(model.Verify, 59, "r", "learned model: 30% likely to be fraud"))},
		"half rounds to even":         {scam(model.Hold, 70, "r"), 0.125, false, scam(model.Verify, 59, "r", "learned model: 12% likely to be fraud")},
	} {
		if got := NewJudge(ours(t)).WithModel(c.rules, c.probability, c.inReview); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: got %+v, want %+v", name, got, c.want)
		}
	}
}

func TestOnlyADoubtedRefusalIsShownToAPerson(t *testing.T) {
	judge := NewJudge(ours(t))
	for _, c := range []struct {
		action      model.Action
		probability float64
		want        bool
	}{{model.Block, 0.399, true}, {model.Block, 0.4, false}, {model.Hold, 0.1, false}, {model.Allow, 0.1, false}} {
		if got := judge.IsDoubtedRefusal(model.Decision{Action: c.action}, c.probability); got != c.want {
			t.Errorf("%s at %v: got %v", c.action, c.probability, got)
		}
	}
}

func TestTheModelKeepsAHigherScoreWhenItStops(t *testing.T) {
	s := ours(t)
	s.Decisions.HoldAt = 30
	if got := NewJudge(s).WithModel(model.Decision{Action: model.Verify, Score: 50}, 1, false); got.Score != 50 {
		t.Errorf("got %+v", got)
	}
}
