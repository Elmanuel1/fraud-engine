package model

import "errors"

// What a person who answers a review can do wrong.
var (
	ErrNoCase           = errors.New("this account has no warning signs")
	ErrNoVerdict        = errors.New("the answer must be Mule or Honest")
	ErrAnswerIncomplete = errors.New("something is missing: who answered, or why")
)

// What a person who decides on a held payment can do wrong.
var (
	ErrNeverHeld      = errors.New("this payment was never held")
	ErrAlreadyHeld    = errors.New("this payment was held before")
	ErrHeldDecided    = errors.New("this payment is no longer waiting")
	ErrHeldTooLate    = errors.New("the time to decide on this payment has run out")
	ErrHeldIncomplete = errors.New("something is missing: who, which payment or why")
)
