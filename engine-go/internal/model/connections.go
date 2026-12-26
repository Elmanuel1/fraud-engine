package model

// Connection is one way two accounts can be tied together.
type Connection int

const (
	SamePhone Connection = iota
	SameOwner
	GotMoneyFrom
	SentMoneyTo
	SameDestination
	AllConnections
)

// Neighbours are accounts, by how they are connected to one account.
type Neighbours [AllConnections][]string
