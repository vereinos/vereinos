package hilfe

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"net/http"
	"path"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/text"
)

// checkTranslations checks every folder of fsys against the template en/:
// the folder is a known language, every page also exists in en/, the "##"
// IDs match en in set and order, there is no raw HTML and no image, and
// every link target also appears in the en page. Translations are foreign
// content (Codeberg Translate); goldmark drops raw HTML anyway, the check
// only fails early. It returns "<file>: <reason>" per problem, sorted.
func checkTranslations(fsys fs.FS) []string {
	var bad []string
	entries, err := fs.ReadDir(fsys, ".")
	if err != nil {
		return []string{fmt.Sprintf(".: %v", err)}
	}
	for _, e := range entries {
		if !e.IsDir() || e.Name() == "en" {
			continue
		}
		lang := e.Name()
		if !slices.Contains(Languages, lang) {
			bad = append(bad, lang+"/: unknown language folder")
			continue
		}
		files, err := fs.Glob(fsys, lang+"/*.md")
		if err != nil {
			bad = append(bad, fmt.Sprintf("%s/: %v", lang, err))
			continue
		}
		for _, f := range files {
			bad = append(bad, checkTranslation(fsys, f)...)
		}
	}
	slices.Sort(bad)
	return bad
}

func checkTranslation(fsys fs.FS, f string) []string {
	tmpl := "en/" + path.Base(f)
	enSrc, err := fs.ReadFile(fsys, tmpl)
	if err != nil {
		return []string{fmt.Sprintf("%s: no %s", f, tmpl)}
	}
	src, err := fs.ReadFile(fsys, f)
	if err != nil {
		return []string{fmt.Sprintf("%s: %v", f, err)}
	}
	en, tr := render(enSrc), render(src)
	var bad []string
	if got, want := sectionIDs(tr), sectionIDs(en); !slices.Equal(got, want) {
		bad = append(bad, fmt.Sprintf("%s: sections %v, %s has %v", f, got, tmpl, want))
	}
	targets := map[string]bool{}
	walkLinks(en, func(dest string) { targets[dest] = true })
	_ = ast.Walk(tr.doc, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		switch n := n.(type) {
		case *ast.HTMLBlock, *ast.RawHTML:
			bad = append(bad, fmt.Sprintf("%s: raw HTML", f))
		case *ast.Image:
			bad = append(bad, fmt.Sprintf("%s: image %q", f, n.Destination))
		}
		return ast.WalkContinue, nil
	})
	// render drops these; parse again to see them.
	_ = ast.Walk(md.Parser().Parse(text.NewReader(src)), func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if h, ok := n.(*ast.Heading); ok && entering {
			for _, a := range h.Attributes() {
				if string(a.Name) != "id" {
					bad = append(bad, fmt.Sprintf("%s: heading attribute %q", f, a.Name))
				}
			}
		}
		return ast.WalkContinue, nil
	})
	walkLinks(tr, func(dest string) {
		if !targets[dest] {
			bad = append(bad, fmt.Sprintf("%s: link target %q not in %s", f, dest, tmpl))
		}
	})
	return bad
}

// sectionIDs are the IDs of the "##" headings in order; "" for one without.
func sectionIDs(r rendered) []string {
	var out []string
	_ = ast.Walk(r.doc, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if h, ok := n.(*ast.Heading); ok && entering && h.Level == 2 {
			id := ""
			if v, ok := h.AttributeString("id"); ok {
				if b, ok := v.([]byte); ok {
					id = string(b)
				}
			}
			out = append(out, id)
		}
		return ast.WalkContinue, nil
	})
	return out
}

// walkLinks calls fn with the target of every link and autolink.
func walkLinks(r rendered, fn func(dest string)) {
	_ = ast.Walk(r.doc, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		switch n := n.(type) {
		case *ast.Link:
			fn(string(n.Destination))
		case *ast.AutoLink:
			fn(string(n.URL(r.source)))
		}
		return ast.WalkContinue, nil
	})
}

// Every folder but en, de included: the German source keeps to the same rules.
func TestTranslationsOfTheRepository(t *testing.T) {
	for _, b := range checkTranslations(content) {
		t.Error(b)
	}
}

