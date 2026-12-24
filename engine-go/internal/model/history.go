package model

import (
	"slices"
	"time"
)

// Event is one thing that happened. Each kind of event is its own type, with only its own details.
type Event interface {
	When() time.Time
}

type SIMSwapped struct {
	At time.Time
}

type PasswordReset struct {
	At     time.Time
	Device string // anybody's phone, and empty when unknown
}

type LimitRaised struct {
	At time.Time
}

type PhoneAdded struct {
	At     time.Time
	Device string
}

type BeneficiaryAdded struct {
	At      time.Time
	Account string
}

// LoanTaken comes from the loan's payment, so it is never saved as an event.
type LoanTaken struct {
	At     time.Time
	Amount int64 // in the small unit of the currency
}

func (e SIMSwapped) When() time.Time       { return e.At }
func (e PasswordReset) When() time.Time    { return e.At }
func (e LimitRaised) When() time.Time      { return e.At }
func (e PhoneAdded) When() time.Time       { return e.At }
func (e BeneficiaryAdded) When() time.Time { return e.At }
func (e LoanTaken) When() time.Time        { return e.At }

// History is a customer's events, oldest first.
type History struct {
	events []Event
}

// Add puts an event in its place by time, so one that arrives late never hides a newer one.
func (h *History) Add(e Event) {
	place := len(h.events)
	for place > 0 && h.events[place-1].When().After(e.When()) {
		place--
	}
	h.events = slices.Insert(h.events, place, e)
}

// Last returns the latest event of one type.
func Last[E Event](h History) (last E, found bool) {
	return LastWhere(h, func(E) bool { return true })
}

// LastWhere returns the latest event of one type that fits.
func LastWhere[E Event](h History, fits func(E) bool) (last E, found bool) {
	for _, event := range slices.Backward(h.events) {
		if e, ok := event.(E); ok && fits(e) {
			return e, true
		}
	}
	return last, false
}

// WhenPhoneAdded says when the customer last registered this phone.
func (h History) WhenPhoneAdded(device string) (at time.Time, found bool) {
	added, found := LastWhere(h, func(p PhoneAdded) bool { return p.Device == device })
	return added.At, found
}
