package settings

import (
	"errors"
	"time"
)

type Status string

const (
	Draft    Status = "DRAFT" // waits for a second person
	Live     Status = "LIVE"  // in use
	Replaced Status = "REPLACED"
	Rejected Status = "REJECTED"
)

type Source string

const (
	Change   Source = "CHANGE"
	Reset    Source = "RESET" // back to our defaults
	Rollback Source = "ROLLBACK"
)

// Version is one set of settings that the bank wrote, and what became of it.
type Version struct {
	ID          int64
	Status      Status
	BasedOn     *int64 // nil: our defaults
	Stored      []byte
	Fingerprint string
	Source      Source
	Note        string
	WrittenBy   string
	WrittenAt   time.Time
	DecidedBy   *string
	DecidedAt   *time.Time
}

// Act is who does something, when and why.
type Act struct {
	By   string
	At   time.Time
	Note string
}

var (
	ErrNotFound      = errors.New("there is no such version")
	ErrNothingNew    = errors.New("these settings are already in use")
	ErrNotDraft      = errors.New("this version is not waiting for a decision")
	ErrSamePerson    = errors.New("somebody else must decide on this version")
	ErrOutdated      = errors.New("the settings in use have changed since this was written, write it again")
	ErrNeverReplaced = errors.New("only a version that was in use before can be brought back")
	ErrIncomplete    = errors.New("a name and a reason are needed")
)
