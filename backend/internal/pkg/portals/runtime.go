// Package portals classifies the browser environment that presents a Storefront
// to a Captive Session (REQ-STORE-002, ADR 0003). It depends on nothing: the only
// input is a User-Agent header, and the only output is a Runtime the page reads to
// decide whether it may offer the companion Android app.
package portals

// Runtime is the environment a Storefront page runs in. The vocabulary is closed
// the way the contract closes it: a page that cannot be classified is `unknown`,
// and a client that does not recognize a future value must treat it as `unknown`
// (API-STORE-002 compatibility note).
type Runtime string

// The vocabulary below is the closed set the contract publishes, so its entry in
// GLOSSARY.md must name each value (scripts/glossary-check.sh).
//
// glossary: **Portal Runtime**
const (
	// RuntimeCaptiveAssistant is the operating system's captive sheet: the iOS and
	// macOS Captive Network Assistant, Windows NCSI, and the Windows captive login
	// app. It renders the Storefront but cannot hand off to the app.
	RuntimeCaptiveAssistant Runtime = "captive_assistant"
	// RuntimeCaptiveLoginApp is an Android captive login app presenting the page.
	RuntimeCaptiveLoginApp Runtime = "captive_login_app"
	// RuntimeBrowser is a real browser: the only runtime that may offer the
	// companion app (ADR 0003).
	RuntimeBrowser Runtime = "browser"
	// RuntimeInAppWebview is a social or messaging app's embedded web view.
	RuntimeInAppWebview Runtime = "in_app_webview"
	// RuntimeUnknown is what an unrecognized User-Agent classifies as. It renders
	// web checkout only, like every non-browser runtime (design.md:213).
	RuntimeUnknown Runtime = "unknown"
)

func (r Runtime) String() string { return string(r) }

// IsValid reports whether r is one of the five runtimes the contract defines.
func (r Runtime) IsValid() bool {
	switch r {
	case RuntimeCaptiveAssistant, RuntimeCaptiveLoginApp, RuntimeBrowser,
		RuntimeInAppWebview, RuntimeUnknown:
		return true
	default:
		return false
	}
}

// HandoffAllowed reports whether the page may offer the companion Android app.
// ADR 0003: only a real browser may hand off; every other runtime renders web
// checkout, so a sheet that cannot open a store link never shows one.
func (r Runtime) HandoffAllowed() bool { return r == RuntimeBrowser }
