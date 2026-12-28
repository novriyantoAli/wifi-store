// Package reason holds the one 5–300 character window and trimmed validation
// every customer-service style reason field publishes, so API-CS-002,
// API-SETTLE-004, and API-WALLET-006 cannot drift into three vocabularies.
package reason

import (
	"strings"
	"unicode/utf8"

	"vibe-ddd-golang/internal/pkg/response"
)

// The published reason window shared by the refund, rejection, and adjustment
// operations.
const (
	MinLength = 5
	MaxLength = 300
	// Refusal is the one message every operation renders outside the window.
	Refusal = "reason must be 5 to 300 characters"
)

// Validate trims the presented reason and returns the stored value, or the
// shared refusal when the trimmed value is outside the window.
func Validate(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	length := utf8.RuneCountInString(trimmed)
	if length < MinLength || length > MaxLength {
		return "", response.NewBadRequestException(Refusal)
	}
	return trimmed, nil
}
