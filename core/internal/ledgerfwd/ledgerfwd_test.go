package ledgerfwd

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/vereinos/vereinos/core/internal/audit"
	"github.com/vereinos/vereinos/core/internal/manifest"
	"github.com/vereinos/vereinos/core/internal/modcall"
	"github.com/vereinos/vereinos/core/internal/oidc"
	"github.com/vereinos/vereinos/sdk/vosauth"
	"github.com/vereinos/vereinos/sdk/vosauth/vosauthtest"
	"github.com/vereinos/vereinos/sdk/vosconform"
)

const (
	issuer = "https://verein.example"
	secret = "s3cret"
	// marker is in the text of every entry of the fake source; it must
	// never reach a log or an error answer.
	marker = "Geheimtext"
)

// fakeClients knows finanzen with core.ledger.read and kasse without it,
// both with secret.
type fakeClients struct{}

func (fakeClients) VerifyClient(_ context.Context, id, s string) (oidc.Client, error) {
	perms := map[string][]string{"finanzen": {manifest.LedgerRead}, "kasse": {manifest.RolesRead}}
	p, ok := perms[id]
	if !ok || s != secret {
		return oidc.Client{}, fmt.Errorf("verify: %w", oidc.ErrInvalidClient)
	}
	return oidc.Client{ID: id, Manifest: &manifest.Manifest{ID: id, Permissions: p}}, nil
}

func (fakeClients) Subject(clientID, accountID string) string { return clientID + ":" + accountID }

type fakeAudit struct {
	mu      sync.Mutex
	entries []audit.Entry
	err     error
}

func (a *fakeAudit) Append(_ context.Context, e audit.Entry) (int64, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.err != nil {
		return 0, a.err
	}
	a.entries = append(a.entries, e)
	return int64(len(a.entries)), nil
}

func (a *fakeAudit) all() []audit.Entry {
	a.mu.Lock()
	defer a.mu.Unlock()
	return slices.Clone(a.entries)
}

// signer issues call tokens with a test key, as oidc.CallSigner does with
// the key of the core.
type signer struct {
	t   *testing.T
	key vosauthtest.Key
}

func (s signer) CallToken(module, method, target string) (string, error) {
	return s.key.CallToken(s.t, issuer, module, method, target, time.Now()), nil
}

// countingCaller counts the calls of modules.
type countingCaller struct {
	next  Caller
	calls atomic.Int32
}

func (c *countingCaller) Do(ctx context.Context, req modcall.Request) (*modcall.Response, error) {
	c.calls.Add(1)
	return c.next.Do(ctx, req)
}

// source is the fake module beitraege behind vosauth.CallGuard: it
// answers with answer and records what it saw.
type source struct {
	mu     sync.Mutex
	seen   []string
	tokens []string
	answer func(w http.ResponseWriter, r *http.Request)
}

func (s *source) record(r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.seen = append(s.seen, r.Method+" "+r.RequestURI)
	s.tokens = append(s.tokens, strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer "))
}

func (s *source) requests() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.seen)
}

// feedBody is a valid page of the feed of module with n entries above
// after and head after+n.
func feedBody(module string, after, n int) []byte {
	var entries []string
	for i := 1; i <= n; i++ {
		entries = append(entries, fmt.Sprintf(`{"seq":%d,"id":"00000000-0000-4000-8000-%012d","rev":1,"kind":"fees.collection","date":"2026-03-02","direction":"IN","amount_cents":4000,"account_hint":"BANK","text":"%s %d","count":1}`,
			after+i, after+i, marker, i))
	}
	return []byte(fmt.Sprintf(`{"contract":"vos-ledger.v1","module":%q,"epoch":"Zq3vX9kLm2Np8RtY","head":%d,"entries":[%s]}`+"\n", module, after+n, strings.Join(entries, ",")))
}

func idsBody(module string, year, after, n int) []byte {
	var ids []string
	for i := 1; i <= n; i++ {
		ids = append(ids, fmt.Sprintf(`{"seq":%d,"id":"00000000-0000-4000-8000-%012d","rev":1}`, after+i, after+i))
	}
	return []byte(fmt.Sprintf(`{"contract":"vos-ledger-ids.v1","module":%q,"epoch":"Zq3vX9kLm2Np8RtY","year":%d,"ids":[%s]}`, module, year, strings.Join(ids, ",")))
}

