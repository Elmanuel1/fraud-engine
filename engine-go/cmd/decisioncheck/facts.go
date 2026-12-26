package main

import "fmt"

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
