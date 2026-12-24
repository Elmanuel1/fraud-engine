package rules

import (
	"time"

	"fraudengine/internal/model"
)

// What a rule is told before it answers.

// Outgoing is a payment, and the customer who makes it.
type Outgoing struct {
	Payment  model.Payment
	Customer model.Customer
}

func (o Outgoing) size() int64 { return o.Payment.Amount }

// Incoming is a payment, and the customer who receives it.
type Incoming struct {
	Payment      model.Payment
	Customer     model.Customer
	SharesPhone  bool
	AccountsHeld int
	RecordsStart time.Time // the bank's first payment here; nothing earlier is known
}

func (i Incoming) size() int64 { return i.Payment.Amount }

// Scored is a payment, and the points for how its customer behaved, without anything from the model.
type Scored struct {
	Payment model.Payment
	Points  int
}

func (s Scored) size() int64 { return s.Payment.Amount }

// OnWatch is a payment out of an account with warning signs. An account without any has no signs here.
type OnWatch struct {
	At    time.Time
	Signs []string
	From  time.Time // when the latest sign came
}

// ReportedUsers are the reported accounts that used the phone a payment is made on.
type ReportedUsers []string
