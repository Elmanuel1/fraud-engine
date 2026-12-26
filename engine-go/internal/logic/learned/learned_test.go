package learned

import (
	"bufio"
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// small has one question about the fact "a": 2 or less is 10% fraud, more is 80%.
const small = `{"facts":["a"],"learned_with":{},"trees":[{"left":[1,-1,-1],"right":[2,-1,-1],"fact":[0,-1,-1],"threshold":[2,0,0],"fraud":[0.5,0.1,0.8]}]}`

func TestTheLimitItselfGoesLeft(t *testing.T) {
	m, err := read(strings.NewReader(small))
	if err != nil {
		t.Fatal(err)
	}
	for value, want := range map[float64]float64{2: 0.1, 2.1: 0.8} {
		if got, err := Probability(m, map[string]float64{"a": value, "not read": 1}); err != nil || got != want {
			t.Errorf("%v: got %v and %v, want %v", value, got, err, want)
		}
	}
}

func TestAFactThatIsNotGivenIsNamed(t *testing.T) {
	m, err := read(strings.NewReader(small))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Probability(m, map[string]float64{"b": 1}); err == nil || !strings.HasSuffix(err.Error(), ": a") {
		t.Errorf("got %v", err)
	}
}

func TestABrokenFileIsRefused(t *testing.T) {
	for name, change := range map[string][2]string{
		"no facts":                  {`["a"]`, `[]`},
		"a fact named twice":        {`["a"]`, `["a","a"]`},
		"no settings":               {`"learned_with":{},`, ``},
		"a part too many":           {`"learned_with"`, `"more":1,"learned_with"`},
		"an empty tree":             {small[strings.Index(small, `{"left"`) : len(small)-2], `{}`},
		"a short list":              {`[0.5,0.1,0.8]`, `[0.5]`},
		"a child before its parent": {`"left":[1`, `"left":[0`},
		"a child outside the tree":  {`"right":[2`, `"right":[3`},
		"half a leaf":               {`"left":[1`, `"left":[-1`},
		"a fact it does not name":   {`"fact":[0`, `"fact":[1`},
		"more than certain":         {`0.8]`, `1.5]`},
		"no probability":            {`[0.5,0.1,0.8]`, `[0.5,null,0.8]`},
		"no limit":                  {`"threshold":[2`, `"threshold":[null`},
		"no fact":                   {`"fact":[0`, `"fact":[null`},
		"a number too large":        {`"threshold":[2`, `"threshold":[1e999`},
		"text for a number":         {`0.8]`, `"x"]`},
		"only half a file":          {`]}]}`, ``},
		"something after the model": {`]}]}`, `]}]}{}`},
		"no trees":                  {small[strings.Index(small, `[{"left"`) : len(small)-1], `[]`},
	} {
		text := strings.Replace(small, change[0], change[1], 1)
		if text == small {
			t.Fatalf("%s: nothing was changed", name)
		}
		if _, err := read(strings.NewReader(text)); err == nil {
			t.Errorf("%s was not refused", name)
		}
	}
}

func TestTheFileIsNamedWhenItCannotBeUsed(t *testing.T) {
	broken := filepath.Join(t.TempDir(), "broken.json")
	if err := os.WriteFile(broken, []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{broken, filepath.Join(t.TempDir(), "missing.json")} {
		if _, err := Load(path); err == nil || !strings.Contains(err.Error(), path) {
			t.Errorf("got %v", err)
		}
	}
}

// payment is one payment's facts, and the probability that scikit-learn itself gave.
type payment struct {
	Facts []float64 `json:"facts"`
	Want  float64   `json:"want"`
}

func TestTheProbabilityIsTheSameAsInScikitLearn(t *testing.T) {
	m, err := Load("testdata/python_model.json")
	if err != nil {
		t.Fatal(err)
	}
	text, err := os.ReadFile("testdata/python_probabilities.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	lines, compared := bufio.NewScanner(bytes.NewReader(text)), 0
	for ; lines.Scan(); compared++ {
		var p payment
		if err := json.Unmarshal(lines.Bytes(), &p); err != nil {
			t.Fatal(err)
		}
		if got, err := Probability(m, p.named(m.Facts)); err != nil || got != p.Want {
			t.Fatalf("payment %d: got %v and %v, want %v", compared+1, got, err, p.Want)
		}
	}
	if compared < 4000 {
		t.Errorf("only %d payments", compared)
	}
}

func (p payment) named(names []string) map[string]float64 {
	facts := map[string]float64{}
	for i, name := range names {
		facts[name] = p.Facts[i]
	}
	return facts
}