const enDomain = "# Domain\n\nIntro, see [config](/hilfe/konfiguration#public-url) and [docs](https://example.org/a).\n\n## DNS {#dns}\n\nText.\n\n## Waiting {#warten}\n\nText.\n"

func TestCheckTranslations(t *testing.T) {
	good := "# Domaine\n\nVoir [config](/hilfe/konfiguration#public-url).\n\n## DNS {#dns}\n\nTexte [docs](https://example.org/a).\n\n## Attendre {#warten}\n"
	for _, tc := range []struct {
		name, file, src string
		want            []string
	}{
		{"good", "fr/domain.md", good, nil},
		{"changed id", "fr/domain.md", strings.Replace(good, "{#warten}", "{#attendre}", 1),
			[]string{`fr/domain.md: sections [dns attendre], en/domain.md has [dns warten]`}},
		{"other order", "fr/domain.md", "# D\n\n## A {#warten}\n\n## B {#dns}\n",
			[]string{`fr/domain.md: sections [warten dns], en/domain.md has [dns warten]`}},
		{"id left out", "fr/domain.md", "# D\n\n## A\n\n## B {#warten}\n",
			[]string{`fr/domain.md: sections [ warten], en/domain.md has [dns warten]`}},
		{"raw html block", "fr/domain.md", good + "\n<div onclick=\"x()\">x</div>\n", []string{"fr/domain.md: raw HTML"}},
		{"raw html inline", "fr/domain.md", strings.Replace(good, "Texte", "Texte <b>gras</b>", 1),
			[]string{"fr/domain.md: raw HTML", "fr/domain.md: raw HTML"}},
		{"image", "fr/domain.md", good + "\n![x](https://example.org/a)\n", []string{`fr/domain.md: image "https://example.org/a"`}},
		{"foreign link", "fr/domain.md", good + "\n[ici](https://evil.example/)\n",
			[]string{`fr/domain.md: link target "https://evil.example/" not in en/domain.md`}},
		{"autolink", "fr/domain.md", good + "\n<https://evil.example/>\n",
			[]string{`fr/domain.md: link target "https://evil.example/" not in en/domain.md`}},
		{"heading class", "fr/domain.md", strings.Replace(good, "{#dns}", "{#dns .fixed .inset-0}", 1),
			[]string{`fr/domain.md: heading attribute "class"`}},
		{"heading style", "fr/domain.md", strings.Replace(good, "{#dns}", `{#dns style="position:fixed"}`, 1),
			[]string{`fr/domain.md: heading attribute "style"`}},
		{"heading hidden", "fr/domain.md", strings.Replace(good, "{#warten}", "{#warten hidden=true}", 1),
			[]string{`fr/domain.md: heading attribute "hidden"`}},
		{"heading contenteditable", "fr/domain.md", good + "\n### Plus {contenteditable=true}\n",
			[]string{`fr/domain.md: heading attribute "contenteditable"`}},
		{"unknown folder", "xx/domain.md", good, []string{"xx/: unknown language folder"}},
		{"region folder", "fr-FR/domain.md", good, []string{"fr-FR/: unknown language folder"}},
		{"no template", "fr/gibtsnicht.md", good, []string{"fr/gibtsnicht.md: no en/gibtsnicht.md"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fsys := fstest.MapFS{"en/domain.md": {Data: []byte(enDomain)}, tc.file: {Data: []byte(tc.src)}}
			if got := checkTranslations(fsys); !slices.Equal(got, tc.want) {
				t.Errorf("got  %q\nwant %q", got, tc.want)
			}
		})
	}
}

