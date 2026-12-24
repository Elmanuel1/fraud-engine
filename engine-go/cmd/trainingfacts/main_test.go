package main

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

// tests/test_train.py checks that Python works out the same facts from this bank.
func TestTheFactsAreTheOnesInTheRecordedFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "facts.jsonl")
	if err := write("testdata/bank", path, "", "../../flyway"); err != nil {
		t.Fatal(err)
	}
	got, want := lines(t, path), lines(t, "testdata/bank/facts.jsonl")
	if len(got) != len(want) {
		t.Fatalf("%d lines, want %d", len(got), len(want))
	}
	for i := range want {
		if !bytes.Equal(got[i], want[i]) {
			t.Fatalf("line %d is\n%s\nwant\n%s", i+1, got[i], want[i])
		}
	}
}

func lines(t *testing.T, path string) [][]byte {
	t.Helper()
	text, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return bytes.Split(text, []byte("\n"))
}
