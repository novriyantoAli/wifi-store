package reason_test

import (
	"strings"
	"testing"

	"vibe-ddd-golang/internal/common/enum"
	"vibe-ddd-golang/internal/pkg/reason"
	"vibe-ddd-golang/internal/pkg/response"
)

func TestValidate_TrimsAndBounds(t *testing.T) {
	got, err := reason.Validate("  valid reason  ")
	if err != nil {
		t.Fatalf("Validate rejected a valid reason: %v", err)
	}
	if got != "valid reason" {
		t.Fatalf("Validate returned %q, want the trimmed value", got)
	}

	for name, raw := range map[string]string{
		"too short": " four ",
		"too long":  strings.Repeat("r", 301),
		"blank":     "     ",
	} {
		_, err := reason.Validate(raw)
		ae, ok := response.As(err)
		if !ok || ae.Code != enum.CodeInvalidPayload || ae.Message != reason.Refusal {
			t.Fatalf("%s: Validate(%q) = %v, want %s", name, raw, err, reason.Refusal)
		}
	}
}
