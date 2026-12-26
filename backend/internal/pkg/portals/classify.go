package portals

import "strings"

// Classify maps a raw User-Agent header to a Portal Runtime. Nothing else is
// consulted: a request field can never name its own runtime (AC-STORE-006).
//
// The groups are ordered and the first match wins, because the User-Agents
// overlap: an Android WebView also claims "Chrome/" and "Safari/", a captive sheet
// usually claims "Mozilla/", and Facebook's in-app browser carries a full Chrome
// User-Agent. Testing the narrower environment first is the whole rule.
//
// A sheet that carries no vendor token classifies as unknown. That is a defined
// outcome rather than a failure: design.md:213 makes every non-browser runtime
// render web checkout only, so an unrecognized agent loses the app hand-off and
// nothing else.
func Classify(userAgent string) Runtime {
	agent := strings.ToLower(strings.TrimSpace(userAgent))
	for _, group := range runtimeRules {
		for _, token := range group.tokens {
			if strings.Contains(agent, token) {
				return group.runtime
			}
		}
	}
	return RuntimeUnknown
}

// ruleGroup is one classification group: any of its tokens wins the group's
// runtime, and groups are tried in declaration order.
type ruleGroup struct {
	runtime Runtime
	tokens  []string
}

// runtimeRules is the ordered rule table Classify reads. A new environment is a
// new group in this list — or a token in an existing one — never a branch.
var runtimeRules = []ruleGroup{
	{
		runtime: RuntimeCaptiveAssistant,
		tokens: []string{
			// iOS and macOS Captive Network Assistant. Its User-Agent ends in
			// "CaptiveNetworkSupport-357.1.1 wispr", with no "Mozilla/" prefix on
			// some OS versions.
			"captivenetworksupport",
			// Windows NCSI connectivity probe ("Microsoft NCSI") and the Windows
			// captive login app.
			"microsoft ncsi",
			"networkportalsignin",
		},
	},
	{
		runtime: RuntimeCaptiveLoginApp,
		tokens: []string{
			"androidcaptiveportal",
			"captiveportalclient",
		},
	},
	{
		runtime: RuntimeInAppWebview,
		tokens: []string{
			"; wv)",          // Android WebView: the "; wv)" platform token
			"fbav",           // Facebook
			"fban",           // Facebook
			"fb_iab",         // Facebook in-app browser
			"instagram",      // Instagram
			"micromessenger", // WeChat
			"line/",          // LINE
			"whatsapp",       // WhatsApp
		},
	},
	{
		runtime: RuntimeBrowser,
		tokens: []string{
			"mozilla/", "chrome/", "safari/", "firefox/", "edg/",
		},
	},
}
