package model

import "time"

// QuickKinds are the kinds of payment that can pass money on quickly. Loans, shops and billers are left out.
var QuickKinds = []string{Transfer, CashOut}

// Movement is one payment into or out of an account.
type Movement struct {
	At       time.Time
	Amount   int64
	Sent     bool
	PassedOn bool // as it was found when the payment was made
}

// Arrived is a payment that the payer received a short time ago.
type Arrived struct {
	Amount      int64
	ChainLength int
}
