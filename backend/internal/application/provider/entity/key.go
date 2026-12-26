package entity

import (
	"fmt"
	"regexp"
)

// Provider key window from API-STORE-001: a Storefront path segment is 6 to 40
// characters of [a-z0-9-]. These describe the shape of providers.key, so they live
// beside the column rather than in either of its two users: the generator that
// writes a key (provider service) and the reader that resolves one (the catalog
// Storefront). Both ask IsValidKey, so a key the generator produces is a key the
// Storefront accepts.
const (
	MinKeyLength = 6
	MaxKeyLength = 40
)

// keyPattern is derived from the window above, so the two cannot disagree.
var keyPattern = regexp.MustCompile(fmt.Sprintf(
	`^[a-z0-9-]{%d,%d}$`, MinKeyLength, MaxKeyLength,
))

// IsValidKey reports whether key has the shape a Storefront path segment must have.
func IsValidKey(key string) bool { return keyPattern.MatchString(key) }
