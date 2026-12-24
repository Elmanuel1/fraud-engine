package main

import (
	"context"
	"fmt"
	"slices"
	"time"

	"fraudengine/internal/repository"
)

// timedGraph adds up the time spent in the graph, which will be somebody else's service.
type timedGraph struct {
	repository.GraphDatabase
	spent time.Duration
}

func (g *timedGraph) Run(ctx context.Context, query string, with map[string]any) error {
	defer g.since(time.Now())
	return g.GraphDatabase.Run(ctx, query, with)
}

func (g *timedGraph) IDs(ctx context.Context, query string, with map[string]any) ([]string, error) {
	defer g.since(time.Now())
	return g.GraphDatabase.IDs(ctx, query, with)
}

func (g *timedGraph) since(start time.Time) { g.spent += time.Since(start) }

// times are how long each call of one kind took.
type times struct {
	whole, withoutGraph []time.Duration
}

func (t *times) measure(g *timedGraph, call func() error) error {
	start, before := time.Now(), g.spent
	err := call()
	took := time.Since(start)
	t.whole, t.withoutGraph = append(t.whole, took), append(t.withoutGraph, took-(g.spent-before))
	return err
}

func (t *times) report(name string) {
	if len(t.whole) == 0 {
		return
	}
	slices.Sort(t.whole)
	slices.Sort(t.withoutGraph)
	last := len(t.whole) - 1
	fmt.Printf("%d times a %s: middle %v, 99%% within %v, longest %v; not counting the graph's part: middle %v, 99%% within %v, longest %v\n", len(t.whole), name,
		t.whole[last/2], t.whole[last*99/100], t.whole[last], t.withoutGraph[last/2], t.withoutGraph[last*99/100], t.withoutGraph[last])
}
