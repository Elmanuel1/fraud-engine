package main

import (
	"encoding/json"
	"fmt"
	"maps"
	"reflect"
	"slices"

	"fraudengine/internal/logic/rules"
)

type comparison struct {
	book            rules.Rulebook
	settings, cases int
	different       int
	applied         map[string]int // {group: answers given}
}

func newComparison() *comparison { return &comparison{applied: map[string]int{}} }

func (c *comparison) line(text []byte) error {
	var r record
	if err := json.Unmarshal(text, &r); err != nil {
		return err
	}
	if r.Group == "" {
		return c.useSettings(text)
	}
	c.cases++
	got, err := ask(c.book, r)
	if err != nil {
		return err
	}
	c.applied[r.Group] += len(got)
	c.count(len(got) == 0 && len(r.Answers) == 0 || reflect.DeepEqual(got, r.Answers), text, got)
	return nil
}

// useSettings compares a set of settings. The rule answers after it were given with them.
func (c *comparison) useSettings(text []byte) error {
	c.settings++
	book, same, err := checkSettings(text)
	if err != nil {
		return err
	}
	c.count(same, text, "settings")
	if book != nil {
		c.book = *book
	}
	return nil
}

func (c *comparison) count(same bool, text []byte, got any) {
	if same {
		return
	}
	if c.different++; c.different <= 5 {
		fmt.Printf("DIFFERENT %s\n  Go: %v\n", text, got)
	}
}

func (c *comparison) report(name string) error {
	fmt.Printf("%s: %d settings, %d cases, %d different; answers given:", name, c.settings, c.cases, c.different)
	for _, group := range slices.Sorted(maps.Keys(c.applied)) {
		fmt.Printf(" %s %d", group, c.applied[group])
	}
	fmt.Println()
	if c.different > 0 {
		return fmt.Errorf("%d answers differ", c.different)
	}
	return nil
}
