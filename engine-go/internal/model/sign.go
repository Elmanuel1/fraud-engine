package model

import "time"

// The kinds of warning sign that put an account on watch.
const (
	SignReport       = "REPORT"
	SignWatchlist    = "WATCHLIST"
	SignRing         = "RING"
	SignChildOwner   = "CHILD_OWNER"
	SignNewAccount   = "NEW_ACCOUNT"
	SignDormant      = "DORMANT"
	SignRiskyPayer   = "RISKY_PAYER"
	SignManyAccounts = "MANY_ACCOUNTS" // background: counts only next to a strong sign
	SignOutgrown     = "OUTGROWN"      // background
)

// Hit adds points to a payment's score.
type Hit struct {
	Points int
	Reason string
}

// Sign puts an account on watch. It scores nothing.
type Sign struct {
	Kind, Reason string
}

// News is what was just seen about one account.
type News struct {
	Account    string
	At         time.Time
	Signs      []Seen
	Background []Sign // true of many honest people, so these count only once the account has a strong sign
	Payment    string // which showed the background
}

// Seen is a sign, and the ids of the payments or accounts it was seen in.
type Seen struct {
	Sign
	In []string
}

// Standing says how a saved sign counts.
type Standing string

const (
	AsSign     Standing = "SIGN"
	Remembered Standing = "REMEMBERED" // a background fact, which counts only next to a strong sign
	Counted    Standing = "COUNTED"    // a background fact that did count, whatever the settings say later
)

type SavedSign struct {
	ID int64
	Sign
	Standing Standing
	SeenIn   string
	At       time.Time
}
