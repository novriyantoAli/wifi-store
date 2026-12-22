package phone_test

import (
	"testing"

	"vibe-ddd-golang/internal/pkg/helper/phone"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNormalize(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want string
	}{
		{"local trunk prefix", "081234567890", "+6281234567890"},
		{"country code without plus", "6281234567890", "+6281234567890"},
		{"e164", "+6281234567890", "+6281234567890"},
		{"spaces and dashes", "+62 812-3456-7890", "+6281234567890"},
		{"parentheses", "(0812) 3456 7890", "+6281234567890"},
		{"subscriber only", "81234567890", "+6281234567890"},
		{"shortest valid", "0812345678", "+62812345678"},
		{"longest valid", "0812345678901", "+62812345678901"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := phone.Normalize(tc.in)
			require.NoError(t, err)
			assert.Equal(t, tc.want, got)
		})
	}
}

func TestNormalize_Invalid(t *testing.T) {
	for _, in := range []string{"", "   ", "12345", "0712345678", "+6281234", "0812345678901234", "abc12345"} {
		t.Run(in, func(t *testing.T) {
			_, err := phone.Normalize(in)
			assert.ErrorIs(t, err, phone.ErrInvalid)
		})
	}
}

func TestNormalize_IsIdempotent(t *testing.T) {
	once, err := phone.Normalize("0812-3456-7890")
	require.NoError(t, err)

	twice, err := phone.Normalize(once)
	require.NoError(t, err)
	assert.Equal(t, once, twice)
}
