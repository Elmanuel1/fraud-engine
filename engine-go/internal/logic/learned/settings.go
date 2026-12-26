package learned

import (
	"maps"
	"reflect"
	"slices"

	"fraudengine/internal/logic/choices"
	"fraudengine/internal/model"
	"fraudengine/internal/model/settings"
)

// Changed names the settings that differ from those the model learned with. It still works, but nobody tested how well.
func Changed(m *model.Forest, s settings.Settings) []string {
	now, names := choices.ReadByModel(s), map[string]bool{}
	for name, value := range now {
		names[name] = !reflect.DeepEqual(asInJSON(value), m.LearnedWith[name])
	}
	for name := range m.LearnedWith {
		if _, exists := now[name]; !exists {
			names[name] = true
		}
	}
	maps.DeleteFunc(names, func(_ string, differs bool) bool { return !differs })
	return slices.Sorted(maps.Keys(names))
}

// asInJSON is needed because Go reads every number in a JSON file as a float64.
func asInJSON(value any) any {
	if number, ok := value.(int64); ok {
		return float64(number)
	}
	return value
}
