// Package idempotency holds the one definition of the Idempotency-Key window the
// contract publishes, so two operations cannot validate the same header with two
// constants and two messages (CODING_STANDARDS.md, "One rule, one place").
package idempotency

import (
	"strings"
	"unicode/utf8"
)

// The bounds `API-ORDER-001` and `API-SETTLE-002` publish for the header.
const (
	MinKeyLength = 8
	MaxKeyLength = 128
)

// Key trims a presented key and reports whether it is inside the window. The
// trimmed value is what a caller stores and compares, so the bound is applied to
// the same value the idempotency check uses.
func Key(raw string) (string, bool) {
	key := strings.TrimSpace(raw)
	length := utf8.RuneCountInString(key)
	return key, length >= MinKeyLength && length <= MaxKeyLength
}
