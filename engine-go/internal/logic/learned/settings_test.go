package learned

import (
	"encoding/json"
	"maps"
	"slices"
	"testing"

	"fraudengine/internal/logic/choices"
	"fraudengine/internal/model"
)

func TestChangedNamesTheSettingsThatDiffer(t *testing.T) {
	s, err := choices.Default()
	if err != nil {
		t.Fatal(err)
	}
	text, err := json.Marshal(choices.ReadByModel(s))
	if err != nil {
		t.Fatal(err)
	}
	var same map[string]any
	if err := json.Unmarshal(text, &same); err != nil {
		t.Fatal(err)
	}
	other := maps.Clone(same)
	other["country.adult_years"], other["gone.since"] = 21.0, "x"
	other["review.strong_signs"] = []any{"REPORT"}
	delete(other, "country.time_zone")
	for name, c := range map[string]struct {
		with map[string]any
		want []string
	}{
		"the same": {same, nil},
		"others":   {other, []string{"country.adult_years", "country.time_zone", "gone.since", "review.strong_signs"}},
	} {
		if got := Changed(&model.Forest{LearnedWith: c.with}, s); !slices.Equal(got, c.want) {
			t.Errorf("%s: got %v", name, got)
		}
	}
}

func TestWithoutAPathThereIsNoModel(t *testing.T) {
	if m, err := Load(""); m != nil || err != nil {
		t.Errorf("got %v, %v", m, err)
	}
}
