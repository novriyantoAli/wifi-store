// Package idempotency holds the one definition of the Idempotency-Key window the
// contract publishes, so two operations cannot validate the same header with two
// constants and two messages (CODING_STANDARDS.md, "One rule, one place").
package idempotency

import (
	"strings"
	"unicode/utf8"

	"vibe-ddd-golang/internal/pkg/response"
)

// The bounds `API-ORDER-001` and `API-SETTLE-002` publish for the header.
const (
	MinKeyLength = 8
	MaxKeyLength = 128
)

// Refusal is the one message both operations render when a presented key is
// outside the published window.
const Refusal = "Idempotency-Key must be 8 to 128 characters"

// Key trims a presented key and reports whether it is inside the window. The
// trimmed value is what a caller stores and compares, so the bound is applied to
// the same value the idempotency check uses.
func Key(raw string) (string, bool) {
	key := strings.TrimSpace(raw)
	length := utf8.RuneCountInString(key)
	return key, length >= MinKeyLength && length <= MaxKeyLength
}

// Validate trims a presented key and returns the shared refusal when it is
// outside the window, so neither caller repeats the message ("One rule, one
// place").
func Validate(raw string) (string, error) {
	key, ok := Key(raw)
	if !ok {
		return "", response.NewBadRequestException(Refusal)
	}
	return key, nil
}
