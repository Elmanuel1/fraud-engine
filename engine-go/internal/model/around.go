package model

import "time"

// Way is the way money went, seen from one account.
type Way int

const (
	Out Way = iota
	In
	BothWays
)

// Paid is one payment, seen from one of its two accounts.
type Paid struct {
	At         time.Time
	Amount     int64
	Other      string // the account on the other side
	NewPayer   bool
	TimesUsual float64
}

// PaidBy is the recent payments of several accounts, for each way the money went.
type PaidBy [BothWays]map[string][]Paid

// Reach says how far back to read, and at most how many of the latest payments.
type Reach struct {
	Within time.Duration
	Most   int
}

// Around is what the bank knows about the two accounts of a payment before it goes through.
type Around struct {
	Sender, Receiver Party
	Between          Sent      // every earlier payment from this sender to this receiver
	PhoneSeen        time.Time // when the sender first used this phone; zero means never
}

// Party is the account on one side of a payment.
type Party struct {
	Profile
	LastPayment  time.Time        // in or out; zero means never
	Paid         [BothWays][]Paid // the recent ones, oldest first
	Arrived      []Arrived
	AccountsHeld int // by the same owner
}
