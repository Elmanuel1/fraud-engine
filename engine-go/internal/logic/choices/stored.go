package choices

import (
	"bytes"
	"encoding/json"
	"fmt"

	"fraudengine/internal/model/settings"
)

// Stored reads settings that were kept as JSON. A setting added since then has our default.
func Stored(text []byte) (settings.Settings, error) {
	var values map[string]any
	decoder := json.NewDecoder(bytes.NewReader(text))
	decoder.UseNumber()
	if err := decoder.Decode(&values); err != nil {
		return settings.Settings{}, fmt.Errorf("read the stored settings: %w", err)
	}
	return WithChanges(wholeNumbers(values).(map[string]any))
}

// wholeNumbers turns JSON's numbers into int64, as TOML's are. Fractions stay as they are and are refused later.
func wholeNumbers(value any) any {
	switch value := value.(type) {
	case map[string]any:
		for name, inside := range value {
			value[name] = wholeNumbers(inside)
		}
	case json.Number:
		if whole, err := value.Int64(); err == nil {
			return whole
		}
	}
	return value
}