type fixture struct {
	h      http.Handler
	src    *source
	caller *countingCaller
	audit  *fakeAudit
	logs   *bytes.Buffer
}

func newFixture(t *testing.T, tune func(*Options)) *fixture {
	t.Helper()
	key := vosauthtest.NewKey(t, "k-1")
	keys, err := vosauth.ParseJWKS(vosauthtest.JWKS(key))
	if err != nil {
		t.Fatal(err)
	}
	src := &source{answer: func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(feedBody("beitraege", 5, 3))
	}}
	srv := httptest.NewServer(vosauth.CallGuard{Keys: keys, Issuer: issuer, ModuleID: "beitraege"}.Wrap(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		src.record(r)
		src.answer(w, r)
	})))
	t.Cleanup(srv.Close)
	yes, no := true, false
	kinds := manifest.Ledger{Kinds: []manifest.LedgerKind{
		{Kind: "fees.collection", Name: map[string]string{"de": "Beitragseinzug", "en": "Fee collection"}, Personal: &no},
		{Kind: "fees.return", Name: map[string]string{"de": "Rücklastschrift", "en": "Returned debit"}, Personal: &yes},
	}}
	f := &fixture{src: src, caller: &countingCaller{next: modcall.New(signer{t, key}, modcall.Options{})}, audit: &fakeAudit{}, logs: &bytes.Buffer{}}
	opts := Options{
		Clients: fakeClients{},
		Sources: func(context.Context) ([]Source, error) {
			return []Source{
				{ID: "spenden", Name: map[string]string{"en": "Donations"}, Ledger: kinds},
				{ID: "beitraege", Name: map[string]string{"de": "Beiträge", "en": "Fees"}, Ledger: kinds, Upstream: srv.URL},
				{ID: "imkerei", Name: map[string]string{"de": "Imkerei", "en": "Beekeeping"}, Ledger: kinds, Upstream: srv.URL},
			}, nil
		},
		Disturbed: func(id string) bool { return id == "imkerei" },
		Caller:    f.caller,
		Audit:     f.audit,
		Logger:    slog.New(slog.NewTextHandler(f.logs, &slog.HandlerOptions{Level: slog.LevelDebug})),
	}
	if tune != nil {
		tune(&opts)
	}
	h, err := New(opts)
	if err != nil {
		t.Fatal(err)
	}
	f.h = h
	return f
}

// get sends GET target as module over the back channel.
func (f *fixture) get(target, module string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(http.MethodGet, target, nil)
	r = r.WithContext(oidc.WithModule(r.Context(), module))
	r.SetBasicAuth(module, secret)
	w := httptest.NewRecorder()
	f.h.ServeHTTP(w, r)
	return w
}

func wantError(t *testing.T, w *httptest.ResponseRecorder, status int, code string) {
	t.Helper()
	if w.Code != status || w.Body.String() != `{"error":"`+code+`"}`+"\n" {
		t.Fatalf("answer %d %s, want %d %s", w.Code, w.Body, status, code)
	}
}

func TestNew(t *testing.T) {
	if _, err := New(Options{}); err == nil {
		t.Fatal("New without options")
	}
}

