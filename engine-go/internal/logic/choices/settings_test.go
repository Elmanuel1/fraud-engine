package choices

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"fraudengine/internal/model/settings"
)

func load(t *testing.T, text string) (settings.Settings, error) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "bank.toml")
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	return Load(path)
}

func must(t *testing.T, s settings.Settings, err error) settings.Settings {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestABankWritesOnlyWhatItChanges(t *testing.T) {
	changed, err := load(t, "[decisions]\nhold_at = 70\n[rules.sim_swap]\npoints = 40\n")
	s := must(t, changed, err)
	if s.Decisions.HoldAt != 70 || s.Decisions.BlockAt != 90 || s.Rules.SIMSwap.Points != 40 || s.Rules.SIMSwap.WithinHours != 72 {
		t.Errorf("got %+v and %+v", s.Decisions, s.Rules.SIMSwap)
	}
	original, err := Default()
	if must(t, original, err).Decisions.HoldAt != 60 {
		t.Error("the defaults changed")
	}
}

func TestMistakesAreRefusedWithTheNameOfTheSetting(t *testing.T) {
	for text, expected := range map[string]string{
		"[decisions]\nhold = 70":                  "decisions.hold is not a setting",
		"[rules.sim_swop]\npoints = 1":            "rules.sim_swop is not a setting",
		"[decisions]\nhold_at = '70'":             "decisions.hold_at must be a whole number",
		"[decisions]\nhold_at = 70.0":             "decisions.hold_at must be a whole number",
		"[decisions]\nhold_at = true":             "decisions.hold_at must be a whole number",
		"[decisions]\nhold_at = 5\nverify_at = 4": "decisions.hold_at must be from 30 to 100",
		"[decisions]\nverify_at = 80":             "must go up in that order",
		"[review]\nstrong_signs = ['RINGS']":      `"RINGS" is not a kind of sign`,
		"[country]\ntime_zone = 'Lagos'":          `country.time_zone: "Lagos" is not a time zone`,
		"[country]\ntime_zone = ''":               `country.time_zone: "" is not a time zone`,
		"[country]\ntime_zone = 'Local'":          `country.time_zone: "Local" is not a time zone`,
		"[money_chain]\nmost_percent = 99":        "money_chain.most_percent must be from 100 to 200",
		"[customer_types]\nbusiness = [5]":        "customer_types.business must be a list of texts",
		"[payment_pattern]\nsteadying_amount = 0": "payment_pattern.steadying_amount must be from 1 to",
		"[money_trail]\nsteps = 5":                "must give at most 100,000 paths, not 9,765,625",
		"rules = 5":                               "rules must be a section",
		"[decisions":                              "cannot read the settings file",
	} {
		if _, err := load(t, text); err == nil || !strings.Contains(err.Error(), expected) {
			t.Errorf("%q gave %v", text, err)
		}
	}
	if _, err := Load("/nowhere/bank.toml"); err == nil {
		t.Error("a missing file was accepted")
	}
}

func TestEveryDefaultReachesTheEngine(t *testing.T) {
	loaded, err := Default()
	s := must(t, loaded, err)
	typed, written := asJSON(t, fields(s)), asJSON(t, s.Values())
	typed.(map[string]any)["country"].(map[string]any)["time_zone"] = s.Country.TimeZone.String() // it has no JSON of its own
	if !reflect.DeepEqual(typed, written) {
		t.Errorf("defaults.toml and the Go types differ:\n%v\n%v", written, typed)
	}
}

// Reading and writing use the same names, so only this notices two names that were swapped.
func TestEveryFieldIsNamedAfterItsSetting(t *testing.T) {
	if checked := checkNames(t, reflect.TypeFor[settings.Settings]()); checked < 50 {
		t.Errorf("only %d fields were checked", checked)
	}
}

func checkNames(t *testing.T, section reflect.Type) (checked int) {
	t.Helper()
	for field := range section.Fields() {
		name, isSetting := field.Tag.Lookup("json")
		if field.Type.Kind() == reflect.Struct && field.Type != reflect.TypeFor[settings.TimeZone]() {
			checked += checkNames(t, field.Type)
		}
		if !isSetting {
			continue
		}
		checked++
		// Amounts.SmallestPayment leaves out the last word of smallest_payment_amount, because the section already says it.
		if spelled := strings.ReplaceAll(name, "_", ""); spelled != strings.ToLower(field.Name) && spelled != strings.ToLower(field.Name)+"amount" {
			t.Errorf("%s.%s is read from %s", section.Name(), field.Name, name)
		}
	}
	return checked
}

// fields leaves out Settings.MarshalJSON, which writes the values and not the typed fields.
type fields settings.Settings

func asJSON(t *testing.T, value any) (read any) {
	t.Helper()
	text, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(text, &read); err != nil {
		t.Fatal(err)
	}
	return read
}

func TestTheSettingsStayAsTheyWereLoaded(t *testing.T) {
	signs := []any{"REPORT"}
	loaded, err := WithChanges(map[string]any{"review": map[string]any{"strong_signs": signs}})
	s := must(t, loaded, err)
	signs[0] = "RING"
	s.Values()["review"].(map[string]any)["strong_signs"].([]any)[0] = "RING"
	if got := s.Values()["review"].(map[string]any)["strong_signs"]; !reflect.DeepEqual(got, []any{"REPORT"}) {
		t.Errorf("got %v", got)
	}
}

func TestARuleStrongEnoughToStopAPaymentAloneIsNamed(t *testing.T) {
	loaded, err := load(t, "[rules.watchlist]\npoints = 60")
	if got := RulesThatStopAlone(must(t, loaded, err)); !slices.Equal(got, []string{"watchlist"}) {
		t.Errorf("got %v", got)
	}
}

func TestTheModelDoesNotReadTheDecisionLevels(t *testing.T) {
	loaded, err := Default()
	read := ReadByModel(must(t, loaded, err))
	if _, found := read["decisions.hold_at"]; found || read["rules.sim_swap.points"] != int64(20) {
		t.Errorf("got %v", read)
	}
}

func TestANumberWithoutASafeRangeIsRefused(t *testing.T) {
	problems := outOfRange(map[string]any{"rules": map[string]any{"new_rule": map[string]any{"something_new": int64(5)}}})
	if !slices.Equal(problems, []string{"rules.new_rule.something_new has no safe range"}) {
		t.Errorf("got %v", problems)
	}
}
