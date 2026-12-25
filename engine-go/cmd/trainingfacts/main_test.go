package main

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"slices"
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

func TestAFailedRunLeavesTheEarlierFile(t *testing.T) {
	bank := t.TempDir()
	if err := os.CopyFS(bank, os.DirFS("testdata/bank")); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(bank, "customers.csv"), []byte("customer_id\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(bank, "facts.jsonl")
	if err := write(bank, path, "", "../../flyway"); err == nil {
		t.Fatal("a broken bank was accepted")
	}
	if !slices.EqualFunc(lines(t, path), lines(t, "testdata/bank/facts.jsonl"), bytes.Equal) {
		t.Error("the earlier facts are gone")
	}
	if _, err := os.Stat(path + ".unfinished"); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the unfinished file is still there: %v", err)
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
