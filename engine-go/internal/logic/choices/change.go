package choices

import (
	"maps"
	"reflect"
	"slices"

	"fraudengine/internal/model/settings"
)

// The bank chooses these sections. The others are how our engine works.
var chosenByBank = []string{"decisions", "learned_model", "amounts", "customer_types", "review", "rules"}

// Change returns the settings with the bank's changes, in the same sections as defaults.toml. Whole numbers are int64.
func Change(s settings.Settings, changes map[string]any) (settings.Settings, error) {
	values := s.Values()
	var problems []string
	for _, section := range slices.Sorted(maps.Keys(changes)) {
		if _, known := values[section]; known && !slices.Contains(chosenByBank, section) {
			problems = append(problems, section+" cannot be changed by the bank")
		}
	}
	if len(problems) > 0 {
		return settings.Settings{}, &Error{problems}
	}
	if problems := merge(values, changes, ""); len(problems) > 0 {
		return settings.Settings{}, &Error{problems}
	}
	return WithChanges(values)
}

// Take returns the settings with one of them, such as rules.sim_swap.points, as it is in other.
func Take(s settings.Settings, name string, other settings.Settings) (settings.Settings, error) {
	value, found := maps.Collect(flat(other.Values()))[name]
	if !found {
		return settings.Settings{}, &Error{[]string{name + " is not a setting"}}
	}
	return Change(s, nested(name, value))
}

// Difference is one setting that two sets of settings do not agree on.
type Difference struct {
	Name     string
	Old, New any
}

// Differences lists what is different from old, in alphabetical order.
func Differences(s, old settings.Settings) (changed []Difference) {
	before := maps.Collect(flat(old.Values()))
	for name, value := range flat(s.Values()) {
		if !reflect.DeepEqual(before[name], value) {
			changed = append(changed, Difference{name, before[name], value})
		}
	}
	return changed
}
