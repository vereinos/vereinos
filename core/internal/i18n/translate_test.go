package i18n

import (
	"maps"
	"slices"
	"testing"
	"testing/fstest"
)

func testCatalog(t *testing.T) catalog {
	t.Helper()
	c, err := load(fstest.MapFS{
		"locales/de.json": {Data: []byte(`{"a": {"both": "Hallo {{name}}", "deOnly": "nur de", "empty": "leer"},
			"items_one": "{{count}} Ding", "items_other": "{{count}} Dinge von {{name}}",
			"things_other": "{{count}} Sachen"}`)},
		"locales/en.json": {Data: []byte(`{"a": {"both": "Hello {{name}}, {{x}}", "enOnly": "only en", "empty": ""},
			"items_one": "{{count}} item", "items_other": "{{count}} items of {{name}}",
			"things_one": "{{count}} thing", "things_other": "{{count}} things"}`)},
		"locales/fr.json": {Data: []byte(`{"a": {"both": "Bonjour {{name}}"},
			"items_one": "{{count}} chose", "items_other": "{{count}} choses de {{name}}"}`)},
		"locales/pl.json": {Data: []byte(`{}`)},
	})
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestT(t *testing.T) {
	c := testCatalog(t)
	vars := map[string]string{"name": "<Anna>", "count": "7"}
	for _, tc := range []struct{ name, lang, key, want string }{
		{"hit in de", "de", "a.both", "Hallo <Anna>"},
		{"hit in fr", "fr", "a.both", "Bonjour <Anna>"},
		{"only en, fr asked", "fr", "a.enOnly", "only en"},
		{"only en, de asked", "de", "a.enOnly", "only en"},
		{"only de, fr asked", "fr", "a.deOnly", "nur de"},
		{"only de, en asked", "en", "a.deOnly", "nur de"},
		{"empty in en falls back", "en", "a.empty", "leer"},
		{"unknown key", "de", "a.missing", "a.missing"},
		{"object is no text", "de", "a", "a"},
		{"unknown placeholder stays", "en", "a.both", "Hello <Anna>, {{x}}"},
		{"unknown language takes en", "xx", "a.both", "Hello <Anna>, {{x}}"},
		{"empty language takes en", "", "a.both", "Hello <Anna>, {{x}}"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := c.t(tc.lang, tc.key, vars); got != tc.want {
				t.Errorf("t(%q, %q) = %q, want %q", tc.lang, tc.key, got, tc.want)
			}
		})
	}
}

func TestFill(t *testing.T) {
	for _, tc := range []struct {
		s    string
		vars map[string]string
		want string
	}{
		{"{{a}} und {{b}}", map[string]string{"a": "1", "b": "2"}, "1 und 2"},
		{"{{a}}", nil, "{{a}}"},
		{"{{ a }}", map[string]string{"a": "1"}, "{{ a }}"},
		// A value is not filled again.
		{"{{a}} {{b}}", map[string]string{"a": "{{b}}", "b": "2"}, "{{b}} 2"},
		{"{{a}}{{a}}", map[string]string{"a": "x"}, "xx"},
		{"{{}} {a}", map[string]string{"a": "x"}, "{{}} {a}"},
	} {
		if got := fill(tc.s, tc.vars); got != tc.want {
			t.Errorf("fill(%q) = %q, want %q", tc.s, got, tc.want)
		}
	}
}

func TestLookup(t *testing.T) {
	c := testCatalog(t)
	if s, ok := c.lookup("fr", "a.enOnly"); !ok || s != "only en" {
		t.Errorf("lookup a.enOnly = %q, %v", s, ok)
	}
	if s, ok := c.lookup("de", "a.missing"); ok || s != "" {
		t.Errorf("lookup a.missing = %q, %v", s, ok)
	}
}

func TestPlural(t *testing.T) {
	c := testCatalog(t)
	vars := map[string]string{"name": "Anna"}
	for _, tc := range []struct {
		name string
		lang string
		key  string
		n    int
		want string
	}{
		{"de 0", "de", "items", 0, "0 Dinge von Anna"},
		{"de 1", "de", "items", 1, "1 Ding"},
		{"de 2", "de", "items", 2, "2 Dinge von Anna"},
		{"en 0", "en", "items", 0, "0 items of Anna"},
		{"en 1", "en", "items", 1, "1 item"},
		{"en 2", "en", "items", 2, "2 items of Anna"},
		// pl has no texts: English text with English grammar.
		{"pl 1 takes en form", "pl", "items", 1, "1 item"},
		{"pl 5 takes en form", "pl", "items", 5, "5 items of Anna"},
		{"unknown language takes en form", "xx", "items", 1, "1 item"},
		// fr has its own texts: its own rule picks the form (0 is one in fr).
		{"fr 0 own form", "fr", "items", 0, "0 chose"},
		{"fr 1 own form", "fr", "items", 1, "1 chose"},
		{"fr 2 own form", "fr", "items", 2, "2 choses de Anna"},
		// de has things_other but no things_one: its own _other, not en's _one.
		{"missing form takes own other", "de", "things", 1, "1 Sachen"},
		{"fr without key takes en form", "fr", "things", 1, "1 thing"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := c.plural(tc.lang, tc.key, tc.n, vars); got != tc.want {
				t.Errorf("plural(%s, %s, %d) = %q, want %q", tc.lang, tc.key, tc.n, got, tc.want)
			}
		})
	}
	if vars["count"] != "" {
		t.Error("plural changed the vars of the caller")
	}
	if got := c.plural("de", "nothing", 1, nil); got != "nothing" {
		t.Errorf("unknown key = %q", got)
	}
}

func TestLoadRefusesBrokenFiles(t *testing.T) {
	for name, data := range map[string]string{
		"invalid":   `{"a": `,
		"number":    `{"a": 1}`,
		"array":     `{"a": {"b": ["x"]}}`,
		"no object": `"x"`,
	} {
		if _, err := load(fstest.MapFS{"locales/de.json": {Data: []byte(data)}}); err == nil {
			t.Errorf("%s: loaded", name)
		}
	}
}

func TestEmbeddedLocales(t *testing.T) {
	if got := slices.Sorted(maps.Keys(texts)); !slices.Equal(got, slices.Sorted(slices.Values(Codes))) {
		t.Fatalf("locale files %v, want one per code %v", got, Codes)
	}
	de, en := texts["de"], texts["en"]
	if len(de) == 0 || !slices.Equal(slices.Sorted(maps.Keys(de)), slices.Sorted(maps.Keys(en))) {
		t.Fatal("de.json and en.json must hold the same keys")
	}
	if got := T("fr", "mail.test.subject", nil); got != en["mail.test.subject"] {
		t.Errorf("fr falls back to %q", got)
	}
	if !Has("de", "mail.test.subject") || Has("fr", "mail.test.subject") {
		t.Error("Has uses a fallback")
	}
}
