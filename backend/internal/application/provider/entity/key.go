package entity

import (
	"fmt"
	"regexp"
)

// Provider key window from API-STORE-001: a Storefront path segment is 6 to 40
// characters of [a-z0-9-]. These describe the shape of providers.key, so they live
// beside the column rather than in either of its two users: the generator that
// writes a key (provider service) and the only reader that resolves one (the
// catalog Storefront). Both check the same value, so a key the generator produces
// is a key the Storefront accepts.
const (
	MinKeyLength = 6
	MaxKeyLength = 40
)

// KeyPattern is the shape a Storefront key must have, derived from the window above
// so the two cannot disagree.
var KeyPattern = regexp.MustCompile(fmt.Sprintf(
	`^[a-z0-9-]{%d,%d}$`, MinKeyLength, MaxKeyLength,
))
