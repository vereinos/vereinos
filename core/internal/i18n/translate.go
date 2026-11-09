package i18n

import (
	"embed"
	"encoding/json"
	"fmt"
	"io/fs"
	"maps"
	"regexp"
	"strconv"
	"strings"
)

// locales are the texts of the core, i18next JSON v4 as in web/, one file
// per code of Codes; translated through Weblate (CONTRIBUTING.md).
//
//go:embed locales/*.json
var locales embed.FS

// catalog maps a language to its texts by flat key ("a.b.c").
type catalog map[string]map[string]string

// texts is loaded at start; the files are part of the build, so a broken
// one is a build error, not a case to handle at run time.
var texts = mustLoad(locales)

func mustLoad(fsys fs.FS) catalog {
	c, err := load(fsys)
	if err != nil {
		panic(err)
	}
	return c
}

func load(fsys fs.FS) (catalog, error) {
	paths, err := fs.Glob(fsys, "locales/*.json")
	if err != nil {
		return nil, err
	}
	c := catalog{}
	for _, path := range paths {
		raw, err := fs.ReadFile(fsys, path)
		if err != nil {
			return nil, err
		}
		var tree map[string]any
		if err := json.Unmarshal(raw, &tree); err != nil {
			return nil, fmt.Errorf("i18n: %s: %w", path, err)
		}
		flat := map[string]string{}
		if err := flatten(flat, "", tree); err != nil {
			return nil, fmt.Errorf("i18n: %s: %w", path, err)
		}
		c[strings.TrimSuffix(strings.TrimPrefix(path, "locales/"), ".json")] = flat
	}
	return c, nil
}

func flatten(out map[string]string, prefix string, tree map[string]any) error {
	for k, v := range tree {
		switch v := v.(type) {
		case string:
			out[prefix+k] = v
		case map[string]any:
			if err := flatten(out, prefix+k+".", v); err != nil {
				return err
			}
		default:
			return fmt.Errorf("%s%s is neither text nor object", prefix, k)
		}
	}
	return nil
}

// chain is the order in which languages are asked: lang, then English,
// then German.
func chain(lang string) []string {
	switch lang {
	case "en":
		return []string{"en", "de"}
	case "de":
		return []string{"de", "en"}
	}
	return []string{lang, "en", "de"}
}

func (c catalog) lookup(lang, key string) (string, bool) {
	for _, l := range chain(lang) {
		if s, ok := c[l][key]; ok && s != "" {
			return s, true
		}
	}
	return "", false
}

func (c catalog) t(lang, key string, vars map[string]string) string {
	s, ok := c.lookup(lang, key)
	if !ok {
		return key
	}
	return fill(s, vars)
}

func (c catalog) plural(lang, key string, n int, vars map[string]string) string {
	withCount := maps.Clone(vars)
	if withCount == nil {
		withCount = map[string]string{}
	}
	withCount["count"] = strconv.Itoa(n)
	// Text and form come from the same language, so a language without
	// texts gets English grammar ("1 item"), as in web/topbar.
	for _, l := range chain(lang) {
		other := c[l][key+"_other"]
		if other == "" {
			continue
		}
		if s := c[l][key+"_"+pluralForm(l, n)]; s != "" {
			return fill(s, withCount)
		}
		return fill(other, withCount)
	}
	return key
}

// pluralForm is the CLDR plural category of n in lang. Only languages with
// a known rule are listed; all others get "other".
func pluralForm(lang string, n int) string {
	switch lang {
	case "de", "en":
		if n == 1 {
			return "one"
		}
	case "fr":
		if n == 0 || n == 1 {
			return "one"
		}
	}
	return "other"
}

var placeholder = regexp.MustCompile(`\{\{([^{}\s]+)\}\}`)

// fill replaces {{name}} by vars[name] in one pass; unknown placeholders
// stay. Nothing is escaped: the caller does that (html/template).
func fill(s string, vars map[string]string) string {
	if len(vars) == 0 || !strings.Contains(s, "{{") {
		return s
	}
	return placeholder.ReplaceAllStringFunc(s, func(m string) string {
		if v, ok := vars[m[2:len(m)-2]]; ok {
			return v
		}
		return m
	})
}

// T returns the text of key in lang with its placeholders {{name}} set
// from vars. A missing or empty text falls back to English, then German;
// if no language has it, T returns key.
func T(lang, key string, vars map[string]string) string {
	return texts.t(lang, key, vars)
}

// Lookup returns the text of key with the fallback of T, or false if no
// language has it.
func Lookup(lang, key string) (string, bool) {
	return texts.lookup(lang, key)
}

// Plural returns the text of key_<form> for n with {{count}} set to n. It
// takes the first of lang, English and German that has key_other; that
// language's CLDR rule picks the form, and a form it lacks falls back to
// its key_other. A language without a known rule always uses key_other.
func Plural(lang, key string, n int, vars map[string]string) string {
	return texts.plural(lang, key, n, vars)
}

// Has reports whether lang itself has a text for key, without fallback.
func Has(lang, key string) bool {
	return texts[lang][key] != ""
}
