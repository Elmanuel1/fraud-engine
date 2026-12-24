package choices

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

func TestTheBankCannotChangeHowTheEngineWorks(t *testing.T) {
	loaded, err := Default()
	s := must(t, loaded, err)
	_, err = Change(s, map[string]any{"graph": map[string]any{"largest_ring": int64(30)}})
	if err == nil || !strings.Contains(err.Error(), "graph cannot be changed by the bank") {
		t.Errorf("got %v", err)
	}
	if _, err = Take(s, "rules.sim_swop.points", s); err == nil {
		t.Error("an unknown setting was accepted")
	}
}

func TestAChangeLeavesTheOriginalAloneAndSaysWhatIsDifferent(t *testing.T) {
	loaded, err := Default()
	before := must(t, loaded, err)
	changed, err := Change(before, map[string]any{"rules": map[string]any{"sim_swap": map[string]any{"points": int64(40)}}})
	after := must(t, changed, err)
	want := []Difference{{"rules.sim_swap.points", int64(20), int64(40)}}
	if got := Differences(after, before); !reflect.DeepEqual(got, want) {
		t.Errorf("got %v", got)
	}
}

func TestStoredSettingsComeBackTheSame(t *testing.T) {
	loaded, err := load(t, "[decisions]\nhold_at = 70\n[review]\nstrong_signs = ['RING']")
	s := must(t, loaded, err)
	text, err := json.Marshal(s)
	if err != nil {
		t.Fatal(err)
	}
	read, err := Stored(text)
	if Fingerprint(must(t, read, err)) != Fingerprint(s) {
		t.Errorf("got %v", Differences(read, s))
	}
	added, err := Stored([]byte(`{"decisions": {"hold_at": 70}}`))
	if must(t, added, err).Decisions.BlockAt != 90 {
		t.Error("a setting added later did not get our default")
	}
	for _, bad := range []string{`{`, `{"decisions": {"hold_at": 70.5}}`} {
		if _, err := Stored([]byte(bad)); err == nil {
			t.Errorf("%s was accepted", bad)
		}
	}
}
