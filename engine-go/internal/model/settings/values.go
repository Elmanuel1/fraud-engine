package settings

import (
	"bytes"
	"encoding/json"
	"fmt"
	"slices"
)

// From makes settings of values that logic/choices has checked, in the same sections as defaults.toml.
func From(values map[string]any) (Settings, error) {
	text, err := json.Marshal(values)
	if err != nil {
		return Settings{}, fmt.Errorf("read the settings: %w", err)
	}
	settings := Settings{values: copied(values)}
	decoder := json.NewDecoder(bytes.NewReader(text))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&settings); err != nil {
		return Settings{}, fmt.Errorf("read the settings: %w", err)
	}
	return settings, nil
}

// Values gives every setting by section. The caller may change them, which leaves these settings as they are.
func (s Settings) Values() map[string]any { return copied(s.values) }

// MarshalJSON gives every setting.
func (s Settings) MarshalJSON() ([]byte, error) { return json.Marshal(s.values) }

func copied(values map[string]any) map[string]any {
	copies := make(map[string]any, len(values))
	for name, value := range values {
		switch value := value.(type) {
		case map[string]any:
			copies[name] = copied(value)
		case []any:
			copies[name] = slices.Clone(value)
		default:
			copies[name] = value
		}
	}
	return copies
}