// The list of sources: back channel and permission first, then every
// module with provides.ledger sorted by ID, reachable only when active
// and not disturbed, without a call of any module.
func TestSources(t *testing.T) {
	f := newFixture(t, nil)
	r := httptest.NewRequest(http.MethodGet, Path, nil)
	r.SetBasicAuth("finanzen", secret)
	w := httptest.NewRecorder()
	f.h.ServeHTTP(w, r)
	wantError(t, w, http.StatusNotFound, "not_found")

	wantError(t, f.get(Path, "kasse"), http.StatusForbidden, "forbidden")
	wantError(t, f.get(Path+"?since=1", "finanzen"), http.StatusBadRequest, "invalid_request")

	w = f.get(Path, "finanzen")
	if w.Code != http.StatusOK {
		t.Fatalf("answer %d %s", w.Code, w.Body)
	}
	if err := vosconform.Validate(vosconform.LedgerSources, w.Body.Bytes()); err != nil {
		t.Fatalf("sources: %v\n%s", err, w.Body)
	}
	var got struct {
		Sources []struct {
			Module    string
			Name      map[string]string
			Reachable bool
			Kinds     []struct {
				Kind     string
				Personal bool
			}
		}
	}
	if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	var summary []string
	for _, s := range got.Sources {
		summary = append(summary, fmt.Sprintf("%s %s/%s %v %d %v", s.Module, s.Name["de"], s.Name["en"], s.Reachable, len(s.Kinds), s.Kinds[1].Personal))
	}
	want := []string{"beitraege Beiträge/Fees true 2 true", "imkerei Imkerei/Beekeeping false 2 true", "spenden Donations/Donations false 2 true"}
	if !slices.Equal(summary, want) {
		t.Fatalf("sources %q, want %q", summary, want)
	}
	if n := f.caller.calls.Load(); n != 0 || len(f.src.requests()) != 0 {
		t.Fatalf("the list called modules: %d", n)
	}
	if len(f.audit.all()) != 0 {
		t.Fatalf("audit %+v", f.audit.all())
	}

	empty := newFixture(t, func(o *Options) {
		o.Sources = func(context.Context) ([]Source, error) { return nil, nil }
	})
	if w := empty.get(Path, "finanzen"); w.Code != http.StatusOK || w.Body.String() != `{"sources":[]}`+"\n" {
		t.Fatalf("no sources: %d %s", w.Code, w.Body)
	}
	broken := newFixture(t, func(o *Options) {
		o.Sources = func(context.Context) ([]Source, error) { return nil, errors.New("database is locked") }
	})
	wantError(t, broken.get(Path, "finanzen"), http.StatusInternalServerError, "internal")
	wantError(t, broken.get(Path+"/beitraege", "finanzen"), http.StatusInternalServerError, "internal")
}

// tokenClaims returns the claims of a call token, which the guard of the
// fake source has verified already.
func tokenClaims(t *testing.T, token string) map[string]any {
	t.Helper()
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		t.Fatalf("token with %d parts", len(parts))
	}
	raw, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		t.Fatal(err)
	}
	var claims map[string]any
	if err := json.Unmarshal(raw, &claims); err != nil {
		t.Fatal(err)
	}
	return claims
}

func TestForwardFeed(t *testing.T) {
	f := newFixture(t, nil)
	w := f.get(Path+"/beitraege?after=5", "finanzen")
	if w.Code != http.StatusOK || !bytes.Equal(w.Body.Bytes(), feedBody("beitraege", 5, 3)) {
		t.Fatalf("answer %d %s", w.Code, w.Body)
	}
	for k, v := range map[string]string{"Content-Type": "application/json", "Cache-Control": "no-store", "X-Content-Type-Options": "nosniff"} {
		if got := w.Header().Get(k); got != v {
			t.Errorf("%s = %q, want %q", k, got, v)
		}
	}
	if got := f.src.requests(); !slices.Equal(got, []string{"GET /vos/ledger?after=5&limit=200"}) {
		t.Fatalf("source saw %q", got)
	}
	claims := tokenClaims(t, f.src.tokens[0])
	if claims["aud"] != "beitraege" || claims["vos_path"] != "/vos/ledger?after=5&limit=200" || claims["htm"] != http.MethodGet {
		t.Fatalf("claims %v", claims)
	}
	// A second call gets a fresh token.
	f.get(Path+"/beitraege?limit=7&after=0", "finanzen")
	if got := f.src.requests(); got[1] != "GET /vos/ledger?after=0&limit=7" || f.src.tokens[0] == f.src.tokens[1] {
		t.Fatalf("source saw %q", got)
	}
}