func TestFallback(t *testing.T) {
	fsys := fstest.MapFS{
		"de/domain.md":  {Data: []byte("# Domain und Zertifikate\n\n## DNS {#dns}\n")},
		"en/domain.md":  {Data: []byte(enDomain)},
		"de/backup.md":  {Data: []byte("# Sicherung\n")},
		"en/backup.md":  {Data: []byte("# Backups\n")},
		"de/nur-de.md":  {Data: []byte("# Nur Deutsch\n")},
		"sv/backup.md":  {Data: []byte("# Säkerhetskopior\n")},
		"xx/domain.md":  {Data: []byte("# Fremd\n")},
		"zh-Hans/ki.md": {Data: []byte("# 人工智能\n")},
	}
	lib, err := newLibrary(fsys)
	if err != nil {
		t.Fatal(err)
	}
	h := handler(lib)
	page := func(target string) Page {
		t.Helper()
		w := get(t, h, http.MethodGet, target)
		if w.Code != http.StatusOK {
			t.Fatalf("%s: status %d: %s", target, w.Code, w.Body)
		}
		var p Page
		if err := json.Unmarshal(w.Body.Bytes(), &p); err != nil {
			t.Fatal(err)
		}
		return p
	}
	for _, tc := range []struct{ target, lang, title string }{
		{Prefix + "/domain?lang=fr", "en", "Domain"},
		{Prefix + "/backup?lang=sv", "sv", "Säkerhetskopior"},
		{Prefix + "/domain?lang=sv", "en", "Domain"},
		{Prefix + "/nur-de?lang=fr", "de", "Nur Deutsch"},
		{Prefix + "/nur-de?lang=en", "de", "Nur Deutsch"},
		{Prefix + "/domain?lang=de", "de", "Domain und Zertifikate"},
		{Prefix + "/domain", "de", "Domain und Zertifikate"},
		{Prefix + "/ki?lang=zh-Hans", "zh-Hans", "人工智能"},
	} {
		if p := page(tc.target); p.Lang != tc.lang || p.Title != tc.title {
			t.Errorf("%s: lang %q title %q, want %q %q", tc.target, p.Lang, p.Title, tc.lang, tc.title)
		}
	}
	if w := get(t, h, http.MethodGet, Prefix+"/domain?lang=xx"); w.Code != http.StatusBadRequest || !strings.Contains(w.Body.String(), "invalid_lang") {
		t.Errorf("lang=xx: %d %s", w.Code, w.Body)
	}
	// A folder that is not a language is not loaded.
	if _, ok := lib["xx"]; ok {
		t.Error("folder xx was loaded")
	}

	var list struct{ Pages []Summary }
	w := get(t, h, http.MethodGet, Prefix+"?lang=sv")
	if err := json.Unmarshal(w.Body.Bytes(), &list); err != nil {
		t.Fatal(err)
	}
	want := []Summary{{"backup", "Säkerhetskopior"}, {"domain", "Domain"}, {"nur-de", "Nur Deutsch"}}
	if !slices.Equal(list.Pages, want) {
		t.Errorf("list sv = %v, want %v", list.Pages, want)
	}
}

// With a real translation in the test FS the page comes in that language.
func TestFallbackWithTranslation(t *testing.T) {
	fsys := fstest.MapFS{
		"de/domain.md": {Data: []byte("# Domain und Zertifikate\n")},
		"en/domain.md": {Data: []byte(enDomain)},
		"fr/domain.md": {Data: []byte("# Domaine et certificats\n\n## DNS {#dns}\n\n## Attendre {#warten}\n")},
	}
	lib, err := newLibrary(fsys)
	if err != nil {
		t.Fatal(err)
	}
	w := get(t, handler(lib), http.MethodGet, Prefix+"/domain?lang=fr")
	var p Page
	if err := json.Unmarshal(w.Body.Bytes(), &p); err != nil || p.Lang != "fr" || p.Title != "Domaine et certificats" || len(p.Headings) != 2 {
		t.Errorf("fr: %v %+v", err, p)
	}
}

// A language without domain.md gets the embedded English page.
func TestEmbeddedFallsBackToEnglish(t *testing.T) {
	// The first language without a translation of domain.md, so the test
	// keeps working as translations arrive.
	i := slices.IndexFunc(Languages, func(l string) bool {
		_, ok := embedded()[l]["domain"]
		return !ok
	})
	if i < 0 {
		return // translated everywhere; TestFallback covers the fallback
	}
	lang := Languages[i]
	w := get(t, Handler(), http.MethodGet, Prefix+"/domain?lang="+lang)
	var p Page
	if err := json.Unmarshal(w.Body.Bytes(), &p); err != nil || w.Code != http.StatusOK || p.Lang != "en" || p.Title != "Domain and certificates" {
		t.Errorf("%s: %d %v %+v", lang, w.Code, err, p)
	}
}
