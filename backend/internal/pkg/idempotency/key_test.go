package idempotency_test

import (
	"strings"
	"testing"

	"vibe-ddd-golang/internal/pkg/idempotency"
)

// The one window both writes use: the key is trimmed before it is bounded and
// stored, so a padded key is the same key.
func TestKey_TrimsAndBounds(t *testing.T) {
	key, ok := idempotency.Key("  " + strings.Repeat("a", 8) + "  ")
	if !ok {
		t.Fatalf("an 8-character key inside padding must be accepted")
	}
	if key != strings.Repeat("a", 8) {
		t.Fatalf("key = %q, want the trimmed value", key)
	}

	cases := []struct {
		name string
		key  string
		ok   bool
	}{
		{"too short", strings.Repeat("a", 7), false},
		{"lower bound", strings.Repeat("a", 8), true},
		{"upper bound", strings.Repeat("a", 128), true},
		{"too long", strings.Repeat("a", 129), false},
		{"blank padding", "        ", false},
		{"runes not bytes", strings.Repeat("é", 8), true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, ok := idempotency.Key(tc.key); ok != tc.ok {
				t.Fatalf("Key(%d chars) accepted = %v, want %v", len([]rune(tc.key)), ok, tc.ok)
			}
		})
	}
}
