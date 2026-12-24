package rules

import (
	"strconv"

	"fraudengine/internal/logic/wording"
)

// How numbers and times are written in the reason for a decision.

// last follows "in the last": 24 is "day", 72 is "three days", 5 is "five hours".
func last(hours int) string {
	if hours == 1 {
		return "hour"
	}
	if hours == 24 {
		return "day"
	}
	return spell(hours)
}

// spell is "one hour" for 1, "three hours" for 3 and "one day" for 24.
func spell(hours int) string {
	number, unit := hours, "hour"
	if hours%24 == 0 {
		number, unit = hours/24, "day"
	}
	if number != 1 {
		unit += "s"
	}
	return words(number) + " " + unit
}

// span is "a day" for 1, "a week" for 7 and "30 days" for 30.
func span(days int) string {
	switch days {
	case 1:
		return "a day"
	case 7:
		return "a week"
	}
	return strconv.Itoa(days) + " days"
}

var small = []string{"no", "one", "two", "three", "four", "five", "six", "seven", "eight", "nine", "ten", "eleven", "twelve"}

// words is "five" for 5 and "1,000" for 1000.
func words(number int) string {
	if number >= 0 && number < len(small) {
		return small[number]
	}
	return wording.Thousands(int64(number))
}

const million = 1_000_000

// brief is "1m" for 1000000 and "50,000" for 50000.
func brief(amount int64) string {
	if amount != 0 && amount%million == 0 {
		return strconv.FormatInt(amount/million, 10) + "m"
	}
	return wording.Thousands(amount)
}
