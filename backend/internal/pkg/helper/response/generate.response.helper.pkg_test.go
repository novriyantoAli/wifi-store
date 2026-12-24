package responsehelper

import (
	"strings"
	"testing"

	"vibe-ddd-golang/internal/common/enum"
)

// A code with no human message falls back to "Internal server error.", which
// misleads clients that surface the envelope message. The marketplace codes must
// each have a safe message.
func TestDefaultMessageCoversMarketplaceCodes(t *testing.T) {
	codes := []enum.ResultCode{
		enum.CodeInsufficientBalance,
		enum.CodeCaptiveSessionExpired,
		enum.CodeProductUnavailable,
		enum.CodeProvisioningRejected,
		enum.CodeSettlementBlocked,
	}

	for _, code := range codes {
		if msg := DefaultMessage(code); msg == "" || strings.Contains(strings.ToLower(msg), "internal server error") {
			t.Fatalf("DefaultMessage(%q) = %q, want a non-internal message", code, msg)
		}
	}
}
