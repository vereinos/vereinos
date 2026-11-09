// Command i18ncheck checks i18next JSON v4 locale folders: German and English
// must have the same keys and no empty texts, every other language may only
// use keys of English (plus extra plural forms), and placeholders {{x}} must
// match English. It prints the coverage of each language.
//
// Usage: go run ./scripts/i18ncheck <locales folder>…
package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// languages are the codes a locale file may have: the EU languages and
// Simplified Chinese. Keep in step with LANGUAGES in web/ui/src/lib/languages.ts.
var languages = []string{
	"bg", "cs", "da", "de", "el", "en", "es", "et", "fi", "fr", "ga", "hr", "hu",
	"it", "lt", "lv", "mt", "nl", "pl", "pt", "ro", "sk", "sl", "sv", "zh-Hans",
}

// extraPlurals are the CLDR plural forms English does not use.
var extraPlurals = []string{"_zero", "_two", "_few", "_many"}

var placeholder = regexp.MustCompile(`\{\{\s*-?\s*([^},]+?)\s*(?:,[^}]*)?\}\}`)

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "usage: i18ncheck <locales folder>…")
		os.Exit(2)
	}
	ok := true
	for _, dir := range os.Args[1:] {
		if !check(dir, os.Stdout) {
			ok = false
		}
	}
	if !ok {
		os.Exit(1)
	}
}

// check reports every problem in dir to w, then the coverage of each
// language. It returns false if there was a problem.
func check(dir string, w io.Writer) bool {
	c := checker{w: w}
	paths, err := filepath.Glob(filepath.Join(dir, "*.json"))
	if err != nil {
		c.fail(dir, "", err.Error())
		return false
	}
	if len(paths) == 0 {
		c.fail(dir, "", "no locale files")
		return false
	}
	texts := map[string]map[string]string{}
	files := map[string]string{}
	for _, path := range paths {
		code := strings.TrimSuffix(filepath.Base(path), ".json")
		if !slices.Contains(languages, code) {
			c.fail(path, "", "unknown language code "+code)
			continue
		}
		flat, err := load(path)
		var bad *valueError
		if errors.As(err, &bad) {
			c.fail(path, bad.key, "value is neither text nor object")
			continue
		} else if err != nil {
			c.fail(path, "", err.Error())
			continue
		}
		texts[code], files[code] = flat, path
	}
	en, de := texts["en"], texts["de"]
	if en == nil || de == nil {
		for _, code := range []string{"de", "en"} {
			if _, err := os.Stat(filepath.Join(dir, code+".json")); errors.Is(err, os.ErrNotExist) {
				c.fail(dir, "", code+".json is missing")
			}
		}
		return false
	}

	for _, key := range sortedKeys(de) {
		if _, ok := en[key]; !ok {
			c.fail(files["de"], key, "only in de, missing in en")
		}
	}
	for _, key := range sortedKeys(en) {
		if _, ok := de[key]; !ok {
			c.fail(files["en"], key, "only in en, missing in de")
		}
	}
	for _, code := range []string{"de", "en"} {
		for _, key := range sortedKeys(texts[code]) {
			if texts[code][key] == "" {
				c.fail(files[code], key, "empty text")
			}
		}
	}

	codes := sortedKeys(texts)
	for _, code := range codes {
		if code == "en" {
			continue
		}
		for _, key := range sortedKeys(texts[code]) {
			text := texts[code][key]
			source, ok := en[key]
			if !ok && code != "de" {
				source, ok = pluralSource(en, key)
			}
			if !ok {
				if code != "de" { // de was reported above
					c.fail(files[code], key, "key not in en")
				}
				continue
			}
			if text == "" {
				continue
			}
			if got, want := placeholders(text), placeholders(source); !slices.Equal(got, want) {
				c.fail(files[code], key, fmt.Sprintf("placeholders %v, en has %v", got, want))
			}
		}
	}

	fmt.Fprintf(w, "coverage %s:\n", dir)
	for _, code := range codes {
		if code == "en" {
			continue
		}
		done := 0
		for key := range en {
			if texts[code][key] != "" {
				done++
			}
		}
		pct := 100
		if len(en) > 0 {
			pct = done * 100 / len(en)
		}
		fmt.Fprintf(w, "  %s %d %%\n", code, pct)
	}
	return c.ok()
}

type checker struct {
	w      io.Writer
	failed bool
}

func (c *checker) fail(file, key, reason string) {
	c.failed = true
	if key == "" {
		fmt.Fprintf(c.w, "%s: %s\n", file, reason)
		return
	}
	fmt.Fprintf(c.w, "%s: %s: %s\n", file, key, reason)
}

func (c *checker) ok() bool { return !c.failed }

// load reads a nested i18next JSON file into dotted keys. Only strings and
// objects are allowed: translations are foreign content.
func load(path string) (map[string]string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	var root any
	if err := dec.Decode(&root); err != nil {
		return nil, fmt.Errorf("invalid JSON: %w", err)
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return nil, errors.New("invalid JSON: data after the object")
	}
	obj, ok := root.(map[string]any)
	if !ok {
		return nil, errors.New("not a JSON object")
	}
	flat := map[string]string{}
	return flat, flatten("", obj, flat)
}

func flatten(prefix string, obj map[string]any, out map[string]string) error {
	for k, v := range obj {
		key := prefix + k
		switch v := v.(type) {
		case string:
			out[key] = v
		case map[string]any:
			if err := flatten(key+".", v, out); err != nil {
				return err
			}
		default:
			return &valueError{key}
		}
	}
	return nil
}

type valueError struct{ key string }

func (e *valueError) Error() string { return e.key + ": value is neither text nor object" }

// pluralSource returns the English text for an extra plural form such as
// x_few, which languages with more forms than English may add.
func pluralSource(en map[string]string, key string) (string, bool) {
	for _, suffix := range extraPlurals {
		if base, ok := strings.CutSuffix(key, suffix); ok {
			text, ok := en[base+"_other"]
			return text, ok
		}
	}
	return "", false
}

// placeholders returns the sorted, distinct names of the {{x}} in text.
func placeholders(text string) []string {
	names := []string{}
	for _, m := range placeholder.FindAllStringSubmatch(text, -1) {
		if !slices.Contains(names, m[1]) {
			names = append(names, m[1])
		}
	}
	slices.Sort(names)
	return names
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
}
