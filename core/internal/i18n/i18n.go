// Package i18n holds the languages of VereinOS for the core.
package i18n

import "slices"

// Codes are the languages of all surfaces: the EU languages and Simplified
// Chinese. Keep in step with LANGUAGES in web/ui/src/lib/languages.ts, the
// copy in scripts/i18ncheck, hilfe.Languages in docs/hilfe and the CHECK on
// accounts.language (migration 0033); tests compare this list with the copies.
var Codes = []string{
	"bg", "cs", "da", "de", "el", "en", "es", "et", "fi", "fr", "ga", "hr", "hu",
	"it", "lt", "lv", "mt", "nl", "pl", "pt", "ro", "sk", "sl", "sv", "zh-Hans",
}

// Valid reports whether code is one of Codes, exactly as written there.
func Valid(code string) bool {
	return slices.Contains(Codes, code)
}
