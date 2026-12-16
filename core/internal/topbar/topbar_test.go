package topbar

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/vereinos/vereinos/core/internal/access"
)

const (
	coreURL    = "https://verein.example"
	imkereiURL = "https://imkerei-k7m2qx9a.verein.example/"
	kasseURL   = "https://kasse-abcdefgh.verein.example/"
	offenURL   = "https://offen-mnpqrstu.verein.example/"
)

// fakeIdentifier takes the account from X-Test-Account; without it the
// request is unauthenticated.
type fakeIdentifier struct{}

func (fakeIdentifier) Identify(r *http.Request) (access.Principal, error) {
	id := r.Header.Get("X-Test-Account")
	if id == "" {
		return access.Principal{}, access.ErrUnauthenticated
	}
	return access.Principal{ID: id, Guest: strings.HasPrefix(id, "guest")}, nil
}

// countingIdentifier counts the requests the handler identified.
type countingIdentifier struct {
	fakeIdentifier
	calls int
}

func (c *countingIdentifier) Identify(r *http.Request) (access.Principal, error) {
	c.calls++
	return c.fakeIdentifier.Identify(r)
}

type fakeAccounts map[string]string

func (f fakeAccounts) Account(_ context.Context, id string) (Account, error) {
	n, ok := f[id]
	if !ok {
		return Account{}, access.ErrUnauthenticated
	}
	return Account{DisplayName: n}, nil
}

// fakeRights holds rights per account; "admin" holds every right, as with
// roles.Service.
type fakeRights map[string][]string

func (f fakeRights) HasRight(_ context.Context, id string, r access.Right) (bool, error) {
	if id == "admin" {
		return true, nil
	}
	return slices.Contains(f[id], string(r)), nil
}

// Guest: an account whose ID starts with "guest" is a guest.
func (fakeRights) Guest(_ context.Context, id string) (bool, error) {
	return strings.HasPrefix(id, "guest"), nil
}

// GuestHosts: erika hosts guest-tom; other guests have no host.
func (fakeRights) GuestHosts(_ context.Context, id string) ([]string, error) {
	if id == "guest-tom" {
		return []string{"erika"}, nil
	}
	return []string{}, nil
}

// HasMember: every account has a member except "admin" and those whose
// ID starts with "nomember"; guests have one too, so tests show that being
// a guest is what hides the self-service pages.
func (fakeRights) HasMember(_ context.Context, id string) (bool, error) {
	return id != "admin" && !strings.HasPrefix(id, "nomember"), nil
}

// helpedModules are testModules with confirmed guest rights in imkerei.
func helpedModules() []Module {
	mods := testModules()
	mods[1].Rights = append(mods[1].Rights, "imkerei.helfen")
	mods[1].GuestRights = []string{"imkerei.helfen"}
	return mods
}

func testModules() []Module {
	return []Module{
		{ID: "kasse", Name: map[string]string{"de": "Kasse", "en": "Cash desk"}, URL: kasseURL, Rights: []string{"kasse.buchen"}},
		{ID: "imkerei", Name: map[string]string{"de": "Imkerei", "en": "Beekeeping"}, URL: imkereiURL, Rights: []string{"imkerei.voelker.lesen", "imkerei.voelker.schreiben"}},
		{ID: "offen", Name: map[string]string{"en": "Open board"}, URL: offenURL},
	}
}

func newTestHandler(t *testing.T, mods []Module) *Handler {
	t.Helper()
	h, err := NewHandler(Options{
		CoreURL:    coreURL + "/",
		Modules:    mods,
		Identifier: fakeIdentifier{},
		Accounts:   fakeAccounts{"erika": "Erika Mustermann", "admin": "Vorstand", "klaus": "Klaus", "guest-tom": "Tom", "guest-ina": "Ina"},
		Rights:     fakeRights{"erika": {"imkerei.voelker.lesen"}, "guest-tom": {"imkerei.voelker.lesen"}},
		Logger:     slog.New(slog.DiscardHandler),
	})
	if err != nil {
		t.Fatal(err)
	}
	return h
}

