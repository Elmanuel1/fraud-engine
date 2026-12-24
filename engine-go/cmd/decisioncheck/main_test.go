package main

import "testing"

func TestGoDecidesTheSameAsPython(t *testing.T) {
	if err := check("testdata/python_bank.jsonl", "", "../../flyway"); err != nil {
		t.Error(err)
	}
}
