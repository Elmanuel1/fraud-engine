package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"reflect"
	"slices"

	"fraudengine/internal/logic/choices"
	"fraudengine/internal/logic/rules"
	"fraudengine/internal/model/settings"
)

// chosen is one line from Python: changes to the settings, and what came of them.
type chosen struct {
	Changes  map[string]any  `json:"changes"`
	OK       bool            `json:"ok"`
	Problems int             `json:"problems"`
	Version  string          `json:"version"`
	Alone    []string        `json:"alone"`
	Model    json.RawMessage `json:"model"`
}

// checkSettings returns the rulebook for these settings, or nil when they are refused.
func checkSettings(text []byte) (*rules.Rulebook, bool, error) {
	var want chosen
	decoder := json.NewDecoder(bytes.NewReader(text))
	decoder.UseNumber()
	if err := decoder.Decode(&want); err != nil {
		return nil, false, err
	}
	got, err := choices.WithChanges(asTOML(want.Changes).(map[string]any))
	if refused, ok := errors.AsType[*choices.Error](err); ok {
		return nil, !want.OK && len(refused.Problems) == want.Problems, nil
	}
	if err != nil {
		return nil, false, err
	}
	book := rules.New(got)
	same := want.OK && choices.Fingerprint(got) == want.Version && slices.Equal(choices.RulesThatStopAlone(got), want.Alone) && sameModel(got, want.Model)
	return &book, same, nil
}

func sameModel(s settings.Settings, want json.RawMessage) bool {
	text, err := json.Marshal(choices.ReadByModel(s))
	var got, expected any
	return err == nil && json.Unmarshal(text, &got) == nil && json.Unmarshal(want, &expected) == nil && reflect.DeepEqual(got, expected)
}

// asTOML gives numbers the types they have in a TOML file.
func asTOML(value any) any {
	switch value := value.(type) {
	case map[string]any:
		for key, inside := range value {
			value[key] = asTOML(inside)
		}
	case []any:
		for i, inside := range value {
			value[i] = asTOML(inside)
		}
	case json.Number:
		if whole, err := value.Int64(); err == nil {
			return whole
		}
		if fraction, err := value.Float64(); err == nil {
			return fraction
		}
	}
	return value
}