func get(h http.Handler, account string, mods ...func(*http.Request)) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodGet, Prefix, nil)
	if account != "" {
		req.Header.Set("X-Test-Account", account)
	}
	for _, m := range mods {
		m(req)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func decode(t *testing.T, rec *httptest.ResponseRecorder) Response {
	t.Helper()
	var r Response
	if err := json.Unmarshal(rec.Body.Bytes(), &r); err != nil {
		t.Fatalf("body %q: %v", rec.Body, err)
	}
	return r
}

func TestSessionRequired(t *testing.T) {
	h := newTestHandler(t, testModules())
	rec := get(h, "")
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("without session: %d", rec.Code)
	}
	if strings.Contains(rec.Body.String(), "Imkerei") {
		t.Fatalf("401 leaks modules: %s", rec.Body)
	}
	// A session of an account that is gone counts as none.
	if rec := get(h, "gone"); rec.Code != http.StatusUnauthorized {
		t.Fatalf("gone account: %d", rec.Code)
	}

	rec = get(h, "erika")
	if rec.Code != http.StatusOK {
		t.Fatalf("with session: %d %s", rec.Code, rec.Body)
	}
	if cc := rec.Header().Get("Cache-Control"); cc != "no-store" {
		t.Errorf("Cache-Control %q", cc)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "application/json" {
		t.Errorf("Content-Type %q", ct)
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(rec.Body.Bytes(), &raw); err != nil {
		t.Fatal(err)
	}
	if string(raw["counters"]) != "{}" {
		t.Errorf("counters = %s, want {}", raw["counters"])
	}
	r := decode(t, rec)
	if r.Account.DisplayName != "Erika Mustermann" || r.CoreURL != coreURL {
		t.Errorf("answer = %+v", r)
	}
	// Nothing about the account beyond its display name.
	for _, leak := range []string{"erika\"", "imkerei.voelker"} {
		if strings.Contains(rec.Body.String(), leak) {
			t.Errorf("answer contains %q: %s", leak, rec.Body)
		}
	}
}

func TestVisibleModules(t *testing.T) {
	tests := []struct {
		name    string
		account string
		mods    []Module
		want    []string
	}{
		{"right of the module", "erika", testModules(), []string{"imkerei", "offen"}},
		{"without module right", "klaus", testModules(), []string{"offen"}},
		{"admin sees all", "admin", testModules(), []string{"imkerei", "kasse", "offen"}},
		{"module without rights for everyone", "klaus", []Module{{ID: "offen", Name: map[string]string{"en": "Open"}, URL: offenURL}}, []string{"offen"}},
		{"guest sees no module", "guest-tom", testModules(), []string{}},
		{"guest with an effective guest right", "guest-tom", helpedModules(), []string{"imkerei"}},
		{"guest without a host", "guest-ina", helpedModules(), []string{}},
		{"member with guest rights in the module", "klaus", helpedModules(), []string{"offen"}},
		{"no modules", "admin", nil, []string{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := decode(t, get(newTestHandler(t, tt.mods), tt.account))
			got := []string{}
			for _, m := range r.Modules {
				got = append(got, m.ID)
			}
			if !slices.Equal(got, tt.want) {
				t.Fatalf("modules = %v, want %v", got, tt.want)
			}
		})
	}
	r := decode(t, get(newTestHandler(t, testModules()), "erika"))
	if m := r.Modules[0]; m.Name["de"] != "Imkerei" || m.Name["en"] != "Beekeeping" || m.URL != imkereiURL {
		t.Fatalf("entry = %+v", m)
	}
}

func TestNewHandlerRejectsBadURLs(t *testing.T) {
	ok := Options{CoreURL: coreURL, Identifier: fakeIdentifier{}, Accounts: fakeAccounts{}, Rights: fakeRights{}}
	for name, mod := range map[string]func(*Options){
		"core url":    func(o *Options) { o.CoreURL = "verein.example" },
		"module url":  func(o *Options) { o.Modules = []Module{{ID: "x", URL: "javascript:alert(1)"}} },
		"no rights":   func(o *Options) { o.Rights = nil },
		"no accounts": func(o *Options) { o.Accounts = nil },
	} {
		o := ok
		mod(&o)
		if _, err := NewHandler(o); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}

func corsHeaders(h http.Header) []string {
	var out []string
	for k := range h {
		if strings.HasPrefix(k, "Access-Control-") {
			out = append(out, k)
		}
	}
	return out
}

func TestCORS(t *testing.T) {
	h := newTestHandler(t, testModules())
	withOrigin := func(o string) func(*http.Request) {
		return func(r *http.Request) { r.Header.Set("Origin", o) }
	}
	for _, o := range []string{"https://imkerei-k7m2qx9a.verein.example", "https://kasse-abcdefgh.verein.example"} {
		rec := get(h, "erika", withOrigin(o))
		hd := rec.Header()
		// Exactly the header the browser sent.
		if rec.Code != http.StatusOK || hd.Get("Access-Control-Allow-Origin") != o ||
			hd.Get("Access-Control-Allow-Credentials") != "true" || !slices.Contains(hd.Values("Vary"), "Origin") {
			t.Errorf("Origin %s: %d %v", o, rec.Code, hd)
		}
	}
	// Without a session the browser must still be able to read the 401.
	if rec := get(h, "", withOrigin("https://imkerei-k7m2qx9a.verein.example")); rec.Code != http.StatusUnauthorized || rec.Header().Get("Access-Control-Allow-Origin") == "" {
		t.Errorf("401 for a module origin: %d %v", rec.Code, rec.Header())
	}
	for _, o := range []string{
		"https://evil.example",
		"null",
		"https://imkerei.verein.example",
		"https://imkerei-k7m2qx9a.verein.example:8443",
		"http://imkerei-k7m2qx9a.verein.example",
		"https://imkerei-k7m2qx9a.verein.example/",
		"https://imkerei-k7m2qx9a.verein.example.evil.example",
		"https://verein.example",
		"https://user@imkerei-k7m2qx9a.verein.example",
		// Other spellings of a served origin: refused, not answered with a
		// normalized value the browser would reject anyway.
		"https://IMKEREI-k7m2qx9a.verein.example",
		"HTTPS://imkerei-k7m2qx9a.verein.example",
		"https://imkerei-k7m2qx9a.verein.example:443",
		"https://imkerei-k7m2qx9a.verein.example.",
		" https://imkerei-k7m2qx9a.verein.example",
	} {
		rec := get(h, "erika", withOrigin(o))
		if rec.Code != http.StatusOK || len(corsHeaders(rec.Header())) != 0 {
			t.Errorf("Origin %s: %d, CORS headers %v", o, rec.Code, corsHeaders(rec.Header()))
		}
	}
	rec := get(h, "erika", func(r *http.Request) {
		r.Header.Add("Origin", "https://imkerei-k7m2qx9a.verein.example")
		r.Header.Add("Origin", "https://imkerei-k7m2qx9a.verein.example")
	})
	if len(corsHeaders(rec.Header())) != 0 {
		t.Errorf("two Origin headers: %v", rec.Header())
	}
}

// With the core at http://<name>.localhost the modules lie below it; only
// their exact origins get CORS, not the same label under bare localhost.
func TestCORSLocalhostSubdomain(t *testing.T) {
	const mod = "http://imkerei-x.verein.localhost:8300"
	h, err := NewHandler(Options{
		CoreURL:    "http://verein.localhost:8300/",
		Modules:    []Module{{ID: "imkerei", Name: map[string]string{"de": "Imkerei"}, URL: mod + "/"}},
		Identifier: fakeIdentifier{},
		Accounts:   fakeAccounts{"erika": "Erika Mustermann"},
		Rights:     fakeRights{},
		Logger:     slog.New(slog.DiscardHandler),
	})
	if err != nil {
		t.Fatal(err)
	}
	rec := get(h, "erika", func(r *http.Request) { r.Header.Set("Origin", mod) })
	if hd := rec.Header(); rec.Code != http.StatusOK || hd.Get("Access-Control-Allow-Origin") != mod || hd.Get("Access-Control-Allow-Credentials") != "true" {
		t.Errorf("Origin %s: %d %v", mod, rec.Code, hd)
	}
	for _, o := range []string{"http://imkerei-x.localhost:8300", "http://verein.localhost:8300"} {
		rec := get(h, "erika", func(r *http.Request) { r.Header.Set("Origin", o) })
		if len(corsHeaders(rec.Header())) != 0 {
			t.Errorf("Origin %s: CORS headers %v", o, corsHeaders(rec.Header()))
		}
	}
}

func TestPreflightAndMethods(t *testing.T) {
	h := newTestHandler(t, testModules())
	preflight := func(origin, method, headers string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodOptions, Prefix, nil)
		req.Header.Set("Origin", origin)
		req.Header.Set("Access-Control-Request-Method", method)
		if headers != "" {
			req.Header.Set("Access-Control-Request-Headers", headers)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec
	}
	const mod = "https://imkerei-k7m2qx9a.verein.example"
	rec := preflight(mod, "GET", "")
	if rec.Code != http.StatusNoContent || rec.Header().Get("Access-Control-Allow-Origin") != mod || rec.Header().Get("Access-Control-Allow-Methods") != "GET" {
		t.Fatalf("preflight GET: %d %v", rec.Code, rec.Header())
	}
	for _, tc := range []struct{ origin, method, headers string }{
		{mod, "POST", ""},
		{mod, "GET", "authorization"},
		{mod, "GET", "x-custom"},
		{"https://evil.example", "GET", ""},
	} {
		if rec := preflight(tc.origin, tc.method, tc.headers); len(corsHeaders(rec.Header())) != 0 {
			t.Errorf("preflight %+v: CORS headers %v", tc, rec.Header())
		}
	}
	for _, m := range []string{http.MethodPost, http.MethodPut, http.MethodDelete, http.MethodPatch, http.MethodHead} {
		req := httptest.NewRequest(m, Prefix, nil)
		req.Header.Set("X-Test-Account", "erika")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusMethodNotAllowed {
			t.Errorf("%s: %d, want 405", m, rec.Code)
		}
	}
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, Prefix+"/x", nil))
	if rec.Code != http.StatusNotFound {
		t.Errorf("GET %s/x: %d", Prefix, rec.Code)
	}
}

type testCounter struct {
	key   string
	count Count
	err   error
	delay time.Duration
	// ignoreCtx makes the counter sleep its delay whatever ctx says.
	ignoreCtx bool
	panics    bool
}

func (c testCounter) Key() string { return c.key }

func (c testCounter) Count(ctx context.Context, _ string) (Count, error) {
	if c.panics {
		panic("boom")
	}
	if c.ignoreCtx {
		time.Sleep(c.delay)
	} else if c.delay > 0 {
		select {
		case <-time.After(c.delay):
		case <-ctx.Done():
			return Count{}, ctx.Err()
		}
	}
	return c.count, c.err
}

func TestCounters(t *testing.T) {
	h := newTestHandler(t, nil)
	h.Register(testCounter{key: KeyNotifications, count: Count{Unread: 3, URL: coreURL + "/benachrichtigungen"}})
	h.Register(testCounter{key: KeyInbox, delay: 2 * time.Second, ignoreCtx: true, count: Count{Unread: 1, URL: coreURL}})
	h.Register(testCounter{key: KeyChat, err: errors.New("down")})
	start := time.Now()
	rec := get(h, "erika")
	if d := time.Since(start); d >= time.Second {
		t.Fatalf("answer took %v", d)
	}
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d", rec.Code)
	}
	r := decode(t, rec)
	if len(r.Counters) != 1 || r.Counters[KeyNotifications] != (Count{Unread: 3, URL: coreURL + "/benachrichtigungen"}) {
		t.Fatalf("counters = %+v", r.Counters)
	}
	if !strings.Contains(rec.Body.String(), `"notifications":{"unread":3,"url":"https://verein.example/benachrichtigungen"}`) {
		t.Fatalf("body %s", rec.Body)
	}
}

