package enum

import (
	"net/http"
	"testing"
)

// The marketplace contract pins five new stable codes to specific HTTP statuses.
// Clients branch on the code, so a wrong mapping is a contract break (wifi-2,
// API contract "New stable result codes").
func TestMarketplaceResultCodesMapToContractStatuses(t *testing.T) {
	tests := []struct {
		code   ResultCode
		status int
	}{
		{CodeInsufficientBalance, http.StatusPaymentRequired},
		{CodeCaptiveSessionExpired, http.StatusGone},
		{CodeProductUnavailable, http.StatusConflict},
		{CodeProvisioningRejected, http.StatusUnprocessableEntity},
		{CodeSettlementBlocked, http.StatusConflict},
	}

	for _, tt := range tests {
		t.Run(tt.code.ToString(), func(t *testing.T) {
			if got := tt.code.DefaultHTTPStatus(); got != tt.status {
				t.Fatalf("DefaultHTTPStatus() = %d, want %d", got, tt.status)
			}
		})
	}
}

// Envelope construction maps a bare HTTP status back to a code when the handler
// supplied none; 402 and 410 must not collapse to INTERNAL_ERROR.
func TestDefaultResultCodeCoversMarketplaceStatuses(t *testing.T) {
	tests := []struct {
		status int
		want   ResultCode
	}{
		{http.StatusPaymentRequired, CodeInsufficientBalance},
		{http.StatusGone, CodeCaptiveSessionExpired},
		{http.StatusUnprocessableEntity, CodeUnprocessableEntity},
	}

	for _, tt := range tests {
		if got := DefaultResultCode(tt.status); got != tt.want {
			t.Fatalf("DefaultResultCode(%d) = %q, want %q", tt.status, got, tt.want)
		}
	}
}
