package portals_test

import (
	"testing"

	"vibe-ddd-golang/internal/pkg/portals"

	"github.com/stretchr/testify/assert"
)

// ADR 0003: only a real browser may offer the companion app. A captive sheet that
// offered a store link would send the customer to a store it cannot leave the
// walled garden to open.
func TestPortalRuntime_HandoffAllowedOnlyForBrowser(t *testing.T) {
	for _, runtime := range []portals.Runtime{
		portals.RuntimeCaptiveAssistant,
		portals.RuntimeCaptiveLoginApp,
		portals.RuntimeInAppWebview,
		portals.RuntimeUnknown,
		portals.Runtime("future_runtime"),
	} {
		assert.False(t, runtime.HandoffAllowed(), runtime.String())
	}
	assert.True(t, portals.RuntimeBrowser.HandoffAllowed())
}

// The vocabulary is closed, so a runtime the code forgot to add to IsValid is a
// value no session can be stored with. Every declared constant is listed here by
// hand on purpose: deriving the list from the code would make the test agree with
// any bug.
func TestPortalRuntime_IsValidCoversEveryConstant(t *testing.T) {
	for _, runtime := range []portals.Runtime{
		portals.RuntimeCaptiveAssistant,
		portals.RuntimeCaptiveLoginApp,
		portals.RuntimeBrowser,
		portals.RuntimeInAppWebview,
		portals.RuntimeUnknown,
	} {
		assert.True(t, runtime.IsValid(), runtime.String())
		assert.NotEmpty(t, runtime.String())
	}

	assert.False(t, portals.Runtime("").IsValid())
	assert.False(t, portals.Runtime("Browser").IsValid())
	assert.False(t, portals.Runtime("future_runtime").IsValid())
}