// A guest gets account.guest, only the modules with an effective guest
// right and neither counters nor the administration, even if a right
// check said yes; a member gets no guest field. Both fit the contract.
func TestGuestBar(t *testing.T) {
	h, err := NewHandler(Options{
		CoreURL: coreURL, AdminURL: adminURL, Modules: helpedModules(), Identifier: fakeIdentifier{},
		Accounts: fakeAccounts{"erika": "Erika", "guest-tom": "Tom"},
		Rights:   fakeRights{"erika": {"imkerei.voelker.lesen", string(access.MembersRead)}, "guest-tom": {string(access.MembersRead)}},
		Logger:   slog.New(slog.DiscardHandler),
	})
	if err != nil {
		t.Fatal(err)
	}
	h.Register(testCounter{key: KeyNotifications, count: Count{Unread: 3, URL: coreURL + "/benachrichtigungen"}})
	rec := get(h, "guest-tom")
	r := decode(t, rec)
	if rec.Code != http.StatusOK || len(r.Counters) != 0 || r.Admin != nil || r.Account.DisplayName != "Tom" || !r.Account.Guest {
		t.Fatalf("guest bar %d %s", rec.Code, rec.Body)
	}
	if len(r.Modules) != 1 || r.Modules[0].ID != "imkerei" {
		t.Fatalf("guest modules = %+v", r.Modules)
	}
	if !strings.Contains(rec.Body.String(), `"guest":true`) || strings.Contains(rec.Body.String(), `"admin"`) {
		t.Fatalf("guest bar %s", rec.Body)
	}
	validateContract(t, rec.Body.Bytes())

	rec = get(h, "erika")
	if rec.Code != http.StatusOK || strings.Contains(rec.Body.String(), `"guest"`) {
		t.Fatalf("member bar %d %s", rec.Code, rec.Body)
	}
	if r := decode(t, rec); r.Admin == nil || len(r.Counters) != 1 {
		t.Fatalf("member bar %s", rec.Body)
	}
	validateContract(t, rec.Body.Bytes())
	// The contract allows guest only as true.
	if err := checkSchema(contractSchema(t), map[string]any{"account": map[string]any{"displayName": "X", "guest": false}, "coreUrl": coreURL, "modules": []any{}, "counters": map[string]any{}}, "$"); err == nil {
		t.Fatal("guest false fits the contract")
	}
}

