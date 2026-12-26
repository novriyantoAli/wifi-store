package portals_test

import (
	"testing"

	"vibe-ddd-golang/internal/pkg/portals"

	"github.com/stretchr/testify/assert"
)

// TestPortalRuntime_ClassifiedFromUserAgent is AC-STORE-006's classification half:
// the operating system's captive sheet is not a browser, so it may not hand off to
// the app. The table is ordered by rule group so a reader can see which group a
// case is meant to reach; several agents also carry "Mozilla/" or "Chrome/", and
// the first match is what decides.
func TestPortalRuntime_ClassifiedFromUserAgent(t *testing.T) {
	cases := map[string]struct {
		userAgent string
		want      portals.Runtime
	}{
		"iOS captive network assistant": {
			userAgent: "Mozilla/5.0 (iPhone; CPU iPhone OS 17_1 like Mac OS X) " +
				"AppleWebKit/605.1.15 (KHTML, like Gecko) Mobile/15E148 " +
				"CaptiveNetworkSupport-357.1.1 wispr",
			want: portals.RuntimeCaptiveAssistant,
		},
		"Windows NCSI connectivity probe": {
			userAgent: "Microsoft NCSI",
			want:      portals.RuntimeCaptiveAssistant,
		},
		"Windows captive login app": {
			userAgent: "Mozilla/5.0 (Windows NT 10.0; Win64; x64) NetworkPortalSignin",
			want:      portals.RuntimeCaptiveAssistant,
		},
		"Android captive login app": {
			userAgent: "Mozilla/5.0 (Linux; Android 13; SM-A125F) AppleWebKit/537.36 " +
				"(KHTML, like Gecko) AndroidCaptivePortal",
			want: portals.RuntimeCaptiveLoginApp,
		},
		"Android WebView": {
			userAgent: "Mozilla/5.0 (Linux; Android 13; SM-A125F Build/TP1A; wv) " +
				"AppleWebKit/537.36 (KHTML, like Gecko) Version/4.0 Chrome/119.0 " +
				"Mobile Safari/537.36",
			want: portals.RuntimeInAppWebview,
		},
		"Facebook in-app browser": {
			userAgent: "Mozilla/5.0 (iPhone; CPU iPhone OS 17_1 like Mac OS X) " +
				"AppleWebKit/605.1.15 (KHTML, like Gecko) Mobile/15E148 " +
				"[FBAN/FBIOS;FBAV/440.0.0.30.102;FBBV/580000000]",
			want: portals.RuntimeInAppWebview,
		},
		"WhatsApp in-app browser": {
			userAgent: "WhatsApp/2.23.1.76 A",
			want:      portals.RuntimeInAppWebview,
		},
		"Chrome on desktop": {
			userAgent: "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 " +
				"(KHTML, like Gecko) Chrome/120.0.0.0 Safari/537.36",
			want: portals.RuntimeBrowser,
		},
		"Safari on iOS": {
			userAgent: "Mozilla/5.0 (iPhone; CPU iPhone OS 17_1 like Mac OS X) " +
				"AppleWebKit/605.1.15 (KHTML, like Gecko) Version/17.1 " +
				"Mobile/15E148 Safari/604.1",
			want: portals.RuntimeBrowser,
		},
		"no User-Agent at all": {
			userAgent: "",
			want:      portals.RuntimeUnknown,
		},
	}

	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			assert.Equal(t, tc.want, portals.Classify(tc.userAgent))
		})
	}
}

// A User-Agent the table knows nothing about is `unknown`, not a failed request:
// the page then renders web checkout only (design.md:213).
func TestPortalRuntime_UnknownForUnrecognizedAgent(t *testing.T) {
	for _, userAgent := range []string{
		"",
		"   ",
		"curl/8.4.0",
		"SomeCrawler/1.0 (+http://example.com/bot)",
		"Dalvik/2.1.0 (Linux; U; Android 13)",
	} {
		assert.Equal(t, portals.RuntimeUnknown, portals.Classify(userAgent), userAgent)
	}
}

// Header values arrive with whatever padding a client sends, and the token match is
// case-insensitive, so a sheet cannot escape classification by shouting.
func TestPortalRuntime_IgnoresCaseAndPadding(t *testing.T) {
	assert.Equal(t, portals.RuntimeCaptiveAssistant,
		portals.Classify("  MICROSOFT NCSI  "))
	assert.Equal(t, portals.RuntimeInAppWebview,
		portals.Classify("\tMozilla/5.0 (Linux; Android 13; wv) Chrome/119.0 Safari/537.36 "))
	assert.Equal(t, portals.RuntimeBrowser, portals.Classify("FIREFOX/121.0"))
}
