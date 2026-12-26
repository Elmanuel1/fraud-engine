package main

import (
	"context"
	"encoding/json"
	"fmt"
	"reflect"
	"slices"
	"time"
)

type comparison struct {
	bank                            bankWithGraph
	calls, questions, rings, differ int
	spent                           time.Duration
	findings                        []time.Duration // how long each took
}

func (c *comparison) line(ctx context.Context, text []byte) error {
	var recorded call
	if err := json.Unmarshal(text, &recorded); err != nil {
		return err
	}
	recorded.number = c.calls
	start := time.Now()
	answer, asked, err := c.bank.ask(ctx, recorded)
	took := time.Since(start)
	if err != nil {
		return err
	}
	c.calls++
	c.spent += took
	if recorded.Op == "links" {
		c.findings = append(c.findings, took)
	}
	if !asked {
		return nil
	}
	return c.compare(text, answer, recorded.Answer)
}

func (c *comparison) compare(text []byte, answer any, recorded json.RawMessage) error {
	got, err := json.Marshal(answer)
	if err != nil {
		return err
	}
	var have, want any
	if err := json.Unmarshal(got, &have); err != nil {
		return err
	}
	if err := json.Unmarshal(recorded, &want); err != nil {
		return err
	}
	c.questions++
	if findings, ok := want.(map[string]any); ok && len(findings["ring"].([]any)[0].([]any)) > 0 {
		c.rings++
	}
	if reflect.DeepEqual(have, want) {
		return nil
	}
	if c.differ++; c.differ <= 3 {
		fmt.Printf("DIFFERENT %s\n  Go: %s\n", text, got)
	}
	return nil
}

func (c *comparison) report(name string) error {
	fmt.Printf("%s: %d calls, %d answers compared (%d with a ring), %d different, %.1f s in Go's graph and database\n",
		name, c.calls, c.questions, c.rings, c.differ, c.spent.Seconds())
	if number := len(c.findings); number > 0 {
		slices.Sort(c.findings)
		fmt.Printf("  findings: middle %v, slowest 1%% %v\n", c.findings[number/2], c.findings[number*99/100])
	}
	if c.differ > 0 {
		return fmt.Errorf("%d answers differ", c.differ)
	}
	return nil
}
