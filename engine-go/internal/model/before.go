package model

import "time"

// Before is what the bank knew just before a payment went through.
type Before struct {
	Sender, Receiver Customer
	KnownPayer       bool      // the sender had sent the receiver a transfer
	RecordsStart     time.Time // the bank's first payment
	Between          int64     // earlier payments of any kind from this sender to this receiver
	Arrived          []Arrived
}

// Sent sums up payments of any kind, all an account ever made or only those to one receiver.
type Sent struct {
	Count, Total, Largest int64
}

// WorkedOut is what is found out once about a payment, and saved with it.
type WorkedOut struct {
	PassedOn    bool // money that had just arrived
	NewPayer    bool
	TimesUsual  float64
	ChainLength int
}
