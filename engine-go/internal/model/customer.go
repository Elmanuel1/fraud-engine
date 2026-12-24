package model

import "time"

// Customer is what the bank knows about one customer.
type Customer struct {
	Profile
	Totals
	Sent    Sent
	History History
}

// Profile is what the bank wrote down when the account opened. A zero time means unknown.
type Profile struct {
	OpenedAt time.Time
	Segment  string // what the bank calls this type of customer
	Born     time.Time
}

// IsOurs says whether the account is at this bank. An account at another bank has no profile.
func (p Profile) IsOurs() bool { return !p.OpenedAt.IsZero() }

// Totals sum up the payments so far.
type Totals struct {
	Payments    int64     // transfers sent
	Total       int64     // of those transfers
	LastPayment time.Time // of any kind, in or out; zero means never
}