func TestForwardIDs(t *testing.T) {
	f := newFixture(t, nil)
	f.src.answer = func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write(idsBody("beitraege", 2026, 2, 4)) }
	w := f.get(Path+"/beitraege/ids?year=2026&after=2&limit=10", "finanzen")
	if w.Code != http.StatusOK || !bytes.Equal(w.Body.Bytes(), idsBody("beitraege", 2026, 2, 4)) {
		t.Fatalf("answer %d %s", w.Code, w.Body)
	}
	f.get(Path+"/beitraege/ids?year=2026", "finanzen")
	want := []string{"GET /vos/ledger/ids?year=2026&after=2&limit=10", "GET /vos/ledger/ids?year=2026&after=0&limit=2000"}
	if got := f.src.requests(); !slices.Equal(got, want) {
		t.Fatalf("source saw %q, want %q", got, want)
	}
	if claims := tokenClaims(t, f.src.tokens[1]); claims["aud"] != "beitraege" || claims["vos_path"] != strings.TrimPrefix(want[1], "GET ") {
		t.Fatalf("claims %v", claims)
	}
	if e := f.audit.all(); len(e) != 2 || e[0].Details["endpoint"] != EndpointIDs || e[0].Details["count"] != "4" {
		t.Fatalf("audit %+v", e)
	}
}

// Wrong parameters are 400 without a call of the source.
func TestForwardInvalidQuery(t *testing.T) {
	f := newFixture(t, nil)
	for _, target := range []string{
		"/beitraege?after=-1",
		"/beitraege?after=%2B5",
		"/beitraege?after=x",
		"/beitraege?after=",
		"/beitraege?after=9007199254740992",
		"/beitraege?after=99999999999999999999",
		"/beitraege?limit=0",
		"/beitraege?limit=201",
		"/beitraege?limit=1.5",
		"/beitraege?since=1",
		"/beitraege?after=1&after=2",
		"/beitraege?year=2026",
		"/beitraege/ids",
		"/beitraege/ids?year=1999",
		"/beitraege/ids?year=2101",
		"/beitraege/ids?year=2026&limit=2001",
		"/beitraege/ids?year=2026&limit=0",
		"/beitraege/ids?year=2026&after=-1",
		"/beitraege/ids?year=2026&cursor=a",
	} {
		t.Run(target, func(t *testing.T) {
			wantError(t, f.get(Path+target, "finanzen"), http.StatusBadRequest, "invalid_request")
		})
	}
	if n := f.caller.calls.Load(); n != 0 {
		t.Fatalf("%d calls of the source", n)
	}
	for _, ok := range []string{"/beitraege?after=9007199254740991&limit=1", "/beitraege?limit=200", "/beitraege/ids?year=2000&limit=2000", "/beitraege/ids?year=2100&after=0"} {
		f.get(Path+ok, "finanzen")
	}
	want := []string{"GET /vos/ledger?after=9007199254740991&limit=1", "GET /vos/ledger?after=0&limit=200",
		"GET /vos/ledger/ids?year=2000&after=0&limit=2000", "GET /vos/ledger/ids?year=2100&after=0&limit=2000"}
	if got := f.src.requests(); !slices.Equal(got, want) {
		t.Fatalf("source saw %q, want %q", got, want)
	}
}

func TestForwardRefused(t *testing.T) {
	f := newFixture(t, nil)
	r := httptest.NewRequest(http.MethodGet, Path+"/beitraege", nil)
	r.SetBasicAuth("finanzen", secret)
	w := httptest.NewRecorder()
	f.h.ServeHTTP(w, r)
	wantError(t, w, http.StatusNotFound, "not_found")
	wantError(t, f.get(Path+"/beitraege", "kasse"), http.StatusForbidden, "forbidden")
	for _, target := range []string{"/chat", "/chat/ids?year=2026", "/Bad_ID", "/beitraege/other", "/beitraege/ids/x", "x"} {
		wantError(t, f.get(Path+target, "finanzen"), http.StatusNotFound, "not_found")
	}
	req := httptest.NewRequest(http.MethodPost, Path+"/beitraege", nil)
	req = req.WithContext(oidc.WithModule(req.Context(), "finanzen"))
	req.SetBasicAuth("finanzen", secret)
	w = httptest.NewRecorder()
	f.h.ServeHTTP(w, req)
	if w.Code != http.StatusMethodNotAllowed {
		t.Fatalf("POST: %d", w.Code)
	}
	if n := f.caller.calls.Load(); n != 0 || len(f.audit.all()) != 0 {
		t.Fatalf("%d calls, audit %+v", n, f.audit.all())
	}
}

