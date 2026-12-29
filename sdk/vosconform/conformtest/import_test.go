package conformtest

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"vereinos.org/vereinos/sdk/vosauth"
	"vereinos.org/vereinos/sdk/vosauth/vosauthtest"
	"vereinos.org/vereinos/sdk/vosconform"
)

const dogManifest = `{"contract":3,"id":"ref","provides":{"rights":["ref.read","ref.keep"],"imports":[{
	"kind":"dogs","name":{"de":"Hunde","en":"Dogs"},"right":"ref.keep","unique":["chip"],
	"fields":[
		{"key":"chip","name":{"de":"Chip","en":"Chip"},"type":"text","required":true,"max_length":15},
		{"key":"name","name":{"de":"Name","en":"Name"},"type":"text"},
		{"key":"born","name":{"de":"Wurftag","en":"Born"},"type":"date"},
		{"key":"handler","name":{"de":"Führer","en":"Handler"},"type":"member","required":true}]}]}}`

// dogModule keeps the import contract in memory, unless broken names a
// fault.
type dogModule struct {
	*refModule
	broken string
	list   vosconform.ImportList
	mu     sync.Mutex
	dogs   []map[string]string
	saves  int
}

func (m *dogModule) find(chip string) int {
	return slices.IndexFunc(m.dogs, func(d map[string]string) bool { return d["chip"] == chip })
}

// examine is the shared part of check and save; the caller holds m.mu.
func (m *dogModule) examine(req *vosconform.ImportRequest) (vosconform.ImportCheckAnswer, []map[string]string) {
	a := vosconform.ImportCheckAnswer{Contract: vosconform.ImportCheck, Module: "ref", Kind: req.Kind, Existing: []int{}, Errors: []vosconform.ImportRowError{}}
	var rows []map[string]string
	seen := map[string]bool{}
	h := sha256.New()
	for _, row := range req.Rows {
		dog := map[string]string{}
		for i, c := range row.Cells {
			if c != nil {
				dog[req.Columns[i]] = *c
			}
		}
		fmt.Fprintf(h, "%d %q %v\n", row.Row, dog, m.find(dog["chip"]))
		text := ""
		switch {
		case dog["chip"] == "" || dog["handler"] == "":
			text = "A required cell is empty."
		case len(dog["chip"]) > 15:
			text = "At most 15 characters."
		case seen[dog["chip"]]:
			text = "This chip number is in an earlier row."
		}
		if text == "" && dog["born"] != "" {
			if _, err := time.Parse(time.DateOnly, dog["born"]); err != nil {
				text = "No date."
			}
		}
		seen[dog["chip"]] = true
		switch {
		case text != "":
			if m.broken == "names the member" {
				text = "Wrong: " + dog["handler"]
			}
			a.Failed++
			a.Errors = append(a.Errors, vosconform.ImportRowError{Row: row.Row, Message: map[string]string{"de": text, "en": text}})
			if m.broken == "saves invalid rows" {
				rows = append(rows, dog)
			}
		case m.find(dog["chip"]) >= 0:
			a.Existing = append(a.Existing, row.Row)
			rows = append(rows, dog)
		default:
			a.New++
			rows = append(rows, dog)
		}
	}
	if a.Failed == 0 {
		s := base64.RawURLEncoding.EncodeToString(h.Sum(nil))
		a.State = &s
	}
	return a, rows
}

func (m *dogModule) handle(save bool) http.HandlerFunc {
	return m.only("POST", func(w http.ResponseWriter, r *http.Request) {
		if _, _, ok := m.subject(w, r); !ok {
			return
		}
		if r.PathValue("kind") != "dogs" {
			m.write(w, http.StatusNotFound, map[string]string{"error": "not_found"})
			return
		}
		body, err := io.ReadAll(r.Body)
		var req *vosconform.ImportRequest
		if err == nil {
			req, err = vosconform.ValidateImportRequest(body, "dogs", save)
		}
		if err == nil {
			err = m.list.CheckColumns(req.Columns)
		}
		if err != nil {
			m.write(w, http.StatusBadRequest, map[string]string{"error": "invalid"})
			return
		}
		if !slices.Contains(req.Rights, m.list.Right) && m.broken != "ignores the right" {
			m.write(w, http.StatusForbidden, map[string]string{"error": "forbidden"})
			return
		}
		m.mu.Lock()
		defer m.mu.Unlock()
		a, rows := m.examine(req)
		if !save {
			if m.broken == "check saves" {
				m.dogs = append(m.dogs, rows...)
			}
			m.write(w, http.StatusOK, a)
			return
		}
		m.saves++
		out := vosconform.ImportSaveAnswer{Contract: vosconform.ImportSave, Module: "ref", Kind: "dogs", Status: vosconform.ImportChanged}
		if m.broken != "ignores the state" && m.broken != "saves invalid rows" && (a.State == nil || *a.State != req.State) {
			m.write(w, http.StatusOK, out)
			return
		}
		out.Status = vosconform.ImportSaved
		// The transaction: a copy that replaces the entries at the end.
		tx := slices.Clone(m.dogs)
		for i, dog := range rows {
			if m.broken == "saves half" && i >= 2 && i >= len(rows)/2 {
				break
			}
			time.Sleep(200 * time.Microsecond)
			if r.Context().Err() != nil {
				return
			}
			switch at := m.find(dog["chip"]); {
			case at < 0 || m.broken == "creates twice":
				tx = append(tx, dog)
				out.Created++
			case m.broken == "changes existing":
				tx[at] = dog
				out.Existing++
			default:
				out.Existing++
			}
			if m.broken == "no transaction" {
				m.dogs = slices.Clone(tx)
			}
		}
		if m.broken == "saves half" || m.broken == "saves invalid rows" {
			out.Created = len(req.Rows) - out.Existing
		}
		m.dogs = tx
		m.write(w, http.StatusOK, out)
	})
}

