package main

import "testing"

func TestGoGivesTheSameAnswersAsPython(t *testing.T) {
	if err := check("testdata/python_answers.jsonl"); err != nil {
		t.Error(err)
	}
}
