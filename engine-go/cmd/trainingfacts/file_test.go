package main

import (
	"bytes"
	"encoding/json"
	"testing"

	"fraudengine/internal/logic/choices"
)

func TestTheFirstLineHasTheSettingsInUse(t *testing.T) {
	s, err := choices.WithChanges(map[string]any{"money_chain": map[string]any{"within_hours": int64(24)}})
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	file := newFactsFile(&out)
	if err := file.start(s, nil); err != nil {
		t.Fatal(err)
	}
	if err := file.finish(); err != nil {
		t.Fatal(err)
	}
	var first firstLine
	if err := json.Unmarshal(out.Bytes(), &first); err != nil {
		t.Fatal(err)
	}
	if got := first.Settings["money_chain.within_hours"]; got != 24.0 {
		t.Errorf("the chain's hours are %v, want 24", got)
	}
	if got := first.Settings["decisions.hold_at"]; got != nil {
		t.Errorf("a setting the facts do not depend on is there: %v", got)
	}
	if len(first.Facts) != 70 {
		t.Errorf("%d facts, want 70", len(first.Facts))
	}
}

func TestAMissingFactIsRefused(t *testing.T) {
	file := newFactsFile(&bytes.Buffer{})
	file.names = []string{"amount"}
	if err := file.add("TXN1", map[string]float64{"other": 1}); err == nil {
		t.Error("a payment without its facts was written")
	}
}
