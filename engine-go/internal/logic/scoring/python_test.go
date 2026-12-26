package scoring

import (
	"bufio"
	"bytes"
	"encoding/json"
	"os"
	"slices"
	"testing"

	"fraudengine/internal/model"
	"fraudengine/internal/model/settings"
)

// judged is evidence that Python judged, and its decision.
type judged struct {
	Levels   settings.Decisions `json:"levels"`
	Control  int                `json:"control"`
	Evidence model.Evidence     `json:"evidence"`
	Want     model.Decision     `json:"want"`
}

func TestDecisionsAreTheSameAsInPython(t *testing.T) {
	text, err := os.ReadFile("testdata/python_decisions.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	lines, seen := bufio.NewScanner(bytes.NewReader(text)), map[model.Action]int{}
	for lines.Scan() {
		var c judged
		if err := json.Unmarshal(lines.Bytes(), &c); err != nil {
			t.Fatal(err)
		}
		got, want := Judge{levels: c.Levels, controlSignsToStop: c.Control}.Decide(c.Evidence), c.Want
		same := got.Action == want.Action && got.Score == want.Score && got.Fraud == want.Fraud && slices.Equal(got.Reasons, want.Reasons)
		if !same {
			t.Fatalf("%s\ngot %+v", lines.Text(), got)
		}
		seen[got.Action]++
	}
	if len(seen) != 4 {
		t.Errorf("only these actions were compared: %v", seen)
	}
	t.Log(seen)
}
