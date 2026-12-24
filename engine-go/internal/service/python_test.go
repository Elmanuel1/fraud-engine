package service

import (
	"bufio"
	"bytes"
	"encoding/json"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"fraudengine/internal/logic/cases"
	"fraudengine/internal/model"
	"fraudengine/internal/model/settings"
)

// step is one thing that happened to an account in Python, and what its case looked like afterwards.
type step struct {
	Needed   int           `json:"needed"` // starts again with these settings
	Strong   []string      `json:"strong"`
	Do       string        `json:"do"`
	Account  string        `json:"account"`
	At       int64         `json:"at"`
	Signs    []model.Sign  `json:"signs"`
	Evidence []string      `json:"evidence"`
	Verdict  model.Verdict `json:"verdict"`
	Amount   int64         `json:"amount"`
	Case     *state        `json:"case"`
	Waiting  []string      `json:"waiting"`
}

type state struct {
	Opened, Watched, Review, Received int64
	Signs                             []model.Sign
	Verdict                           model.Verdict
}

func TestCasesAreTheSameAsInPython(t *testing.T) {
	text, err := os.ReadFile("testdata/python_cases.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	var w *watching
	received := map[string]int64{}
	lines, steps := bufio.NewScanner(bytes.NewReader(text)), 0
	for ; lines.Scan(); steps++ {
		var s step
		if err := json.Unmarshal(lines.Bytes(), &s); err != nil {
			t.Fatal(err)
		}
		if s.Needed > 0 {
			w = empty(t, settings.Review{SignsNeeded: s.Needed, StrongSigns: s.Strong})
			clear(received)
			continue
		}
		s.play(w)
		received[s.Account] += s.Amount
		got, queue := seen(w.find(s.Account), received), waiting(w, received)
		if !reflect.DeepEqual(got, s.Case) || !reflect.DeepEqual(queue, s.Waiting) {
			t.Fatalf("line %d: got %+v and %v, Python has %+v and %v", steps+1, got, queue, s.Case, s.Waiting)
		}
	}
	if steps < 1000 {
		t.Errorf("only %d steps", steps)
	}
}

func (s step) play(w *watching) {
	w.Helper()
	switch s.Do {
	case "watch":
		w.watch(s.Account, time.Unix(s.At, 0), s.Signs[0], s.Evidence...)
	case "remember":
		w.remember(s.Account, time.Unix(s.At, 0), s.Signs...)
	case "close":
		w.close(s.Account, model.Verdict(strings.ToUpper(string(s.Verdict))))
	}
}

func seen(found *model.Case, received map[string]int64) *state {
	if !found.Exists() {
		return nil
	}
	signs := append([]model.Sign{}, found.Signs...)
	return &state{seconds(found.OpenedAt), seconds(found.WatchedFrom), seconds(found.ReviewAt), received[found.Account], signs,
		model.Verdict(strings.ToLower(string(found.Verdict)))}
}

func seconds(at time.Time) int64 {
	if at.IsZero() {
		return 0
	}
	return at.Unix()
}

func waiting(w *watching, received map[string]int64) []string {
	w.Helper()
	found, err := w.reviews.ToReview(w.Context())
	w.must(err)
	for _, one := range found {
		one.Received = received[one.Account]
	}
	slices.SortFunc(found, cases.MostMoneyFirst)
	accounts := []string{}
	for _, one := range found {
		accounts = append(accounts, one.Account)
	}
	return accounts
}
