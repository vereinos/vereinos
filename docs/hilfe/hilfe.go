// Package hilfe holds the built-in help pages (<lang>/*.md) and serves
// them as HTML under /api/v1/hilfe. The package lives next to the content
// because go:embed only reaches its own directory.
//
// de/ and en/ are the sources; other languages come from Codeberg
// Translate with en/ as the template (CONTRIBUTING.md). A page missing in a
// language falls back to English, then German, page by page.
//
// The pages are rendered once with goldmark: heading attributes
// ({#id}; every attribute but id is dropped) on, raw HTML off (no html.WithUnsafe), no extensions. Every
// "##" heading carries a fixed ID that is the same in all languages, so
// the UI links to a section independent of the language.
package hilfe

import (
	"bytes"
	"embed"
	"encoding/json"
	"fmt"
	"io/fs"
	"maps"
	"net/http"
	"path"
	"regexp"
	"slices"
	"strings"
	"sync"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/text"
	"github.com/yuin/goldmark/util"
)

// Prefix is where Handler is mounted.
const Prefix = "/api/v1/hilfe"

// Languages are the languages a page may be asked for, in the order of
// i18n.Codes (this package may not import core/internal; a test in
// core/cmd/vos-core compares the lists). Without lang the handler uses de.
var Languages = []string{
	"bg", "cs", "da", "de", "el", "en", "es", "et", "fi", "fr", "ga", "hr", "hu",
	"it", "lt", "lv", "mt", "nl", "pl", "pt", "ro", "sk", "sl", "sv", "zh-Hans",
}

// defaultLang is the language without ?lang=.
const defaultLang = "de"

// fallback is tried in this order when a page is missing in the asked
// language. Both are sources: every page exists in them.
var fallback = []string{"en", "de"}

//go:embed */*.md
var content embed.FS

// Heading is a "##" section of a page.
type Heading struct {
	ID    string `json:"id"`
	Title string `json:"title"`
}

// Page is one rendered help page. HTML holds the body without the title;
// Lang is the language actually delivered.
type Page struct {
	ID       string    `json:"id"`
	Lang     string    `json:"lang"`
	Title    string    `json:"title"`
	HTML     string    `json:"html"`
	Headings []Heading `json:"headings"`
}

// Summary names a page in the list.
type Summary struct {
	ID    string `json:"id"`
	Title string `json:"title"`
}

var validID = regexp.MustCompile(`^[a-z0-9-]+$`)

// library holds the rendered pages: lang → id → page.
type library map[string]map[string]Page

// newLibrary renders every <lang>/<id>.md in fsys. Folders that are not
// in Languages are left out.
func newLibrary(fsys fs.FS) (library, error) {
	files, err := fs.Glob(fsys, "*/*.md")
	if err != nil {
		return nil, fmt.Errorf("hilfe: %w", err)
	}
	lib := library{}
	for _, f := range files {
		lang := path.Dir(f)
		if !slices.Contains(Languages, lang) {
			continue
		}
		src, err := fs.ReadFile(fsys, f)
		if err != nil {
			return nil, fmt.Errorf("hilfe: read %s: %w", f, err)
		}
		id := strings.TrimSuffix(path.Base(f), ".md")
		if lib[lang] == nil {
			lib[lang] = map[string]Page{}
		}
		r := render(src)
		lib[lang][id] = Page{ID: id, Lang: lang, Title: r.title, HTML: r.html, Headings: r.headings}
	}
	return lib, nil
}

// chain is lang followed by the fallback languages.
func chain(lang string) []string {
	out := []string{lang}
	for _, f := range fallback {
		if f != lang {
			out = append(out, f)
		}
	}
	return out
}

// get returns page id in lang or its fallback; false for an unknown language.
func (l library) get(lang, id string) (Page, bool) {
	if !slices.Contains(Languages, lang) {
		return Page{}, false
	}
	for _, c := range chain(lang) {
		if p, ok := l[c][id]; ok {
			return p, true
		}
	}
	return Page{}, false
}

// list returns every page in lang or its fallback, sorted by ID; nil for
// an unknown language.
func (l library) list(lang string) []Summary {
	if !slices.Contains(Languages, lang) {
		return nil
	}
	seen := map[string]bool{}
	for _, c := range chain(lang) {
		for id := range l[c] {
			seen[id] = true
		}
	}
	ids := slices.Sorted(maps.Keys(seen))
	out := make([]Summary, 0, len(ids))
	for _, id := range ids {
		p, _ := l.get(lang, id)
		out = append(out, Summary{ID: p.ID, Title: p.Title})
	}
	return out
}

var embedded = sync.OnceValue(func() library {
	lib, err := newLibrary(content)
	if err != nil {
		panic(err) // the content is embedded; a test reads all of it
	}
	return lib
})

