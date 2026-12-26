package choices

import (
	"iter"
	"maps"
	"slices"
	"strings"

	"fraudengine/internal/model/settings"
)

var notReadByModel = []string{"decisions", "learned_model", "second_opinion"}

// ReadByModel gives {name: value} of everything that changes the numbers a learned model reads.
func ReadByModel(s settings.Settings) map[string]any {
	read := map[string]any{}
	for name, value := range flat(s.Values()) {
		section, _, _ := strings.Cut(name, ".")
		if !slices.Contains(notReadByModel, section) {
			read[name] = value
		}
	}
	return read
}

// flat gives every setting by its full name, such as rules.sim_swap.points, in alphabetical order.
func flat(values map[string]any) iter.Seq2[string, any] {
	return func(yield func(string, any) bool) { walk(values, "", yield) }
}

func walk(values map[string]any, where string, yield func(string, any) bool) bool {
	for _, key := range slices.Sorted(maps.Keys(values)) {
		if !visit(values[key], where+key, yield) {
			return false
		}
	}
	return true
}

func visit(value any, name string, yield func(string, any) bool) bool {
	if section, ok := value.(map[string]any); ok {
		return walk(section, name+".", yield)
	}
	return yield(name, value)
}
