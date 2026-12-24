package settings

import (
	"fmt"
	"time"
	_ "time/tzdata" // a small server image has no list of time zones
)

// TimeZone is written as its name, such as Africa/Lagos.
type TimeZone struct{ *time.Location }

func (z *TimeZone) UnmarshalText(name []byte) error {
	// Go reads these two as UTC and as wherever the server stands.
	if len(name) == 0 || string(name) == "Local" {
		return fmt.Errorf("%q is not a time zone", name)
	}
	place, err := time.LoadLocation(string(name))
	z.Location = place
	return err
}