// HEAD on a page is 405 before the source is called: no slot, no call,
// no audit entry for a body nobody gets. The list still answers HEAD.
func TestForwardHead(t *testing.T) {
	f := newFixture(t, nil)
	f.src.answer = func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write(feedBody("beitraege", 0, 3)) }
	for _, target := range []string{Path + "/beitraege", Path + "/beitraege?after=0&limit=10", Path + "/beitraege/ids?year=2026"} {
		r := httptest.NewRequest(http.MethodHead, target, nil)
		r = r.WithContext(oidc.WithModule(r.Context(), "finanzen"))
		r.SetBasicAuth("finanzen", secret)
		w := httptest.NewRecorder()
		f.h.ServeHTTP(w, r)
		if w.Code != http.StatusMethodNotAllowed || w.Header().Get("Allow") != http.MethodGet {
			t.Fatalf("HEAD %s: %d, Allow %q", target, w.Code, w.Header().Get("Allow"))
		}
	}
	if n := f.caller.calls.Load(); n != 0 || len(f.src.requests()) != 0 || len(f.audit.all()) != 0 {
		t.Fatalf("%d calls, requests %v, audit %+v", n, f.src.requests(), f.audit.all())
	}
	r := httptest.NewRequest(http.MethodHead, Path, nil)
	r = r.WithContext(oidc.WithModule(r.Context(), "finanzen"))
	r.SetBasicAuth("finanzen", secret)
	w := httptest.NewRecorder()
	f.h.ServeHTTP(w, r)
	if w.Code != http.StatusOK || w.Body.Len() != 0 {
		t.Fatalf("HEAD list: %d, body %q", w.Code, w.Body)
	}
	// Not over the back channel: 404 for the list and a page alike.
	for _, target := range []string{Path, Path + "/beitraege"} {
		r := httptest.NewRequest(http.MethodHead, target, nil)
		r.SetBasicAuth("finanzen", secret)
		w := httptest.NewRecorder()
		f.h.ServeHTTP(w, r)
		wantError(t, w, http.StatusNotFound, "not_found")
	}
	if n := f.caller.calls.Load(); n != 0 || len(f.src.requests()) != 0 || len(f.audit.all()) != 0 {
		t.Fatalf("%d calls, requests %v, audit %+v", n, f.src.requests(), f.audit.all())
	}
}

