// Package model holds the data the engine works with. What is worked out from it is in logic.
package model

import "time"

// The kinds of payment the engine treats differently. The bank can have others.
const (
	Transfer = "TRANSFER"
	CashOut  = "CASH_OUT"
	Loan     = "LOAN" // paid out by the bank
)

type Payment struct {
	Txn     string
	At      time.Time
	Source  string
	Dest    string
	Amount  int64 // in the small unit of the currency
	Kind    string
	Device  string
	Balance int64 // the sender's, before this payment
}
