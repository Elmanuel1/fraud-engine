package main

import (
	"reflect"
	"testing"
)

func TestPaymentsToCheckAreComparedInAnyOrder(t *testing.T) {
	python := state{ToCheck: []string{"2", "1"}}
	for name, c := range map[string]struct {
		toCheck []string
		same    bool
	}{
		"other order": {[]string{"1", "2"}, true},
		"one missing": {[]string{"1"}, false},
		"one twice":   {[]string{"1", "1", "2"}, false},
	} {
		if got := reflect.DeepEqual(state{ToCheck: c.toCheck}.inOneOrder(), python.inOneOrder()); got != c.same {
			t.Errorf("%s: the same is %v", name, got)
		}
	}
	if python.ToCheck[0] != "2" {
		t.Error("the recorded order was changed")
	}
}
