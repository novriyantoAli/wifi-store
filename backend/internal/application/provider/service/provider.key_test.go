package service

import (
	"regexp"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

// storefrontKey is the path format API-STORE-001 accepts, repeated here because
// the generator has to stay inside it: a key outside the window turns an approved
// Provider's Storefront into a permanent NOT_FOUND (AC-STORE-001).
var storefrontKey = regexp.MustCompile(`^[a-z0-9-]{6,40}$`)

func TestSlugify_StaysInsideTheStorefrontKeyWindow(t *testing.T) {
	cases := map[string]string{
		"Kopi":                       "a name shorter than the floor",
		"Kopi Net":                   "an ordinary two-word name",
		"  Kopi   Net  ":             "padded input",
		"Kopi Net Digital Nusantara": "a long name",
		"!!":                         "a name with no usable characters",
		strings.Repeat("Kopi ", 40):  "a name at the API's 150-character ceiling",
	}

	for name, why := range cases {
		key := slugify(name)
		assert.Regexp(t, storefrontKey, key, "%s (%s)", name, why)
		assert.Equal(t, key, slugify(name), "a key must be reproducible for the same name")
	}

	// Different short names still get different keys, so the padding cannot collide
	// them onto one Storefront.
	assert.NotEqual(t, slugify("Kopi"), slugify("Teh"))
	assert.LessOrEqual(t, len(slugify(strings.Repeat("Kopi ", 40))), maxProviderKeyLength-keySuffixRoom,
		"the ceiling leaves room for uniqueKey's suffix")
}
