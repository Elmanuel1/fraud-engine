package rules

import (
	"reflect"
	"slices"
	"strings"
	"testing"

	"fraudengine/internal/logic/choices"
	"fraudengine/internal/model/settings"
)

// inUse are the types of the rules that are switched on, in lower case.
func inUse(t *testing.T, changes map[string]any) (all []string) {
	t.Helper()
	s, err := choices.WithChanges(changes)
	if err != nil {
		t.Fatal(err)
	}
	for _, group := range reflect.ValueOf(New(s)).Fields() {
		rules := group.FieldByName("rules")
		for i := range rules.Len() {
			all = append(all, strings.ToLower(rules.Index(i).Elem().Type().Name()))
		}
	}
	slices.Sort(all)
	return all
}

// sections are the names that the rules have in the settings, such as sim_swap for simSwap.
func sections() (all []string) {
	for field := range reflect.TypeFor[settings.Rules]().Fields() {
		all = append(all, field.Tag.Get("json"))
	}
	return all
}

func typeOf(section string) string { return strings.ReplaceAll(section, "_", "") }

// A rule that has settings but was left out of the rulebook would silently never run.
func TestEveryRuleWithSettingsIsInTheRulebook(t *testing.T) {
	var want []string
	for _, section := range sections() {
		want = append(want, typeOf(section))
	}
	slices.Sort(want)
	if all := inUse(t, nil); !slices.Equal(all, want) {
		t.Errorf("in the rulebook: %v\nwith settings: %v", all, want)
	}
}

// It also fails when a rule was given another rule's settings.
func TestEveryRuleHasItsOwnSwitch(t *testing.T) {
	all := inUse(t, nil)
	for _, section := range sections() {
		off := map[string]any{"rules": map[string]any{section: map[string]any{"enabled": false}}}
		want := slices.DeleteFunc(slices.Clone(all), func(name string) bool { return name == typeOf(section) })
		if got := inUse(t, off); !slices.Equal(got, want) {
			t.Errorf("without %s: %v", section, got)
		}
	}
}
