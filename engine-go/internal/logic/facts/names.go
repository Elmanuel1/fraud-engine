package facts

import (
	"strconv"

	"fraudengine/internal/model"
)

// The names are the ones the model learned, so they are the same in the Python engine.

const (
	sender   = "sender"
	receiver = "receiver"
)

// short is "1 day" for 24, "3 days" for 72 and "5 hours" for 5.
func short(hours int) string {
	number, unit := hours, " hour"
	if hours%24 == 0 {
		number, unit = hours/24, " day"
	}
	if number != 1 {
		unit += "s"
	}
	return strconv.Itoa(number) + unit
}

var followed = [model.BothWays]string{model.Out: "sent to", model.In: "received from"}
