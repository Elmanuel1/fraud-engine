package main

import "testing"

func TestGoDecidesTheSameAsPython(t *testing.T) {
	if err := check("testdata/python_bank.jsonl", "", "../../internal/logic/learned/testdata/python_model.json", "../../flyway"); err != nil {
		t.Error(err)
	}
}
