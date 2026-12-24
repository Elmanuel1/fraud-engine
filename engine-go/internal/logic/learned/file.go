package learned

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"

	"fraudengine/internal/model"
)

const none = -1

// Load reads a file made by fraudengine.train, and refuses one that is broken. Without a path there is no model.
func Load(path string) (*model.Forest, error) {
	if path == "" {
		return nil, nil
	}
	file, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("cannot use the model file: %w", err)
	}
	m, err := read(file)
	if err := errors.Join(err, file.Close()); err != nil {
		return nil, fmt.Errorf("cannot use the model file %s: %w", path, err)
	}
	return m, nil
}

func read(from io.Reader) (*model.Forest, error) {
	text, err := io.ReadAll(from)
	if err != nil {
		return nil, err
	}
	if err := noNulls(text); err != nil {
		return nil, err
	}
	var m model.Forest
	decoder := json.NewDecoder(bytes.NewReader(text))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&m); err != nil {
		return nil, err
	}
	if _, err := decoder.Token(); !errors.Is(err, io.EOF) {
		return nil, errors.New("there is more after the model")
	}
	return &m, check(&m)
}

// noNulls is needed because Go reads a null number as 0.
func noNulls(text []byte) error {
	decoder := json.NewDecoder(bytes.NewReader(text))
	for {
		token, err := decoder.Token()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
		if token == nil {
			return errors.New("a value is null")
		}
	}
}

func check(m *model.Forest) error {
	names := slices.Sorted(slices.Values(m.Facts))
	switch {
	case len(names) == 0 || len(slices.Compact(names)) != len(m.Facts):
		return errors.New("the facts must have names, each used once")
	case m.LearnedWith == nil:
		return errors.New("it does not say which settings it learned with")
	case len(m.Trees) == 0:
		return errors.New("it has no trees")
	}
	for i, t := range m.Trees {
		if err := checkTree(t, len(m.Facts)); err != nil {
			return fmt.Errorf("tree %d %w", i+1, err)
		}
	}
	return nil
}

func checkTree(t model.Tree, facts int) error {
	nodes := len(t.Left)
	sizes := []int{len(t.Right), len(t.Fact), len(t.Threshold), len(t.Fraud)}
	if nodes == 0 || slices.ContainsFunc(sizes, func(size int) bool { return size != nodes }) {
		return errors.New("is incomplete")
	}
	for node := range nodes {
		if !sound(t, node, facts) {
			return fmt.Errorf("is broken at node %d", node)
		}
	}
	return nil
}

// sound wants children to come after their parent, so that a walk down the tree always ends. JSON has no infinite numbers.
func sound(t model.Tree, node, facts int) bool {
	left, right, fact := t.Left[node], t.Right[node], t.Fact[node]
	if share := t.Fraud[node]; share < 0 || share > 1 {
		return false
	}
	if isLeaf(t, node) {
		return right == none && fact == none
	}
	return within(left, node+1, len(t.Left)) && within(right, node+1, len(t.Left)) && within(fact, 0, facts)
}

func within(value, from, before int) bool { return from <= value && value < before }
