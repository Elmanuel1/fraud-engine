package model

// Action is what the bank does with a payment.
type Action string

const (
	Allow  Action = "ALLOW"
	Verify Action = "VERIFY" // ask the customer for proof
	Hold   Action = "HOLD"   // until a person decides
	Block  Action = "BLOCK"  // refuse it
)

type Decision struct {
	Action   Action
	Score    int      // from 0 to 100
	Reasons  []string // most points first
	Fraud    Fraud    // empty when the payment is allowed
	Settings string   // the version of the settings that decided
	Warn     bool     // the payment goes on, and the customer is warned first
}

// Fraud is a kind of fraud.
type Fraud string

const (
	TakeoverFraud Fraud = "TAKEOVER" // a thief uses the customer's account
	MuleFraud     Fraud = "MULE"     // the sender passes on stolen money
	ScamFraud     Fraud = "SCAM"     // the customer is tricked into paying
	UnusualFraud  Fraud = "UNUSUAL"  // only the learned model saw it
)

// Evidence is everything the rules say about one payment, by what it is about.
type Evidence struct {
	Access        []Hit // a new phone or password
	Control       []Hit // somebody else may control the account
	ReportedPhone []Hit
	Spending      []Hit // where the money goes, and how much of the balance it is
	Amount        []Hit // compared with the usual amount, which a mule does not have
	Receiver      []Hit
	Sender        []Hit
}
