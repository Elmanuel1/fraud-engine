// Package wording says how numbers are written for people.
package wording

import "strconv"

// Thousands is "1,000,000" for 1000000.
func Thousands(number int64) string {
	digits, sign := strconv.FormatInt(number, 10), ""
	if number < 0 {
		digits, sign = digits[1:], "-"
	}
	for i := len(digits) - 3; i > 0; i -= 3 {
		digits = digits[:i] + "," + digits[i:]
	}
	return sign + digits
}
