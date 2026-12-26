package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"time"

	"fraudengine/internal/model"
	"fraudengine/internal/model/settings"
	"fraudengine/internal/service"
)

type comparison struct {
	start           func() service.Services
	graph           *timedGraph
	decisions       times
	logins          times
	saved           savedCheck
	payments, cases int
	actions         map[model.Action]int
	differ          int
	names           []string
	facts           int
	learned         *model.Forest
	warnings        int
	toCheck         int
}

// newComparison starts an engine for every step, so an engine that remembers something itself decides differently.
func newComparison(s settings.Settings, start func() service.Services, g *timedGraph, m *model.Forest) *comparison {
	return &comparison{start: start, graph: g, learned: m, actions: map[model.Action]int{}, saved: newSavedCheck(s)}
}

// twice repeats a call, because a bank does so after a lost connection. The second one must change nothing.
func twice(call func() error) error {
	if err := call(); err != nil {
		return err
	}
	return call()
}

func (c *comparison) line(ctx context.Context, text []byte) error {
	var s step
	if err := json.Unmarshal(text, &s); err != nil {
		return err
	}
	switch s.Do {
	case "customer":
		return twice(func() error { return c.start().Customers.Add(ctx, s.Account, s.profile(), s.Owner) })
	case "event":
		return twice(func() error { return c.event(ctx, s) })
	case "report":
		return twice(func() error { return c.start().Payments.Reported(ctx, s.Txn, moment(s.At)) })
	case "listing":
		return twice(func() error { return c.start().Customers.Listed(ctx, s.Account, moment(s.At)) })
	case "payment":
		return c.payment(ctx, s, text)
	case "names":
		c.names = s.Names
		return nil
	case "case":
		return c.compareCase(ctx, s, text)
	}
	return fmt.Errorf("unknown step %q", s.Do)
}

func (c *comparison) event(ctx context.Context, s step) error {
	e := c.start()
	if s.Kind != "LOGIN" {
		return s.event(ctx, e)
	}
	return c.logins.measure(c.graph, func() error { return s.event(ctx, e) })
}

func (c *comparison) payment(ctx context.Context, s step, text []byte) error {
	c.payments++
	if err := c.decision(ctx, s, text); err != nil || !s.Paid {
		return err
	}
	c.saved.add(s.payment())
	return twice(func() error { return c.start().Payments.Record(ctx, s.payment()) })
}

func (c *comparison) decision(ctx context.Context, s step, text []byte) error {
	if s.Want == nil {
		return nil
	}
	var got model.Decision
	var facts map[string]float64
	e := c.start()
	err := c.decisions.measure(c.graph, func() (err error) {
		got, facts, err = e.Fraud.CheckWithFacts(ctx, s.payment())
		return err
	})
	if err != nil {
		return err
	}
	c.actions[got.Action]++
	got.Reasons = append([]string{}, got.Reasons...)
	c.compare(text, &got, s.Want)
	if got.Warn {
		c.warnings++
	}
	return errors.Join(c.compareFacts(s, facts), c.compareProbability(s, facts))
}

func (c *comparison) compare(text []byte, got, want any) {
	if !reflect.DeepEqual(got, want) {
		c.differs(string(text), got)
	}
}

func (c *comparison) differs(python string, got any) {
	if c.differ++; c.differ <= 3 {
		fmt.Printf("DIFFERENT %s\n  Go: %+v\n", python, got)
	}
}

func (c *comparison) compareCase(ctx context.Context, s step, text []byte) error {
	c.cases++
	found, err := c.start().Reviews.Case(ctx, s.Account)
	if err != nil {
		return err
	}
	got := state{seconds(found.OpenedAt), seconds(found.WatchedFrom), seconds(found.ReviewAt), found.Received,
		append([]model.Sign{}, found.Signs...), found.ToCheck}
	c.compare(text, got.inOneOrder(), s.Case.inOneOrder())
	c.toCheck += len(found.ToCheck)
	return nil
}

func seconds(at time.Time) int64 {
	if at.IsZero() {
		return 0
	}
	return at.Unix()
}

func (c *comparison) report(ctx context.Context, name string) error {
	fmt.Printf("%s: %d payments, %d cases, %d facts, %d different; decisions: %v, %d warnings, %d payments to check\n",
		name, c.payments, c.cases, c.facts, c.differ, c.actions, c.warnings, c.toCheck)
	c.decisions.report("decision")
	c.logins.report("login")
	all, err := c.start().Reviews.Cases(ctx)
	if err != nil {
		return err
	}
	if len(all) != c.cases {
		return fmt.Errorf("found %d cases in Go and %d in Python", len(all), c.cases)
	}
	if c.differ > 0 {
		return fmt.Errorf("%d answers differ", c.differ)
	}
	return nil
}