// Get returns the page id in lang, or in English or German when lang has
// no such page. Page.Lang names the language delivered. (The spec calls
// it Page; Go does not allow a function and a type of the same name in
// one package.)
func Get(lang, id string) (Page, bool) {
	return embedded().get(lang, id)
}

// List returns the pages in lang, each falling back like Get, sorted by
// ID; nil for an unknown language.
func List(lang string) []Summary {
	return embedded().list(lang)
}

type rendered struct {
	title    string
	html     string
	headings []Heading
	doc      ast.Node
	source   []byte
}

var md = goldmark.New(
	goldmark.WithParserOptions(
		parser.WithAttribute(),
		parser.WithASTTransformers(util.Prioritized(externalLinks{}, 100)),
	),
)

// render turns Markdown into HTML. The first "#" heading becomes the title
// and is left out of the HTML (the page shows it itself); "##" headings
// with an ID become the headings.
func render(src []byte) rendered {
	doc := md.Parser().Parse(text.NewReader(src))
	r := rendered{doc: doc, source: src, headings: []Heading{}}
	for n := doc.FirstChild(); n != nil; {
		next := n.NextSibling()
		if h, ok := n.(*ast.Heading); ok {
			switch {
			case h.Level == 1 && r.title == "":
				r.title = plainText(h, src)
				doc.RemoveChild(doc, h)
			case h.Level == 2:
				if id, ok := h.AttributeString("id"); ok {
					if b, ok := id.([]byte); ok {
						r.headings = append(r.headings, Heading{ID: string(b), Title: plainText(h, src)})
					}
				}
			}
		}
		n = next
	}
	_ = ast.Walk(doc, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if h, ok := n.(*ast.Heading); ok && entering {
			keepOnlyID(h)
		}
		return ast.WalkContinue, nil
	})
	var buf bytes.Buffer
	if err := md.Renderer().Render(&buf, src, doc); err != nil {
		// Rendering into a bytes.Buffer does not fail.
		panic(fmt.Sprintf("hilfe: render: %v", err))
	}
	r.html = buf.String()
	return r
}

// keepOnlyID drops every heading attribute but id. Translations are
// foreign content: class, hidden or contenteditable could cover or hide
// parts of the help page. The test of the translations rejects them too.
func keepOnlyID(h *ast.Heading) {
	id, ok := h.AttributeString("id")
	h.RemoveAttributes()
	if ok {
		h.SetAttributeString("id", id)
	}
}

// plainText is the text of n without markup.
func plainText(n ast.Node, src []byte) string {
	var b strings.Builder
	_ = ast.Walk(n, func(c ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		switch t := c.(type) {
		case *ast.Text:
			b.Write(t.Segment.Value(src))
			if t.SoftLineBreak() || t.HardLineBreak() {
				b.WriteByte(' ')
			}
		case *ast.String:
			b.Write(t.Value)
		}
		return ast.WalkContinue, nil
	})
	return strings.TrimSpace(b.String())
}

// externalLinks opens https links in a new tab without handing over the
// opener or the referrer.
type externalLinks struct{}

func (externalLinks) Transform(doc *ast.Document, _ text.Reader, _ parser.Context) {
	_ = ast.Walk(doc, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		if l, ok := n.(*ast.Link); ok && bytes.HasPrefix(l.Destination, []byte("https://")) {
			n.SetAttributeString("target", []byte("_blank"))
			n.SetAttributeString("rel", []byte("noopener noreferrer"))
		}
		return ast.WalkContinue, nil
	})
}

// Handler serves GET /api/v1/hilfe?lang= (the list) and
// GET /api/v1/hilfe/{id}?lang= (one page). It needs no sign-in: the pages
// are general, public and the same for every instance and request.
func Handler() http.Handler {
	return handler(embedded())
}

func handler(lib library) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { serve(lib, w, r) })
}

func serve(lib library, w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		writeError(w, http.StatusMethodNotAllowed, "method_not_allowed")
		return
	}
	lang := r.URL.Query().Get("lang")
	if lang == "" {
		lang = defaultLang
	}
	if !slices.Contains(Languages, lang) {
		writeError(w, http.StatusBadRequest, "invalid_lang")
		return
	}
	rest, ok := strings.CutPrefix(r.URL.Path, Prefix)
	if !ok {
		writeError(w, http.StatusNotFound, "not_found")
		return
	}
	if rest == "" || rest == "/" {
		writeJSON(w, http.StatusOK, struct {
			Pages []Summary `json:"pages"`
		}{lib.list(lang)})
		return
	}
	id := strings.TrimPrefix(rest, "/")
	if !validID.MatchString(id) {
		writeError(w, http.StatusNotFound, "not_found")
		return
	}
	p, ok := lib.get(lang, id)
	if !ok {
		writeError(w, http.StatusNotFound, "not_found")
		return
	}
	writeJSON(w, http.StatusOK, p)
}

func writeError(w http.ResponseWriter, status int, code string) {
	writeJSON(w, status, struct {
		Error string `json:"error"`
	}{code})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-cache")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
