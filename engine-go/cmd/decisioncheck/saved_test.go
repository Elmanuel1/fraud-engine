package main

import (
	"testing"
	"time"

	"fraudengine/internal/logic/choices"
	"fraudengine/internal/model"
)

func TestTheCheckGoesByTheChosenSettings(t *testing.T) {
	changed, err := choices.WithChanges(map[string]any{
		"payment_pattern": map[string]any{"usual_after_payments": int64(1)},
		"money_chain":     map[string]any{"within_hours": int64(1)},
	})
	if err != nil {
		t.Fatal(err)
	}
	usual, err := choices.Default()
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		name  string
		check savedCheck
		want  saved
	}{{"defaults", newSavedCheck(usual), saved{chainLength: 2, timesUsual: 1}}, {"changed", newSavedCheck(changed), saved{chainLength: 1, timesUsual: 2}}} {
		at := time.Date(2026, 3, 2, 12, 0, 0, 0, time.UTC)
		c.check.add(model.Payment{Txn: "1", At: at, Source: "Bola", Dest: "Chidi", Amount: 100})
		c.check.add(model.Payment{Txn: "2", At: at, Source: "Ada", Dest: "Bola", Amount: 200})
		c.check.add(model.Payment{Txn: "3", At: at.Add(2 * time.Hour), Source: "Bola", Dest: "Chidi", Amount: 200})
		if got := c.check.want["3"]; got != c.want {
			t.Errorf("%s: got %+v, want %+v", c.name, got, c.want)
		}
	}
}

func TestAPaymentOfNothingContinuesAChain(t *testing.T) {
	s, err := choices.Default()
	if err != nil {
		t.Fatal(err)
	}
	c := newSavedCheck(s)
	c.add(model.Payment{Txn: "1", Source: "Ada", Dest: "Bola"})
	c.add(model.Payment{Txn: "2", Source: "Bola", Dest: "Chidi"})
	if got := c.want["2"].chainLength; got != 2 {
		t.Errorf("got %d, the engine saves 2", got)
	}
}