func newDogModule(t *testing.T, broken string) *dogModule {
	t.Helper()
	_, list, err := vosconform.ParseImportList([]byte(dogManifest), "dogs")
	if err != nil {
		t.Fatal(err)
	}
	return &dogModule{refModule: newRefModule(), broken: broken, list: list}
}

// serve starts m behind CallGuard and returns the calls of Import.
func (m *dogModule) serve(t *testing.T) (ImportCall, ImportOptions) {
	t.Helper()
	mux := http.NewServeMux()
	mux.Handle("/", m.handler())
	mux.HandleFunc("/vos/import/{kind}/check", m.handle(false))
	mux.HandleFunc("/vos/import/{kind}/save", m.handle(true))
	key := vosauthtest.NewKey(t, "k-1")
	keys, err := vosauth.ParseJWKS(vosauthtest.JWKS(key))
	if err != nil {
		t.Fatal(err)
	}
	h := vosauth.CallGuard{Keys: keys, Issuer: refIssuer, ModuleID: "ref"}.Wrap(mux)
	if m.broken == "ignores the claim" {
		// It checks method and path of the token, but not its body.
		h = claimsOnly(mux, key.Kid, time.Now)
	}
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	send := func(ctx context.Context, method, target, token string, body []byte) *http.Response {
		r, err := http.NewRequestWithContext(ctx, method, srv.URL+target, bytes.NewReader(body))
		if err != nil {
			t.Error(err)
			return nil
		}
		r.Header.Set("Authorization", "Bearer "+token)
		resp, err := srv.Client().Do(r)
		if err != nil {
			return nil
		}
		return resp
	}
	token := func(method, target string, body []byte) string {
		if body == nil {
			return key.CallToken(t, refIssuer, "ref", method, target, time.Now())
		}
		return key.CallTokenBody(t, refIssuer, "ref", method, target, body, time.Now())
	}
	n := 0
	call := func(ctx context.Context, method, target string, body []byte) *http.Response {
		return send(ctx, method, target, token(method, target, body), body)
	}
	return call, ImportOptions{
		Manifest: []byte(dogManifest), Kind: "dogs", Subject: "pairwise-ada", Rights: []string{"ref.read", "ref.keep"},
		NewRow: func() map[string]string {
			n++
			return map[string]string{"chip": fmt.Sprint(276000 + n), "name": fmt.Sprintf("Hund %d", n), "handler": fmt.Sprintf("pseudo-%d", n)}
		},
		InvalidRow: map[string]string{"chip": "1", "born": "28.12.2026", "handler": "pseudo-invalid"},
		Count: func() int {
			m.mu.Lock()
			defer m.mu.Unlock()
			return len(m.dogs)
		},
		Stored: func(row map[string]string) string {
			m.mu.Lock()
			defer m.mu.Unlock()
			i := m.find(row["chip"])
			if i < 0 {
				return ""
			}
			b, _ := json.Marshal(m.dogs[i])
			return string(b)
		},
		Raw: func(method, target string, signed, sent []byte) *http.Response {
			return send(context.Background(), method, target, token(method, target, signed), sent)
		},
	}
}

// A module that keeps the contract passes.
func TestImport(t *testing.T) {
	m := newDogModule(t, "")
	call, opts := m.serve(t)
	Import(t, call, opts)
	if len(m.dogs) == 0 || m.saves < 10 {
		t.Fatalf("%d dogs after %d saves", len(m.dogs), m.saves)
	}
	chips := map[string]int{}
	for _, d := range m.dogs {
		chips[d["chip"]]++
	}
	if len(chips) != len(m.dogs) {
		t.Fatalf("%d dogs with %d chips", len(m.dogs), len(slices.Collect(maps.Keys(chips))))
	}
}

// A module with one fault fails, for that fault.
func TestImportFindsFaults(t *testing.T) {
	for broken, want := range map[string]string{
		"check saves":        "check of new rows: the list has",
		"saves half":         "save of new rows: the list has",
		"no transaction":     "want all or none",
		"creates twice":      "save of an existing and a new row",
		"ignores the state":  "want changed",
		"saves invalid rows": "with an invalid row",
		"ignores the right":  "without the right of the list: status 200, want 403",
		"ignores the claim":  "without vos_body_sha256: status 200",
		"changes existing":   "the existing entry was changed",
		"names the member":   "names the subject or the pseudonym",
	} {
		t.Run(broken, func(t *testing.T) {
			call, opts := newDogModule(t, broken).serve(t)
			var r recorder
			importList(&r, call, opts)
			if !strings.Contains(strings.Join(r.errs, "\n"), want) {
				t.Fatalf("failures %q, want one with %q", r.errs, want)
			}
		})
	}
}

// Wrong options are named before any call.
func TestImportOptions(t *testing.T) {
	for name, change := range map[string]func(*ImportOptions){
		"Stored":       func(o *ImportOptions) { o.Stored = nil },
		"provides":     func(o *ImportOptions) { o.Kind = "cats" },
		"Rights lack":  func(o *ImportOptions) { o.Rights = []string{"ref.read"} },
		"are required": func(o *ImportOptions) { o.Raw = nil },
	} {
		m := newDogModule(t, "")
		_, opts := m.serve(t)
		change(&opts)
		var r recorder
		importList(&r, func(context.Context, string, string, []byte) *http.Response {
			t.Error("called")
			return nil
		}, opts)
		if len(r.errs) != 1 || !strings.Contains(r.errs[0], name) {
			t.Errorf("%s: %q", name, r.errs)
		}
	}
}
