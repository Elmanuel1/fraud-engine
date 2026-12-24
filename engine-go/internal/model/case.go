package model

import "time"

type Verdict string

const (
	Open   Verdict = "" // nobody has answered yet
	Mule   Verdict = "MULE"
	Honest Verdict = "HONEST"
)

// Case is one account with warning signs. logic/cases works it out from its saved signs and reviews.
type Case struct {
	Account     string
	OpenedAt    time.Time // when the first sign came; zero when there never was one
	WatchedFrom time.Time // when the latest sign came; zero when the account is not on watch
	ReviewAt    time.Time // when it was sent to a person; zero when it was not
	Received    int64     // since the first sign, in the small unit of the currency
	Signs       []Sign    // one of each kind, oldest first
	Verdict     Verdict
	ToCheck     []string // payments the rules refused and the learned model doubted, for the person who answers

	Background []Sign        // facts that count only next to a strong sign
	Considered map[Clue]bool // kept after an answer, so a cleared account needs something new
	Answer     Answer        // the latest
	Covered    int64         // the last sign the answer covers; of several mule answers in a row, the first
	Cleared    int64         // the last sign an honest answer covers
	LastSign   int64
}

// Clue is what a sign was seen in, such as one payment or another account.
type Clue struct {
	Kind, ID string
}

// Exists says whether the account ever had a warning sign.
func (c *Case) Exists() bool { return !c.OpenedAt.IsZero() }

// Waiting says whether a person still has to answer.
func (c *Case) Waiting() bool { return !c.ReviewAt.IsZero() && c.Verdict == Open }

// Answer is what a person decided about an account, who it was, when and why.
type Answer struct {
	Verdict Verdict
	By      string
	At      time.Time
	Note    string
}

// SavedReview is one time a person was asked about an account, or answered.
type SavedReview struct {
	SentAt, DecidedAt *time.Time
	Answer            Answer
	Covers            int64 // the last sign the person saw
}

// CaseHistory is everything saved about one account's case, oldest first.
type CaseHistory struct {
	Reviews []SavedReview
	Signs   []SavedSign
}

// CountFrom says which money to count for an account with warning signs.
type CountFrom struct {
	OpenedAt time.Time
	Reported []string // payments reported as fraud
}
