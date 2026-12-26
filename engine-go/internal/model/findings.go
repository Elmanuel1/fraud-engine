package model

// Findings is everything the rules need to know about one account.
type Findings struct {
	Reports                 int
	Watchlisted             bool
	MovesMoneyFast          bool
	PhoneWithReported       int
	OwnerWithReported       int
	MoneyFromReported       int
	DestinationWithReported int
	Ring                    Ring
}

// Ring is the other suspicious accounts tied to one account, and the kinds of connection that tie them.
type Ring struct {
	Members, Kinds []string
}
