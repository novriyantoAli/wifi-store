// Package phone normalises Indonesian mobile numbers to canonical E.164 form.
//
// Every write and every lookup goes through Normalize so that 0812-3456-7890,
// 6281234567890, and +62 812 3456 7890 all resolve to the same account.
package phone

import (
	"errors"
	"regexp"
	"strings"
)

// ErrInvalid reports a value that cannot be a supported mobile number.
var ErrInvalid = errors.New("invalid phone number")

const (
	// CountryCode is the E.164 prefix for Indonesia.
	CountryCode = "+62"

	minSubscriberDigits = 8
	maxSubscriberDigits = 12
)

var nonDigits = regexp.MustCompile(`[^0-9]`)

// Normalize returns the canonical E.164 form (+62xxxxxxxxx) of a mobile number.
// Accepted inputs: 08…, 8…, 628…, +628…, with spaces, dashes, dots, or parens.
func Normalize(raw string) (string, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", ErrInvalid
	}

	s = strings.ReplaceAll(s, "+", "")
	s = nonDigits.ReplaceAllString(s, "")

	switch {
	case strings.HasPrefix(s, "62"):
		s = strings.TrimPrefix(s, "62")
	case strings.HasPrefix(s, "0"):
		s = strings.TrimPrefix(s, "0")
	}

	if !strings.HasPrefix(s, "8") {
		return "", ErrInvalid
	}
	if len(s) < minSubscriberDigits || len(s) > maxSubscriberDigits {
		return "", ErrInvalid
	}
	return CountryCode + s, nil
}
