// Package hilfe holds the built-in help pages (de/*.md, en/*.md) and serves
// them as HTML under /api/v1/hilfe. The package lives next to the content
// because go:embed only reaches its own directory.
//
// The pages are rendered once with goldmark: heading attributes
// ({#id}) on, raw HTML off (no html.WithUnsafe), no extensions. Every
// "##" heading carries a fixed ID that is the same in all languages, so
// the UI links to a section independent of the language.
package hilfe

import (
	"bytes"
	"embed"
	"encoding/json"
	"fmt"
	"io/fs"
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

// Languages are the languages every page exists in; the first is the default.
var Languages = []string{"de", "en"}

//go:embed de/*.md en/*.md
var content embed.FS

// Heading is a "##" section of a page.
type Heading struct {
	ID    string `json:"id"`
	Title string `json:"title"`
}

// Page is one rendered help page. HTML holds the body without the title.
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

var (
	loadOnce sync.Once
	pages    map[string]map[string]Page // lang → id → page
)

func load() {
	pages = make(map[string]map[string]Page, len(Languages))
	for _, lang := range Languages {
		pages[lang] = map[string]Page{}
		files, err := fs.Glob(content, lang+"/*.md")
		if err != nil {
			panic(fmt.Sprintf("hilfe: %v", err)) // the pattern is constant
		}
		for _, f := range files {
			src, err := content.ReadFile(f)
			if err != nil {
				panic(fmt.Sprintf("hilfe: read embedded %s: %v", f, err))
			}
			id := strings.TrimSuffix(path.Base(f), ".md")
			r := render(src)
			pages[lang][id] = Page{ID: id, Lang: lang, Title: r.title, HTML: r.html, Headings: r.headings}
		}
	}
}

// Get returns the page id in lang. (The spec calls it Page; Go does not
// allow a function and a type of the same name in one package.)
func Get(lang, id string) (Page, bool) {
	loadOnce.Do(load)
	p, ok := pages[lang][id]
	return p, ok
}

// List returns the pages in lang, sorted by ID; nil for an unknown language.
func List(lang string) []Summary {
	loadOnce.Do(load)
	byID, ok := pages[lang]
	if !ok {
		return nil
	}
	out := make([]Summary, 0, len(byID))
	for _, p := range byID {
		out = append(out, Summary{ID: p.ID, Title: p.Title})
	}
	slices.SortFunc(out, func(a, b Summary) int { return strings.Compare(a.ID, b.ID) })
	return out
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
	var buf bytes.Buffer
	if err := md.Renderer().Render(&buf, src, doc); err != nil {
		// Rendering into a bytes.Buffer does not fail.
		panic(fmt.Sprintf("hilfe: render: %v", err))
	}
	r.html = buf.String()
	return r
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
	return http.HandlerFunc(serve)
}

func serve(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		writeError(w, http.StatusMethodNotAllowed, "method_not_allowed")
		return
	}
	lang := r.URL.Query().Get("lang")
	if lang == "" {
		lang = Languages[0]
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
		}{List(lang)})
		return
	}
	id := strings.TrimPrefix(rest, "/")
	if !validID.MatchString(id) {
		writeError(w, http.StatusNotFound, "not_found")
		return
	}
	p, ok := Get(lang, id)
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
