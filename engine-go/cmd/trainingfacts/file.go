package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"slices"

	"fraudengine/internal/logic/choices"
	"fraudengine/internal/logic/facts"
	"fraudengine/internal/model/settings"
)

// factsFile says in its first line what the facts were made from and what they are called, and then one line for each payment.
type factsFile struct {
	out      *bufio.Writer
	lines    *json.Encoder
	names    []string
	payments int
}

type firstLine struct {
	Settings map[string]any    `json:"settings"` // those that change the facts
	Files    map[string]string `json:"files"`    // the bank's files, each with its fingerprint
	Facts    []string          `json:"facts"`
}

type paymentLine struct {
	Payment string    `json:"payment"`
	Facts   []float32 `json:"facts"` // in the order of the names
}

func newFactsFile(to io.Writer) *factsFile {
	out := bufio.NewWriter(to)
	return &factsFile{out: out, lines: json.NewEncoder(out)}
}

func (f *factsFile) start(s settings.Settings, files map[string]string) error {
	f.names = slices.Sorted(maps.Keys(facts.NewMaker(s).Example()))
	return f.lines.Encode(firstLine{choices.ReadByModel(s), files, f.names})
}

func (f *factsFile) add(txn string, made map[string]float64) error {
	line := paymentLine{Payment: txn}
	for _, name := range f.names {
		number, found := made[name]
		if !found {
			return fmt.Errorf("payment %s has no fact %q", txn, name)
		}
		line.Facts = append(line.Facts, float32(number)) // what the model reads
	}
	f.payments++
	return f.lines.Encode(line)
}

func (f *factsFile) finish() error { return f.out.Flush() }
