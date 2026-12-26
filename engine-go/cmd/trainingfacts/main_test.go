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
	noUnfinishedFile(t, path)
}

func TestAFileThatCannotBePutInPlaceIsRemoved(t *testing.T) {
	bank := t.TempDir()
	for _, name := range []string{"customers.csv", "events.csv", "fraud_reports.csv", "transactions.csv"} {
		columns := lines(t, filepath.Join("testdata/bank", name))[0]
		if err := os.WriteFile(filepath.Join(bank, name), columns, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	path := filepath.Join(bank, "facts.jsonl")
	if err := os.Mkdir(path, 0o700); err != nil { // a file cannot replace a folder
		t.Fatal(err)
	}
	if err := write(bank, path, "", "../../flyway"); err == nil {
		t.Fatal("a folder was replaced")
	}
	noUnfinishedFile(t, path)
}

func TestTwoRunsAtOnceDoNotMixTheirFacts(t *testing.T) {
	path := filepath.Join(t.TempDir(), "facts.jsonl")
	done := make(chan error)
	for range 2 {
		go func() { done <- write("testdata/bank", path, "", "../../flyway") }()
	}
	if err := errors.Join(<-done, <-done); err != nil {
		t.Fatal(err)
	}
	if !slices.EqualFunc(lines(t, path), lines(t, "testdata/bank/facts.jsonl"), bytes.Equal) {
		t.Error("the facts are not those of one run")
	}
	noUnfinishedFile(t, path)
}

func noUnfinishedFile(t *testing.T, path string) {
	t.Helper()
	left, err := filepath.Glob(path + ".unfinished*")
	if err != nil || len(left) > 0 {
		t.Errorf("unfinished files are still there: %v %v", left, err)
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
