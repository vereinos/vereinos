package desk

import (
	"net/url"
	"regexp"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// Limits of an entry.
const (
	MaxTitleLen = 120 // characters per language
	MaxTextLen  = 300 // characters per language
	MaxRows     = 5   // rows of a list tile
	maxURLLen   = 2048
	maxLangs    = 32
)

var (
	// idPattern is the pattern of Item.ID and of a tile ID.
	idPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9.-]{0,63}$`)
	// textKeyPattern: an i18n key below desk.text.
	textKeyPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]*(\.[A-Za-z0-9][A-Za-z0-9_-]*){0,4}$`)
	// langPattern: a BCP 47 language tag such as "de" or "pt-BR".
	langPattern = regexp.MustCompile(`^[a-z]{2,3}(-[A-Za-z0-9]{2,8}){0,2}$`)
)

// Reasons an entry is dropped. They go to the log with the source key,
// never with the content of the entry.
const (
	reasonID       = "invalid_id"
	reasonDupID    = "duplicate_id"
	reasonTitle    = "invalid_title"
	reasonText     = "invalid_text"
	reasonTextKey  = "text_key_not_core"
	reasonURL      = "invalid_url"
	reasonCount    = "negative_count"
	reasonStep     = "invalid_step"
	reasonTooMany  = "too_many_items"
	reasonStepElse = "step_outside_wizards"
	reasonTileElse = "tile_data_outside_tiles"
	reasonKind     = "invalid_kind"
	reasonRows     = "invalid_rows"
)

// valid returns the valid items of s as entries, at most
// MaxItemsPerSource, with At in loc. Dropped items are logged with source
// and reason only.
func (h *Handler) valid(s registered, items []Item, loc *time.Location) []Entry {
	out := []Entry{}
	seen := map[string]bool{}
	dropped := map[string]int{}
	for _, it := range items {
		reason := check(s, it)
		if reason == "" && seen[it.ID] {
			reason = reasonDupID
		}
		if reason == "" && len(out) == MaxItemsPerSource {
			reason = reasonTooMany
		}
		if reason != "" {
			dropped[reason]++
			continue
		}
		seen[it.ID] = true
		out = append(out, entry(s.key, it, loc))
	}
	for reason, n := range dropped {
		h.log.Warn("desk: entries dropped", "source", s.key, "reason", reason, "count", n)
	}
	return out
}

func entry(source string, it Item, loc *time.Location) Entry {
	e := Entry{Source: source, ID: it.ID, Title: it.Title, Text: it.Text, URL: it.URL, Count: it.Count, Kind: it.Kind, Rows: it.Rows}
	if it.At != nil {
		at := it.At.In(loc)
		e.At = &at
	}
	if it.Step != nil {
		e.Step = &ProgressJSON{Done: it.Step.Done, Total: it.Step.Total}
	}
	return e
}

// check returns why it is invalid for source s, or "" if it is valid.
func check(s registered, it Item) string {
	core := strings.HasPrefix(s.key, "core.")
	switch {
	case !idPattern.MatchString(it.ID):
		return reasonID
	case it.Title.Key != "" && !core, it.Text != nil && it.Text.Key != "" && !core:
		return reasonTextKey
	case !validText(it.Title, MaxTitleLen):
		return reasonTitle
	case it.Text != nil && !validText(*it.Text, MaxTextLen):
		return reasonText
	case !validURL(it.URL):
		return reasonURL
	case it.Count != nil && *it.Count < 0:
		return reasonCount
	case it.Step != nil && s.section != SectionWizards:
		return reasonStepElse
	case it.Step != nil && (it.Step.Done < 0 || it.Step.Total < 1 || it.Step.Done > it.Step.Total):
		return reasonStep
	case (it.Kind != "" || it.Rows != nil) && s.section != SectionTiles:
		return reasonTileElse
	case !validKind(it):
		return reasonKind
	case !validRows(it.Rows, core):
		return reasonRows
	}
	return ""
}

// validText: either a key or at least one language, never both; every
// text non-empty, at most maxLen characters, without control characters.
func validText(t Text, maxLen int) bool {
	if t.Key != "" {
		return len(t.ByLang) == 0 && textKeyPattern.MatchString(t.Key)
	}
	if len(t.ByLang) == 0 || len(t.ByLang) > maxLangs {
		return false
	}
	for lang, v := range t.ByLang {
		if !langPattern.MatchString(lang) || v == "" || !utf8.ValidString(v) ||
			utf8.RuneCountInString(v) > maxLen || strings.ContainsFunc(v, unicode.IsControl) {
			return false
		}
	}
	return true
}

// validURL reports whether raw is a path of the core ("/…", not "//")
// or an absolute http(s) URL with a host and without user info. It refuses
// "javascript:" and other schemes, protocol-relative links, backslashes
// (which browsers read as slashes) and whitespace or control characters.
func validURL(raw string) bool {
	if raw == "" || len(raw) > maxURLLen || strings.ContainsFunc(raw, func(r rune) bool {
		return r == '\\' || unicode.IsSpace(r) || unicode.IsControl(r)
	}) || !utf8.ValidString(raw) {
		return false
	}
	if strings.HasPrefix(raw, "/") {
		return !strings.HasPrefix(raw, "//")
	}
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.Hostname() == "" || u.User != nil || u.Opaque != "" {
		return false
	}
	// url.Parse lowercases the scheme; the raw text must start with it as
	// well, so "HTTPS://…" and the like are not passed on unchecked.
	return strings.HasPrefix(raw, u.Scheme+"://")
}

// ValidText reports whether t follows the rules of an entry text with at
// most maxLen characters per language, for other packages that store
// texts which later become entries (notifications).
func ValidText(t Text, maxLen int) bool { return validText(t, maxLen) }

// ValidURL reports whether raw follows the rules of Item.URL.
func ValidURL(raw string) bool { return validURL(raw) }

// validKind: no kind, or one of the kinds with what it needs: count a
// Count, list Rows, event At. Rows come only with list.
func validKind(it Item) bool {
	switch it.Kind {
	case "":
		return it.Rows == nil
	case KindCount:
		return it.Count != nil && it.Rows == nil
	case KindList:
		return len(it.Rows) > 0
	case KindEvent:
		return it.At != nil && it.Rows == nil
	}
	return false
}

// validRows: at most MaxRows, each with a title of an entry and an
// optional link of an entry; keys only for core sources.
func validRows(rows []Row, core bool) bool {
	if len(rows) > MaxRows {
		return false
	}
	for _, r := range rows {
		if (r.Title.Key != "" && !core) || !validText(r.Title, MaxTitleLen) || (r.URL != "" && !validURL(r.URL)) {
			return false
		}
	}
	return true
}
