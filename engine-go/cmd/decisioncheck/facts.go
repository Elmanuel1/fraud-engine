package main

import (
	"fmt"

	"fraudengine/internal/logic/learned"
)

// compareFacts goes by the 32-bit numbers, which are what the model reads.
func (c *comparison) compareFacts(s step, got map[string]float64) error {
	if len(c.names) == 0 || len(s.Facts) != len(c.names) || len(got) != len(c.names) {
		return fmt.Errorf("payment %s: %d facts in Go, and %d in Python with %d names", s.Txn, len(got), len(s.Facts), len(c.names))
	}
	for i, name := range c.names {
		number, found := got[name]
		c.facts++
		if !found || float32(number) != s.Facts[i] {
			c.differs(fmt.Sprintf("payment %s, %s: %v in Python", s.Txn, name, s.Facts[i]), number)
		}
	}
	return nil
}

func (c *comparison) compareProbability(s step, facts map[string]float64) error {
	if (c.learned == nil) != (s.Probability == nil) {
		return fmt.Errorf("payment %s: Go and Python must both have a model, or neither", s.Txn)
	}
	if c.learned == nil {
		return nil
	}
	got, err := learned.Probability(c.learned, facts)
	if err == nil && got != *s.Probability {
		c.differs(fmt.Sprintf("payment %s, probability: %v in Python", s.Txn, *s.Probability), got)
	}
	return err
}
