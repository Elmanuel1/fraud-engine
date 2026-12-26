package model

import (
	"testing"
	"time"
)

var noon = time.Date(2026, 8, 1, 12, 0, 0, 0, time.UTC)

func with(events ...Event) (h History) {
	for _, e := range events {
		h.Add(e)
	}
	return h
}

func TestAnEventThatArrivesLateDoesNotHideANewerOne(t *testing.T) {
	h := with(SIMSwapped{noon}, SIMSwapped{noon.Add(-time.Hour)})
	if last, found := Last[SIMSwapped](h); !found || last.At != noon {
		t.Errorf("got %v, %v", last, found)
	}
}

func TestOfTwoAtTheSameTimeTheLastToArriveCounts(t *testing.T) {
	h := with(LoanTaken{noon, 100}, LoanTaken{noon, 200})
	if last, _ := Last[LoanTaken](h); last.Amount != 200 {
		t.Errorf("got %v", last)
	}
}

func TestEachTypeOfEventIsFoundByItself(t *testing.T) {
	h := with(PasswordReset{At: noon}, SIMSwapped{noon.Add(time.Hour)})
	if last, found := Last[PasswordReset](h); !found || last.At != noon {
		t.Errorf("got %v, %v", last, found)
	}
	if _, found := Last[LimitRaised](h); found {
		t.Error("found a limit that was never raised")
	}
}

func TestAnotherPhoneDoesNotCount(t *testing.T) {
	h := with(PhoneAdded{noon, "OWN"}, PhoneAdded{noon.Add(time.Hour), "OTHER"})
	last, found := LastWhere(h, func(p PhoneAdded) bool { return p.Device == "OWN" })
	if !found || last.At != noon {
		t.Errorf("got %v, %v", last, found)
	}
}
