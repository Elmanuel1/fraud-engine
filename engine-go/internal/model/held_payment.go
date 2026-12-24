package model

import "time"

type HeldStatus string

const (
	HeldWaiting   HeldStatus = "WAITING"
	HeldReleased  HeldStatus = "RELEASED"
	HeldRefused   HeldStatus = "REFUSED"
	HeldCancelled HeldStatus = "CANCELLED" // nobody decided in time
)

// HeldPayment is a payment that waits for a person, and what became of it.
type HeldPayment struct {
	ID          string
	Account     string // who is sending
	Score       int
	Reasons     []string
	Fingerprint string // the settings used
	HeldAt      time.Time
	ExpiresAt   time.Time
	Status      HeldStatus
	DecidedBy   *string
	DecidedAt   *time.Time
	Note        *string
}

// HeldDecision is who decided on a held payment, when and why.
type HeldDecision struct {
	By   string
	At   time.Time
	Note string
}
