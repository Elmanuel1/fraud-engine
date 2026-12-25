// Package choices decides what a bank may set. defaults.toml explains every value.
package choices

import (
	_ "embed"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/BurntSushi/toml"

	"fraudengine/internal/model/settings"
)

//go:embed defaults.toml
var defaults string

func Default() (settings.Settings, error) { return WithChanges(nil) }

// Load returns the defaults, changed by the file at path when one is given.
func Load(path string) (settings.Settings, error) {
	if path == "" {
		return Default()
	}
	var changes map[string]any
	if _, err := toml.DecodeFile(path, &changes); err != nil {
		return settings.Settings{}, fmt.Errorf("cannot read the settings file %s: %w", path, err)
	}
	return WithChanges(changes)
}

// WithChanges returns the defaults with these values, in the same sections as defaults.toml. Whole numbers are int64.
func WithChanges(changes map[string]any) (settings.Settings, error) {
	var values map[string]any
	if _, err := toml.Decode(defaults, &values); err != nil {
		return settings.Settings{}, fmt.Errorf("read our defaults: %w", err)
	}
	if problems := merge(values, changes, ""); len(problems) > 0 {
		return settings.Settings{}, &Error{problems}
	}
	if problems := append(outOfRange(values), contradictions(values)...); len(problems) > 0 {
		return settings.Settings{}, &Error{problems}
	}
	return settings.From(values)
}

// merge puts changes into values, and refuses unknown names and wrong types.
func merge(values, changes map[string]any, where string) (problems []string) {
	for _, key := range slices.Sorted(maps.Keys(changes)) {
		name, change := where+key, changes[key]
		old, known := values[key]
		if !known {
			problems = append(problems, name+" is not a setting")
			continue
		}
		section, isSection := old.(map[string]any)
		inside, hasInside := change.(map[string]any)
		switch {
		case isSection && hasInside:
			problems = append(problems, merge(section, inside, name+".")...)
		case kind(old) != kind(change):
			problems = append(problems, fmt.Sprintf("%s must be %s, not %#v", name, kind(old), change))
		default:
			values[key] = change
		}
	}
	return problems
}

func kind(value any) string {
	switch value := value.(type) {
	case bool:
		return "true or false"
	case int64:
		return "a whole number"
	case string:
		return "text"
	case map[string]any:
		return "a section"
	case []any:
		for _, item := range value {
			if _, isText := item.(string); !isText {
				return "a list of other things"
			}
		}
		return "a list of texts"
	}
	return "something else"
}

// Error says which settings are misspelled, of the wrong type, outside their safe range or in contradiction.
type Error struct {
	Problems []string
}

func (e *Error) Error() string { return strings.Join(e.Problems, "; ") }
