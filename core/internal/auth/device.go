package auth

import "strings"

// maxUserAgent limits how much of a User-Agent deviceName looks at.
const maxUserAgent = 512

// uaRule maps a marker in a User-Agent to a label of the allowlist.
type uaRule struct{ marker, label string }

// Order matters: the first match wins. iPad and iPhone come before Mac
// (iPadOS may claim "Macintosh" only without them), Android before Linux,
// and the browsers built on Chrome before Chrome.
var (
	uaSystems = []uaRule{
		{"iPhone", "iPhone"},
		{"iPad", "iPad"},
		{"Android", "Android"},
		{"CrOS", "ChromeOS"},
		{"Windows", "Windows"},
		{"Macintosh", "macOS"},
		{"Linux", "Linux"},
	}
	uaBrowsers = []uaRule{
		{"Edg/", "Edge"},
		{"EdgA/", "Edge"},
		{"EdgiOS/", "Edge"},
		{"OPR/", "Opera"},
		{"SamsungBrowser/", "Samsung Internet"},
		{"Firefox/", "Firefox"},
		{"FxiOS/", "Firefox"},
		{"CriOS/", "Chrome"},
		{"Chrome/", "Chrome"},
		{"Safari/", "Safari"},
	}
)

// deviceName derives a coarse label such as "Android · Chrome" from a
// User-Agent. Only labels of the allowlists above come out, never a part
// of ua, so neither versions nor device models reach the database; ""
// stands for an unknown device (the surface shows its own text).
func deviceName(ua string) string {
	if len(ua) > maxUserAgent {
		ua = ua[:maxUserAgent]
	}
	system, browser := firstMatch(ua, uaSystems), firstMatch(ua, uaBrowsers)
	switch {
	case system == "":
		return ""
	case browser == "":
		return system
	}
	return system + " · " + browser
}

func firstMatch(ua string, rules []uaRule) string {
	for _, r := range rules {
		if strings.Contains(ua, r.marker) {
			return r.label
		}
	}
	return ""
}