func TestCounterOutcomes(t *testing.T) {
	for name, c := range map[string]testCounter{
		"honours the deadline": {key: KeyInbox, delay: 2 * time.Second, count: Count{Unread: 1, URL: coreURL}},
		"panics":               {key: KeyInbox, panics: true},
		"invalid url":          {key: KeyInbox, count: Count{Unread: 1, URL: "javascript:alert(1)"}},
	} {
		t.Run(name, func(t *testing.T) {
			h := newTestHandler(t, nil)
			h.Register(c)
			start := time.Now()
			r := decode(t, get(h, "erika"))
			if len(r.Counters) != 0 || time.Since(start) >= time.Second {
				t.Fatalf("counters = %+v after %v", r.Counters, time.Since(start))
			}
		})
	}
	h := newTestHandler(t, nil)
	h.Register(testCounter{key: KeyChat, count: Count{Unread: -4, URL: coreURL}})
	if r := decode(t, get(h, "erika")); r.Counters[KeyChat].Unread != 0 {
		t.Fatalf("negative count: %+v", r.Counters)
	}
}

// A hidden counter (ErrHidden) leaves its key out without a log line;
// any other error is logged.
func TestCounterHidden(t *testing.T) {
	for _, tc := range []struct {
		name string
		err  error
		log  bool
	}{
		{"hidden", ErrHidden, false},
		{"hidden wrapped", fmt.Errorf("counters: %w", ErrHidden), false},
		{"failed", errors.New("down"), true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var logs bytes.Buffer
			h, err := NewHandler(Options{
				CoreURL: coreURL, Identifier: fakeIdentifier{}, Accounts: fakeAccounts{"erika": "Erika"}, Rights: fakeRights{},
				Logger: slog.New(slog.NewTextHandler(&logs, nil)),
			})
			if err != nil {
				t.Fatal(err)
			}
			h.Register(testCounter{key: KeyChat, err: tc.err})
			h.Register(testCounter{key: KeyNotifications, count: Count{Unread: 1, URL: coreURL}})
			r := decode(t, get(h, "erika"))
			if _, ok := r.Counters[KeyChat]; ok || len(r.Counters) != 1 {
				t.Fatalf("counters = %+v", r.Counters)
			}
			if got := strings.Contains(logs.String(), "counter failed"); got != tc.log {
				t.Fatalf("logged = %v, want %v:\n%s", got, tc.log, logs.String())
			}
		})
	}
}