// A source that is late, inactive or disturbed is 503; one that answers
// too much, another status or against the contract is 502. Neither its
// body nor the query reach the answer or the log.
func TestForwardFailures(t *testing.T) {
	big := append([]byte(`{"x":"`+marker), bytes.Repeat([]byte("a"), 257<<10)...)
	for _, tc := range []struct {
		name, target string
		answer       func(w http.ResponseWriter, r *http.Request)
		status       int
		code         string
		outcome      string
	}{
		{"late", "/beitraege?after=5", func(w http.ResponseWriter, r *http.Request) {
			select {
			case <-r.Context().Done():
			case <-time.After(2 * time.Second):
			}
		}, http.StatusServiceUnavailable, "source_unavailable", OutcomeUnavailable},
		{"inactive", "/spenden?after=5", nil, http.StatusServiceUnavailable, "source_unavailable", OutcomeUnavailable},
		{"disturbed", "/imkerei?after=5", nil, http.StatusServiceUnavailable, "source_unavailable", OutcomeUnavailable},
		{"257 KiB", "/beitraege?after=5", func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write(big) }, http.StatusBadGateway, "invalid_source_response", OutcomeInvalid},
		{"500", "/beitraege?after=5", func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = w.Write([]byte(`{"error":"internal","detail":"` + marker + `"}`))
		}, http.StatusBadGateway, "invalid_source_response", OutcomeInvalid},
		{"invalid JSON", "/beitraege?after=5", func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(`{"text":"` + marker)) }, http.StatusBadGateway, "invalid_source_response", OutcomeInvalid},
		{"unknown field", "/beitraege?after=5", func(w http.ResponseWriter, _ *http.Request) {
			_, _ = w.Write(bytes.Replace(feedBody("beitraege", 5, 3), []byte(`"count":1`), []byte(`"count":1,"name":"`+marker+`"`), 1))
		}, http.StatusBadGateway, "invalid_source_response", OutcomeInvalid},
		{"text of 141", "/beitraege?after=5", func(w http.ResponseWriter, _ *http.Request) {
			_, _ = w.Write(bytes.Replace(feedBody("beitraege", 5, 3), []byte(marker+" 1"), []byte(marker+strings.Repeat("x", 141)), 1))
		}, http.StatusBadGateway, "invalid_source_response", OutcomeInvalid},
		{"seq not above after", "/beitraege?after=6", nil, http.StatusBadGateway, "invalid_source_response", OutcomeInvalid},
		{"more than limit", "/beitraege?after=5&limit=2", nil, http.StatusBadGateway, "invalid_source_response", OutcomeInvalid},
		{"other module", "/beitraege?after=5", func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write(feedBody("chat", 5, 3)) }, http.StatusBadGateway, "invalid_source_response", OutcomeInvalid},
		{"unknown kind", "/beitraege?after=5", func(w http.ResponseWriter, _ *http.Request) {
			_, _ = w.Write(bytes.Replace(feedBody("beitraege", 5, 3), []byte("fees.collection"), []byte("fees.other"), 1))
		}, http.StatusBadGateway, "invalid_source_response", OutcomeInvalid},
		{"ids of another year", "/beitraege/ids?year=2025", func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write(idsBody("beitraege", 2026, 0, 2)) }, http.StatusBadGateway, "invalid_source_response", OutcomeInvalid},
		{"redirect", "/beitraege?after=5", func(w http.ResponseWriter, r *http.Request) {
			http.Redirect(w, r, "http://evil.example/", http.StatusFound)
		}, http.StatusBadGateway, "invalid_source_response", OutcomeInvalid},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t, func(o *Options) { o.Timeout = 200 * time.Millisecond })
			if tc.answer != nil {
				f.src.answer = tc.answer
			}
			w := f.get(Path+tc.target, "finanzen")
			wantError(t, w, tc.status, tc.code)
			e := f.audit.all()
			endpoint := EndpointFeed
			if strings.Contains(tc.target, "/ids") {
				endpoint = EndpointIDs
			}
			wantDetails := map[string]string{"endpoint": endpoint, "outcome": tc.outcome, "count": "0"}
			src, _, _ := strings.Cut(strings.TrimPrefix(tc.target, "/"), "?")
			src = strings.TrimSuffix(src, "/ids")
			if len(e) != 1 || e[0].Action != ActionRead || e[0].Actor != (audit.Actor{Type: audit.ActorModule, ID: "finanzen"}) ||
				e[0].Target != (audit.Target{Type: "module", ID: src}) || fmt.Sprint(e[0].Details) != fmt.Sprint(wantDetails) {
				t.Fatalf("audit %+v, want details %v", e, wantDetails)
			}
			log := f.logs.String()
			for _, s := range []string{marker, "after=", "limit=", "year=", secret, "evil"} {
				if strings.Contains(log, s) || strings.Contains(w.Body.String(), s) {
					t.Fatalf("%q in the log or answer:\n%s\n%s", s, log, w.Body)
				}
			}
			if !strings.Contains(log, "ledgerfwd: the source did not deliver") {
				t.Fatalf("log %s", log)
			}
		})
	}
}

