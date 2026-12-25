package service

import (
	"strings"
	"testing"

	providerEntity "vibe-ddd-golang/internal/application/provider/entity"

	"github.com/stretchr/testify/assert"
)

func TestSlugify_StaysInsideTheStorefrontKeyWindow(t *testing.T) {
	cases := map[string]string{
		"Kopi":                       "a name shorter than the floor",
		"Kopi Net":                   "an ordinary two-word name",
		"  Kopi   Net  ":             "padded input",
		"Kopi Net Digital Nusantara": "a long name",
		"!!":                         "a name with no usable characters",
		strings.Repeat("a", 150):     "a name at the API's 150-character ceiling",
	}

	for name, why := range cases {
		key := slugify(name)
		assert.Regexp(t, providerEntity.KeyPattern, key, "%s (%s)", name, why)
		assert.Equal(t, key, slugify(name), "a key must be reproducible for the same name")
	}

	// Different short names still get different keys, so the padding cannot collide
	// them onto one Storefront.
	assert.NotEqual(t, slugify("Kopi"), slugify("Teh"))
	assert.LessOrEqual(t, len(slugify(strings.Repeat("a", 150))),
		providerEntity.MaxKeyLength-keySuffixRoom,
		"the ceiling leaves room for uniqueKey's suffix")

	// The writer and the reader share one window, so a key the generator produces
	// is a key the Storefront accepts (AC-STORE-001).
	for name := range cases {
		assert.True(t, providerEntity.KeyPattern.MatchString(slugify(name)),
			"the Storefront must accept every key the generator produces: %q", name)
	}
}