func TestRegisterPanics(t *testing.T) {
	for name, keys := range map[string][]string{
		"unknown key": {"desk"},
		"empty key":   {""},
		"twice":       {KeyChat, KeyChat},
	} {
		t.Run(name, func(t *testing.T) {
			h := newTestHandler(t, nil)
			defer func() {
				if recover() == nil {
					t.Fatal("no panic")
				}
			}()
			for _, k := range keys {
				h.Register(testCounter{key: k})
			}
		})
	}
}

func TestOrigin(t *testing.T) {
	for in, want := range map[string]string{
		"https://Verein.Example./":      "https://verein.example",
		"https://verein.example:443/x":  "https://verein.example",
		"http://localhost:8300/":        "http://localhost:8300",
		"http://localhost:80":           "http://localhost",
		"https://[2001:db8::1]:8443/":   "https://[2001:db8::1]:8443",
		"https://[2001:db8::1]/":        "https://[2001:db8::1]",
		"https://imkerei-a.example:444": "https://imkerei-a.example:444",
	} {
		if got, err := origin(in); err != nil || got != want {
			t.Errorf("origin(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	for _, in := range []string{"", "null", "ftp://x", "/relative", "https://", "javascript:alert(1)"} {
		if _, err := origin(in); err == nil {
			t.Errorf("origin(%q): no error", in)
		}
	}
}

// The handler leaves the question of activity to the Identifier: every
// request, from a module or from the core, goes through Identify once.
// Whether it extends the session is tested with the real auth in
// cmd/vos-core (TestTopbarActivity).
func TestHandlerAlwaysIdentifies(t *testing.T) {
	id := &countingIdentifier{}
	h, err := NewHandler(Options{
		CoreURL: coreURL, Modules: testModules(), Identifier: id,
		Accounts: fakeAccounts{"erika": "Erika"}, Rights: fakeRights{}, Logger: slog.New(slog.DiscardHandler),
	})
	if err != nil {
		t.Fatal(err)
	}
	const module = "https://imkerei-k7m2qx9a.verein.example"
	rec := get(h, "erika", func(r *http.Request) { r.Header.Set("Origin", module); r.Header.Set("Sec-Fetch-Site", "same-site") })
	if rec.Code != http.StatusOK || rec.Header().Get("Access-Control-Allow-Origin") != module || id.calls != 1 {
		t.Fatalf("module request: %d, CORS %q, calls %d; want 200, %q, 1", rec.Code, rec.Header().Get("Access-Control-Allow-Origin"), id.calls, module)
	}
	if rec := get(h, "erika", func(r *http.Request) { r.Header.Set("Sec-Fetch-Site", "same-origin") }); rec.Code != http.StatusOK || id.calls != 2 {
		t.Fatalf("core request: %d, calls %d; want 200, 2", rec.Code, id.calls)
	}
}

// With Current the app grid and the CORS origins follow the modules
// installed or removed while the core runs.
func TestCurrentModules(t *testing.T) {
	all, err := NewModuleSet(testModules(), nil)
	if err != nil {
		t.Fatal(err)
	}
	none, err := NewModuleSet(nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	var cur atomic.Pointer[ModuleSet]
	cur.Store(none)
	h, err := NewHandler(Options{
		CoreURL: coreURL + "/", Current: cur.Load,
		Identifier: fakeIdentifier{}, Accounts: fakeAccounts{"admin": "Vorstand"}, Rights: fakeRights{},
		Logger: slog.New(slog.DiscardHandler),
	})
	if err != nil {
		t.Fatal(err)
	}
	origin := func(r *http.Request) { r.Header.Set("Origin", "https://imkerei-k7m2qx9a.verein.example") }
	rec := get(h, "admin", origin)
	if r := decode(t, rec); len(r.Modules) != 0 || rec.Header().Get("Access-Control-Allow-Origin") != "" {
		t.Fatalf("before: %+v %v", r.Modules, rec.Header())
	}
	cur.Store(all)
	rec = get(h, "admin", origin)
	if r := decode(t, rec); len(r.Modules) != 3 || r.Modules[0].ID != "imkerei" || rec.Header().Get("Access-Control-Allow-Origin") == "" {
		t.Fatalf("after: %+v %v", r.Modules, rec.Header())
	}
	if _, err := NewModuleSet([]Module{{ID: "x", URL: "javascript:alert(1)"}}, nil); err == nil {
		t.Fatal("NewModuleSet accepted an invalid address")
	}
}

type langAccounts map[string]Account

func (l langAccounts) Account(_ context.Context, id string) (Account, error) {
	a, ok := l[id]
	if !ok {
		return Account{}, access.ErrUnauthenticated
	}
	return a, nil
}

// account.language is there only for an account that chose a language;
// both answers fit the contract.
func TestAccountLanguage(t *testing.T) {
	h, err := NewHandler(Options{
		CoreURL:    coreURL,
		Identifier: fakeIdentifier{},
		Accounts: langAccounts{
			"erika": {DisplayName: "Erika", Language: "en"},
			"klaus": {DisplayName: "Klaus"},
		},
		Rights: fakeRights{},
		Logger: slog.New(slog.DiscardHandler),
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		account string
		want    string
	}{
		{"erika", `{"displayName":"Erika","language":"en"}`},
		{"klaus", `{"displayName":"Klaus"}`},
	} {
		t.Run(tc.account, func(t *testing.T) {
			rec := get(h, tc.account)
			if rec.Code != http.StatusOK {
				t.Fatalf("status %d %s", rec.Code, rec.Body)
			}
			var raw map[string]json.RawMessage
			if err := json.Unmarshal(rec.Body.Bytes(), &raw); err != nil {
				t.Fatal(err)
			}
			if got := string(raw["account"]); got != tc.want {
				t.Fatalf("account = %s, want %s", got, tc.want)
			}
			validateContract(t, rec.Body.Bytes())
		})
	}
	// The contract check knows the codes: an unknown one would not pass.
	if err := checkSchema(contractSchema(t), map[string]any{"account": map[string]any{"displayName": "X", "language": "xx"}, "coreUrl": coreURL, "modules": []any{}, "counters": map[string]any{}}, "$"); err == nil {
		t.Fatal("language xx fits the contract")
	}
}