// The fifth fetch at the same time is 429; the list is not limited.
func TestForwardBusy(t *testing.T) {
	f := newFixture(t, nil)
	release := make(chan struct{})
	arrived := make(chan struct{}, MaxParallel)
	f.src.answer = func(w http.ResponseWriter, r *http.Request) {
		arrived <- struct{}{}
		<-release
		_, _ = w.Write(feedBody("beitraege", 0, 0))
	}
	var wg sync.WaitGroup
	codes := make(chan int, MaxParallel)
	for range MaxParallel {
		wg.Add(1)
		go func() {
			defer wg.Done()
			codes <- f.get(Path+"/beitraege", "finanzen").Code
		}()
	}
	for range MaxParallel {
		select {
		case <-arrived:
		case <-time.After(5 * time.Second):
			t.Fatal("the fetches did not reach the source")
		}
	}
	w := f.get(Path+"/beitraege", "finanzen")
	wantError(t, w, http.StatusTooManyRequests, "busy")
	if w.Header().Get("Retry-After") != "1" {
		t.Fatalf("Retry-After %q", w.Header().Get("Retry-After"))
	}
	if w := f.get(Path, "finanzen"); w.Code != http.StatusOK {
		t.Fatalf("list while busy: %d", w.Code)
	}
	close(release)
	wg.Wait()
	close(codes)
	for c := range codes {
		if c != http.StatusOK {
			t.Fatalf("a running fetch got %d", c)
		}
	}
	// The slots are free again.
	f.src.answer = func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write(feedBody("beitraege", 0, 0)) }
	if w := f.get(Path+"/beitraege", "finanzen"); w.Code != http.StatusOK {
		t.Fatalf("after the busy ones: %d", w.Code)
	}
}

// Only fetches with entries or failures go to the audit log, with the
// count and nothing of the entries.
func TestForwardAudit(t *testing.T) {
	f := newFixture(t, nil)
	if w := f.get(Path+"/beitraege?after=5", "finanzen"); w.Code != http.StatusOK {
		t.Fatalf("answer %d", w.Code)
	}
	e := f.audit.all()
	want := audit.Entry{Actor: audit.Actor{Type: audit.ActorModule, ID: "finanzen"}, Action: ActionRead, Target: audit.Target{Type: "module", ID: "beitraege"},
		Details: map[string]string{"endpoint": "feed", "outcome": "ok", "count": "3"}}
	if len(e) != 1 || fmt.Sprint(e[0]) != fmt.Sprint(want) {
		t.Fatalf("audit %+v, want %+v", e, want)
	}
	if !strings.Contains(f.logs.String(), "level=INFO") || !strings.Contains(f.logs.String(), "count=3") {
		t.Fatalf("log %s", f.logs)
	}

	f.src.answer = func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write(feedBody("beitraege", 8, 0)) }
	f.logs.Reset()
	if w := f.get(Path+"/beitraege?after=8", "finanzen"); w.Code != http.StatusOK {
		t.Fatalf("empty: %d", w.Code)
	}
	if n := len(f.audit.all()); n != 1 {
		t.Fatalf("an empty fetch wrote an audit entry: %d", n)
	}
	if log := f.logs.String(); !strings.Contains(log, "level=DEBUG") || strings.Contains(log, "level=INFO") {
		t.Fatalf("log of an empty fetch %s", log)
	}

	f.src.answer = func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte("{")) }
	f.get(Path+"/beitraege", "finanzen")
	if e := f.audit.all(); len(e) != 2 || e[1].Details["outcome"] != OutcomeInvalid {
		t.Fatalf("audit %+v", e)
	}
	for _, e := range f.audit.all() {
		for k, v := range e.Details {
			if !slices.Contains([]string{"endpoint", "outcome", "count"}, k) || strings.Contains(v, "-") || strings.Contains(v, marker) {
				t.Fatalf("details %v", e.Details)
			}
		}
	}

	// Without the entry no suggestion leaves the core.
	f.audit.err = errors.New("disk full")
	f.src.answer = func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write(feedBody("beitraege", 0, 2)) }
	w := f.get(Path+"/beitraege", "finanzen")
	wantError(t, w, http.StatusInternalServerError, "internal")
	if strings.Contains(w.Body.String(), marker) {
		t.Fatal("entries sent without an audit entry")
	}
}

func TestNames(t *testing.T) {
	for _, tc := range []struct {
		in       map[string]string
		de, en   string
		fallback string
	}{
		{map[string]string{"de": "A", "en": "B"}, "A", "B", "x"},
		{map[string]string{"en": "B"}, "B", "B", "x"},
		{map[string]string{"de": "A"}, "A", "A", "x"},
		{nil, "x", "x", "x"},
	} {
		if got := names(tc.in, tc.fallback); got["de"] != tc.de || got["en"] != tc.en {
			t.Errorf("names(%v) = %v", tc.in, got)
		}
	}
}
