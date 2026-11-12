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

// names are the languages in their own language, as language.<code> in
// web/app/src/locales; a test compares them.
var names = map[string]string{
	"bg": "Български", "cs": "Čeština", "da": "Dansk", "de": "Deutsch",
	"el": "Ελληνικά", "en": "English", "es": "Español", "et": "Eesti",
	"fi": "Suomi", "fr": "Français", "ga": "Gaeilge", "hr": "Hrvatski",
	"hu": "Magyar", "it": "Italiano", "lt": "Lietuvių", "lv": "Latviešu",
	"mt": "Malti", "nl": "Nederlands", "pl": "Polski", "pt": "Português",
	"ro": "Română", "sk": "Slovenčina", "sl": "Slovenščina", "sv": "Svenska",
	"zh-Hans": "简体中文",
}

// Name is the language code in its own language ("Français" for fr), so
// it reads the same whatever language the reader has; "" for an unknown
// code.
func Name(code string) string {
	return names[code]
}
