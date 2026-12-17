package modules

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"sync"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"

	"vereinos.org/vereinos/core/internal/audit"
	"vereinos.org/vereinos/core/internal/auth"
	"vereinos.org/vereinos/core/internal/notify"
)

// events records audit entries and calls of the supervisor in order.
type events struct {
	mu   sync.Mutex
	list []string
}

func (e *events) add(s string) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.list = append(e.list, s)
}

func (e *events) all() []string {
	e.mu.Lock()
	defer e.mu.Unlock()
	return append([]string{}, e.list...)
}

// orderedAudit is fakeAudit that also records the action in events.
type orderedAudit struct {
	fakeAudit
	ev *events
}

func (a *orderedAudit) Append(ctx context.Context, e audit.Entry) (int64, error) {
	a.ev.add("audit " + e.Action)
	return a.fakeAudit.Append(ctx, e)
}

// fakePublishers stands for the publisher endpoints of the supervisor.
type fakePublishers struct {
	ev        *events
	mu        sync.Mutex
	known     map[string]SupervisorPublisher
	imported  map[string][]byte
	keys      map[string]string
	importErr error
	// importRes is what the next ImportCatalog answers.
	importRes CatalogImported
	addErr    error
}

func newFakePublishers(ev *events) *fakePublishers {
	return &fakePublishers{ev: ev, known: map[string]SupervisorPublisher{}, imported: map[string][]byte{}, keys: map[string]string{}}
}

func (f *fakePublishers) Publishers(context.Context) ([]SupervisorPublisher, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []SupervisorPublisher
	for _, p := range f.known {
		out = append(out, p)
	}
	return out, nil
}

func (f *fakePublishers) AddPublisher(_ context.Context, p, key string) (SupervisorPublisher, error) {
	f.ev.add("supervisor add " + p)
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.addErr != nil {
		return SupervisorPublisher{}, f.addErr
	}
	f.keys[p] = key
	_, fp, _ := publisherKey(key)
	sp := SupervisorPublisher{Publisher: p, Source: SourceBrowser, Fingerprint: fp}
	f.known[p] = sp
	return sp, nil
}

func (f *fakePublishers) RemovePublisher(_ context.Context, p string) error {
	f.ev.add("supervisor remove " + p)
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.known[p].Source == SourceServer {
		return ErrServerManaged
	}
	delete(f.known, p)
	return nil
}

func (f *fakePublishers) ImportCatalog(_ context.Context, p string, raw, _ []byte) (CatalogImported, error) {
	f.ev.add("supervisor import " + p)
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.importErr != nil {
		return CatalogImported{}, f.importErr
	}
	f.imported[p] = raw
	res := f.importRes
	f.importRes = CatalogImported{}
	return res, nil
}

func (f *fakePublishers) imports() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.imported)
}

type fakeNotifier struct {
	mu   sync.Mutex
	sent []notify.Notification
}

func (n *fakeNotifier) Send(_ context.Context, x notify.Notification) error {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.sent = append(n.sent, x)
	return nil
}

func (n *fakeNotifier) all() []notify.Notification {
	n.mu.Lock()
	defer n.mu.Unlock()
	return append([]notify.Notification{}, n.sent...)
}

func testKeyLine(t *testing.T) (string, string) {
	t.Helper()
	pub, _, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	sp, err := ssh.NewPublicKey(pub)
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimSpace(string(ssh.MarshalAuthorizedKey(sp))), ssh.FingerprintSHA256(sp)
}

// catalogServer serves a catalog and its signature over TLS and counts
// the requests.
type catalogServer struct {
	srv  *httptest.Server
	mu   sync.Mutex
	reqs []*http.Request
	// catalog is the body of /catalog.json; sig that of .sig.
	catalog, sig []byte
}

func newCatalogServer(t *testing.T) *catalogServer {
	t.Helper()
	cs := &catalogServer{catalog: []byte(`{"format":1}`), sig: []byte("-----BEGIN SSH SIGNATURE-----\n")}
	mux := http.NewServeMux()
	mux.HandleFunc("/catalog.json", func(w http.ResponseWriter, r *http.Request) {
		cs.record(r)
		http.SetCookie(w, &http.Cookie{Name: "tracker", Value: "1"})
		_, _ = w.Write(cs.catalog)
	})
	mux.HandleFunc("/catalog.json.sig", func(w http.ResponseWriter, r *http.Request) {
		cs.record(r)
		_, _ = w.Write(cs.sig)
	})
	mux.HandleFunc("/big.json", func(w http.ResponseWriter, r *http.Request) {
		cs.record(r)
		w.Header().Set("Content-Type", "application/json")
		// No Content-Length: the limit must hold while reading.
		w.(http.Flusher).Flush()
		chunk := make([]byte, 64<<10)
		for range 20 {
			_, _ = w.Write(chunk)
		}
	})
	mux.HandleFunc("/to-http.json", func(w http.ResponseWriter, r *http.Request) {
		cs.record(r)
		http.Redirect(w, r, "http://"+r.Host+"/catalog.json", http.StatusFound)
	})
	mux.HandleFunc("/hop/", func(w http.ResponseWriter, r *http.Request) {
		cs.record(r)
		http.Redirect(w, r, "https://"+r.Host+r.URL.Path+"x/", http.StatusFound)
	})
	cs.srv = httptest.NewTLSServer(mux)
	t.Cleanup(cs.srv.Close)
	return cs
}

func (cs *catalogServer) record(r *http.Request) {
	cs.mu.Lock()
	defer cs.mu.Unlock()
	cs.reqs = append(cs.reqs, r.Clone(context.Background()))
}

func (cs *catalogServer) requests() []*http.Request {
	cs.mu.Lock()
	defer cs.mu.Unlock()
	return append([]*http.Request{}, cs.reqs...)
}

func (cs *catalogServer) roots() *x509.CertPool {
	pool := x509.NewCertPool()
	pool.AddCert(cs.srv.Certificate())
	return pool
}

// pubEnv is a handler with the fake supervisor of the publishers, the
// notifier, two managers and a catalog server.
type pubEnv struct {
	h      *Handler
	ev     *events
	pubs   *fakePublishers
	audit  *orderedAudit
	notify *fakeNotifier
	cs     *catalogServer
	now    time.Time
	mu     sync.Mutex
}

func newPubEnv(t *testing.T) *pubEnv {
	t.Helper()
	e := &pubEnv{ev: &events{}, notify: &fakeNotifier{}, cs: newCatalogServer(t), now: time.Date(2026, 12, 7, 9, 0, 0, 0, time.UTC)}
	e.pubs = newFakePublishers(e.ev)
	e.audit = &orderedAudit{ev: e.ev}
	e.h = newTestHandler(t, Options{Supervisor: &fakeSup{}, Publishers: e.pubs, Audit: e.audit, Notifier: e.notify,
		Managers:     func(context.Context) ([]string, error) { return []string{"a", "m"}, nil },
		CatalogRoots: e.cs.roots(), CatalogAllowLoopback: true, Now: e.clock})
	return e
}

func (e *pubEnv) clock() time.Time {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.now
}

func (e *pubEnv) advance(d time.Duration) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.now = e.now.Add(d)
}

func (e *pubEnv) url(path string) string { return e.cs.srv.URL + path }

func TestPublisherKey(t *testing.T) {
	key, fp := testKeyLine(t)
	for _, tc := range []struct {
		name, in string
		ok       bool
	}{
		{"plain", key, true},
		{"one-word comment", key + " acme@laptop", true},
		{"several words", key + " testverein catalog (Wegwerf-Testschluessel)", true},
		{"tab between words", key + " testverein\tcatalog\t(Wegwerf)", true},
		{"spaces around", "  " + key + " testverein catalog  \t", true},
		{"newline in comment", key + " a\nb", false},
		{"carriage return in comment", key + " a\rb", false},
		{"two lines", key + "\n" + key, false},
		{"type only", "ssh-ed25519", false},
		{"other type", "ssh-rsa" + strings.TrimPrefix(key, "ssh-ed25519"), false},
		{"broken base64", "ssh-ed25519 !!!not-base64 comment", false},
		{"blob not a key", "ssh-ed25519 " + base64.StdEncoding.EncodeToString([]byte("ssh-ed25519")) + " c", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			line, gotFP, ok := publisherKey(tc.in)
			if ok != tc.ok {
				t.Fatalf("ok %v, want %v", ok, tc.ok)
			}
			if tc.ok && (line != key || gotFP != fp) {
				t.Fatalf("line %q fingerprint %q, want %q %q", line, gotFP, key, fp)
			}
		})
	}
}

func addBody(p, url, key string) string {
	data, _ := json.Marshal(map[string]string{"publisher": p, "url": url, "key": key})
	return string(data)
}

func lastResult(t *testing.T, h *Handler, p string) string {
	t.Helper()
	s, ok, err := h.subscription(context.Background(), p)
	if err != nil || !ok {
		t.Fatalf("subscription %s: %v %v", p, ok, err)
	}
	return s.LastFetchResult
}

// Acceptance 5: POST PublishersPath.
func TestAddPublisherAPI(t *testing.T) {
	key, fp := testKeyLine(t)
	e := newPubEnv(t)
	good := addBody("acme", e.url("/catalog.json"), key)
	for _, tc := range []struct {
		name, who, body string
		terminal        bool
		status          int
		code            string
	}{
		{name: "not fresh", who: "stale", body: good, status: 403, code: "reauth_required"},
		{name: "web terminal", who: "admin", body: good, terminal: true, status: 403, code: "not_in_terminal"},
		{name: "member", who: "member", body: good, status: 403},
		{name: "vereinos", who: "admin", body: addBody("vereinos", e.url("/catalog.json"), key), status: 400, code: "invalid_publisher"},
		{name: "vereinos-x", who: "admin", body: addBody("vereinos-x", e.url("/catalog.json"), key), status: 400, code: "invalid_publisher"},
		{name: "http", who: "admin", body: addBody("acme", "http://example.org/c.json", key), status: 400, code: "invalid_url"},
		{name: "user data", who: "admin", body: addBody("acme", "https://u:p@example.org/c.json", key), status: 400, code: "invalid_url"},
		{name: "query", who: "admin", body: addBody("acme", "https://example.org/c.json?x=1", key), status: 400, code: "invalid_url"},
		{name: "too long", who: "admin", body: addBody("acme", "https://example.org/"+strings.Repeat("a", 500), key), status: 400, code: "invalid_url"},
		{name: "rsa key", who: "admin", body: addBody("acme", e.url("/catalog.json"), "ssh-rsa AAAAB3NzaC1yc2EAAAADAQABAAABAQ"), status: 400, code: "invalid_key"},
		{name: "two keys", who: "admin", body: addBody("acme", e.url("/catalog.json"), key+"\n"+key), status: 400, code: "invalid_key"},
		{name: "newline in comment", who: "admin", body: addBody("acme", e.url("/catalog.json"), key+" a\nb"), status: 400, code: "invalid_key"},
		{name: "carriage return in comment", who: "admin", body: addBody("acme", e.url("/catalog.json"), key+" a\rb"), status: 400, code: "invalid_key"},
		{name: "unknown field", who: "admin", body: `{"publisher":"acme","url":"https://x.org/c","key":"` + key + `","x":1}`, status: 400, code: "invalid_request"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, PublishersPath, strings.NewReader(tc.body))
			req.Header.Set("X-Test", tc.who)
			if tc.terminal {
				req = req.WithContext(auth.WithTerminal(req.Context(), "t1"))
			}
			rec := httptest.NewRecorder()
			e.h.ServeHTTP(rec, req)
			if rec.Code != tc.status || (tc.code != "" && errorCode(t, rec) != tc.code) {
				t.Fatalf("%d %s, want %d %s", rec.Code, rec.Body, tc.status, tc.code)
			}
			if len(e.ev.all()) != 0 || len(e.notify.all()) != 0 {
				t.Fatalf("events %q, notifications %d", e.ev.all(), len(e.notify.all()))
			}
		})
	}

	// A key with the comment of a .pub file, several words as ssh-keygen -C
	// allows, is taken and goes to the supervisor without the comment.
	rec := do(t, e.h, "admin", http.MethodPost, PublishersPath, addBody("acme", e.url("/catalog.json"), key+" testverein catalog (Wegwerf-Testschluessel)"))
	var got struct {
		Publisher  publisherJSON `json:"publisher"`
		FirstFetch string        `json:"first_fetch"`
	}
	if rec.Code != http.StatusCreated || json.Unmarshal(rec.Body.Bytes(), &got) != nil {
		t.Fatalf("add: %d %s", rec.Code, rec.Body)
	}
	if got.Publisher.Fingerprint != fp || got.FirstFetch != FetchOK || got.Publisher.LastFetchResult != FetchOK {
		t.Fatalf("answer %+v", got)
	}
	want := []string{"audit " + ActionPublisherAdded, "supervisor add acme", "supervisor import acme"}
	if ev := e.ev.all(); strings.Join(ev, ",") != strings.Join(want, ",") {
		t.Fatalf("order %q, want %q", ev, want)
	}
	entry := e.audit.all()[0]
	if entry.Target != (audit.Target{Type: "publisher", ID: "acme"}) || entry.Details["fingerprint"] != fp || entry.Details["host"] != "127.0.0.1" || entry.Actor.ID != "a" {
		t.Fatalf("audit %+v", entry)
	}
	sent := e.notify.all()
	if len(sent) != 2 || sent[0].To.AccountID != "a" || sent[1].To.AccountID != "m" || sent[0].Source != NotifySource ||
		!strings.Contains(sent[0].Title["de"], "acme") || !strings.Contains(sent[0].Text["en"], fp) {
		t.Fatalf("notifications %+v", sent)
	}
	if e.pubs.keys["acme"] != key {
		t.Fatalf("supervisor got key %q, want %q", e.pubs.keys["acme"], key)
	}
	if string(e.pubs.imported["acme"]) != `{"format":1}` {
		t.Fatalf("imported %q", e.pubs.imported["acme"])
	}

	// The same publisher again: refused before anything is recorded.
	if rec := do(t, e.h, "admin", http.MethodPost, PublishersPath, good); rec.Code != http.StatusConflict || errorCode(t, rec) != "publisher_exists" {
		t.Fatalf("again: %d %s", rec.Code, rec.Body)
	}
	if len(e.audit.all()) != 1 {
		t.Fatalf("audit %+v", e.audit.all())
	}

	// GET lists it with the last fetch.
	rec = do(t, e.h, "admin", http.MethodGet, PublishersPath, "")
	var list struct{ Publishers []publisherJSON }
	if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &list) != nil || len(list.Publishers) != 1 {
		t.Fatalf("list: %d %s", rec.Code, rec.Body)
	}
	if p := list.Publishers[0]; p.URL != e.url("/catalog.json") || p.LastFetchResult != FetchOK || p.LastFetchAt == nil || p.Source != SourceBrowser {
		t.Fatalf("listed %+v", p)
	}
}

// The supervisor refuses the key: nothing is stored, nobody notified.
func TestAddPublisherRefused(t *testing.T) {
	key, _ := testKeyLine(t)
	e := newPubEnv(t)
	e.pubs.addErr = ErrPublisherExists
	if rec := do(t, e.h, "admin", http.MethodPost, PublishersPath, addBody("acme", e.url("/catalog.json"), key)); rec.Code != http.StatusConflict || errorCode(t, rec) != "publisher_exists" {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	if ok, err := HasSubscriptions(context.Background(), e.h.opts.Store); ok || err != nil {
		t.Fatalf("subscriptions %v %v", ok, err)
	}
	if len(e.notify.all()) != 0 || e.pubs.imports() != 0 {
		t.Fatal("notified or fetched")
	}
}

// Acceptance 6: DELETE PublishersPath/{p}.
func TestRemovePublisherAPI(t *testing.T) {
	key, fp := testKeyLine(t)
	e := newPubEnv(t)
	if rec := do(t, e.h, "admin", http.MethodPost, PublishersPath, addBody("acme", e.url("/catalog.json"), key)); rec.Code != http.StatusCreated {
		t.Fatalf("add: %d %s", rec.Code, rec.Body)
	}
	e.pubs.known["etc"] = SupervisorPublisher{Publisher: "etc", Source: SourceServer, Fingerprint: fp}
	before := len(e.ev.all())
	for _, tc := range []struct {
		who, path string
		status    int
		code      string
	}{
		{"stale", PublishersPath + "/acme", 403, "reauth_required"},
		{"admin", PublishersPath + "/etc", 409, "server_managed"},
		{"admin", PublishersPath + "/nobody", 404, "not_found"},
		{"admin", PublishersPath + "/vereinos", 400, "invalid_publisher"},
	} {
		if rec := do(t, e.h, tc.who, http.MethodDelete, tc.path, ""); rec.Code != tc.status || errorCode(t, rec) != tc.code {
			t.Fatalf("%s %s: %d %s", tc.who, tc.path, rec.Code, rec.Body)
		}
	}
	if len(e.ev.all()) != before {
		t.Fatalf("events %q", e.ev.all()[before:])
	}
	if rec := do(t, e.h, "admin", http.MethodDelete, PublishersPath+"/acme", ""); rec.Code != http.StatusNoContent {
		t.Fatalf("remove: %d %s", rec.Code, rec.Body)
	}
	if ev := e.ev.all()[before:]; strings.Join(ev, ",") != "audit "+ActionPublisherRemoved+",supervisor remove acme" {
		t.Fatalf("order %q", ev)
	}
	if _, ok, _ := e.h.subscription(context.Background(), "acme"); ok {
		t.Fatal("row still there")
	}
	sent := e.notify.all()
	if len(sent) != 4 || !strings.Contains(sent[3].Title["en"], "acme") || sent[3].Key == sent[0].Key {
		t.Fatalf("notifications %+v", sent)
	}
}

// A key the supervisor keeps from the browser without a row in the core
// (the answer to adding it got lost) ends like a subscription, and the
// publisher can be added again.
func TestRemoveOrphanedPublisher(t *testing.T) {
	key, fp := testKeyLine(t)
	e := newPubEnv(t)
	e.pubs.known["acme"] = SupervisorPublisher{Publisher: "acme", Source: SourceBrowser, Fingerprint: fp}
	if rec := do(t, e.h, "admin", http.MethodDelete, PublishersPath+"/acme", ""); rec.Code != http.StatusNoContent {
		t.Fatalf("remove: %d %s", rec.Code, rec.Body)
	}
	if ev := e.ev.all(); strings.Join(ev, ",") != "audit "+ActionPublisherRemoved+",supervisor remove acme" {
		t.Fatalf("order %q", ev)
	}
	entry := e.audit.all()[0]
	if entry.Target != (audit.Target{Type: "publisher", ID: "acme"}) || entry.Details["fingerprint"] != fp || entry.Details["host"] != "" {
		t.Fatalf("audit %+v", entry)
	}
	if sent := e.notify.all(); len(sent) != 2 || !strings.Contains(sent[0].Title["de"], "acme") {
		t.Fatalf("notifications %+v", sent)
	}
	if rec := do(t, e.h, "admin", http.MethodPost, PublishersPath, addBody("acme", e.url("/catalog.json"), key)); rec.Code != http.StatusCreated {
		t.Fatalf("add again: %d %s", rec.Code, rec.Body)
	}
}

// Acceptance 7: the fetch.
func TestFetchCatalog(t *testing.T) {
	e := newPubEnv(t)
	ctx := context.Background()
	for _, tc := range []struct {
		name, url string
		loopback  bool
		want      string
		requests  int
	}{
		{name: "http", url: "http://" + strings.TrimPrefix(e.url("/catalog.json"), "https://"), want: FetchUnreachable},
		{name: "loopback", url: e.url("/catalog.json"), loopback: false, want: FetchUnreachable},
		{name: "loopback by name", url: strings.Replace(e.url("/catalog.json"), "127.0.0.1", "localhost", 1), loopback: false, want: FetchUnreachable},
		{name: "link-local", url: "https://169.254.169.254/catalog.json", want: FetchUnreachable},
		{name: "redirect to http", url: e.url("/to-http.json"), loopback: true, want: FetchUnreachable, requests: 1},
		{name: "four redirects", url: e.url("/hop/"), loopback: true, want: FetchUnreachable, requests: 4},
		{name: "too large", url: e.url("/big.json"), loopback: true, want: FetchTooLarge, requests: 1},
		{name: "missing", url: e.url("/nothing.json"), loopback: true, want: FetchUnreachable},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e.cs.mu.Lock()
			e.cs.reqs = nil
			e.cs.mu.Unlock()
			f := newCatalogFetcher(e.cs.roots(), tc.loopback)
			_, _, code := f.fetch(ctx, tc.url)
			if code != tc.want {
				t.Fatalf("code %q, want %q", code, tc.want)
			}
			if n := len(e.cs.requests()); n != tc.requests {
				t.Fatalf("%d requests, want %d", n, tc.requests)
			}
		})
	}

	// Through the handler: a refused fetch never reaches the supervisor.
	if _, err := e.h.opts.Store.DB().ExecContext(ctx, `INSERT INTO module_publishers (publisher, url, fingerprint, created_at) VALUES ('acme', ?, 'SHA256:x', '2026-12-07T09:00:00Z')`,
		e.url("/big.json")); err != nil {
		t.Fatal(err)
	}
	if code := e.h.fetchOne(ctx, "acme", e.url("/big.json"), 0); code != FetchTooLarge || e.pubs.imports() != 0 || lastResult(t, e.h, "acme") != FetchTooLarge {
		t.Fatalf("too large: %q, imports %d", code, e.pubs.imports())
	}

	// Name and cookies: only the neutral name, no cookie of the first answer.
	e.cs.mu.Lock()
	e.cs.reqs = nil
	e.cs.mu.Unlock()
	if code := e.h.fetchOne(ctx, "acme", e.url("/catalog.json"), 0); code != FetchOK {
		t.Fatalf("fetch: %q", code)
	}
	reqs := e.cs.requests()
	if len(reqs) != 2 || reqs[1].URL.Path != "/catalog.json.sig" {
		t.Fatalf("requests %+v", reqs)
	}
	for _, r := range reqs {
		if r.UserAgent() != FetchUserAgent || r.Header.Get("Cookie") != "" || r.Header.Get("Accept-Language") != "" {
			t.Fatalf("request headers %v", r.Header)
		}
	}

	// What the supervisor answers becomes the code.
	for _, tc := range []struct {
		err  error
		want string
	}{
		{&CatalogRefused{Code: "not_newer"}, FetchUnchanged},
		{&CatalogRefused{Code: "invalid_signature"}, FetchInvalidSignature},
		{&CatalogRefused{Code: "invalid_catalog"}, FetchInvalidCatalog},
		{&CatalogRefused{Code: "too_large"}, FetchTooLarge},
	} {
		e.pubs.importErr = tc.err
		if code := e.h.fetchOne(ctx, "acme", e.url("/catalog.json"), 0); code != tc.want || lastResult(t, e.h, "acme") != tc.want {
			t.Fatalf("%v: %q", tc.err, code)
		}
	}
	// The supervisor does not answer: the result stays.
	e.pubs.importErr = errors.New("socket gone")
	if code := e.h.fetchOne(ctx, "acme", e.url("/catalog.json"), 0); code != "" || lastResult(t, e.h, "acme") != FetchTooLarge {
		t.Fatalf("supervisor away: %q %q", code, lastResult(t, e.h, "acme"))
	}
}

// "Fetch now": POST PublishersPath/{p}/fetch fetches at once, also
// without a fresh session, and answers the result.
func TestFetchPublisherNow(t *testing.T) {
	e := newPubEnv(t)
	ctx := context.Background()
	if _, err := e.h.opts.Store.DB().ExecContext(ctx, `INSERT INTO module_publishers (publisher, url, fingerprint, created_at) VALUES ('acme', ?, 'SHA256:x', '2026-12-07T09:00:00Z')`,
		e.url("/catalog.json")); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		who, path string
		status    int
		code      string
	}{
		{"member", PublishersPath + "/acme/fetch", 403, ""},
		{"admin", PublishersPath + "/nobody/fetch", 404, "not_found"},
		{"admin", PublishersPath + "/vereinos/fetch", 400, "invalid_publisher"},
	} {
		rec := do(t, e.h, tc.who, http.MethodPost, tc.path, "")
		if rec.Code != tc.status || (tc.code != "" && errorCode(t, rec) != tc.code) {
			t.Fatalf("%s %s: %d %s", tc.who, tc.path, rec.Code, rec.Body)
		}
	}
	if e.pubs.imports() != 0 {
		t.Fatal("fetched without a subscription")
	}
	rec := do(t, e.h, "stale", http.MethodPost, PublishersPath+"/acme/fetch", "")
	var got struct{ Result string }
	if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &got) != nil || got.Result != FetchOK {
		t.Fatalf("fetch: %d %s", rec.Code, rec.Body)
	}
	if e.pubs.imports() != 1 || lastResult(t, e.h, "acme") != FetchOK {
		t.Fatalf("imports %d, result %q", e.pubs.imports(), lastResult(t, e.h, "acme"))
	}

	// While a fetch waits, asking again joins it instead of queueing another.
	e.cs.mu.Lock()
	e.cs.reqs = nil
	e.cs.mu.Unlock()
	e.h.fetchMu.Lock()
	e.h.after = func(time.Duration) <-chan time.Time {
		c := make(chan time.Time, 1)
		c <- time.Time{}
		return c
	}
	for i := range 3 {
		rec := do(t, e.h, "admin", http.MethodPost, PublishersPath+"/acme/fetch", "")
		if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &got) != nil || got.Result != FetchPending {
			t.Fatalf("ask %d while waiting: %d %s", i, rec.Code, rec.Body)
		}
	}
	e.h.callsMu.Lock()
	queued := len(e.h.fetchCalls)
	e.h.callsMu.Unlock()
	if queued != 1 {
		t.Fatalf("%d fetches queued, want 1", queued)
	}
	e.h.fetchMu.Unlock()
	deadline := time.Now().Add(5 * time.Second)
	for {
		e.h.callsMu.Lock()
		left := len(e.h.fetchCalls)
		e.h.callsMu.Unlock()
		if left == 0 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the joined fetch did not end")
		}
		time.Sleep(10 * time.Millisecond)
	}
	n := 0
	for _, r := range e.cs.requests() {
		if r.URL.Path == "/catalog.json" {
			n++
		}
	}
	if n != 1 {
		t.Fatalf("catalog fetched %d times after asking three times while one waited, want 1", n)
	}
}

// One fetch an hour, and one at once after adding.
func TestFetchSchedule(t *testing.T) {
	key, _ := testKeyLine(t)
	e := newPubEnv(t)
	ticks := make(chan time.Time)
	waits := make(chan time.Duration, 100)
	e.h.after = func(d time.Duration) <-chan time.Time {
		waits <- d
		if d == firstFetchWait {
			return nil
		}
		return ticks
	}
	e.h.jitter = func() time.Duration { return 17 * time.Minute }
	if rec := do(t, e.h, "admin", http.MethodPost, PublishersPath, addBody("acme", e.url("/catalog.json"), key)); rec.Code != http.StatusCreated {
		t.Fatalf("add: %d %s", rec.Code, rec.Body)
	}
	imports := func() int {
		n := 0
		for _, ev := range e.ev.all() {
			if ev == "supervisor import acme" {
				n++
			}
		}
		return n
	}
	if imports() != 1 {
		t.Fatalf("after adding: %d imports", imports())
	}

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		e.h.RunCatalogFetch(ctx)
	}()
	tick := func(d time.Duration) {
		t.Helper()
		e.advance(d)
		ticks <- time.Time{}
		// The next wait starts once fetchDue is through.
		if d := <-waits; d != fetchCheck {
			t.Fatalf("wait %v", d)
		}
	}
	<-waits // firstFetchWait of adding
	if d := <-waits; d != 17*time.Minute {
		t.Fatalf("first wait %v", d)
	}
	tick(17 * time.Minute)
	if imports() != 1 {
		t.Fatalf("17 minutes after adding: %d imports", imports())
	}
	// Every check a little less than an hour after the last fetch fetches.
	for i := 2; i <= 4; i++ {
		tick(fetchCheck - time.Minute)
		if imports() != i {
			t.Fatalf("check %d: %d imports", i, imports())
		}
	}
	cancel()
	<-done
}

// Acceptance 1: when fetchDue takes a catalog.
func TestFetchDue(t *testing.T) {
	last := time.Date(2026, 12, 7, 9, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		name  string
		last  *time.Time
		after time.Duration
		fetch bool
	}{
		{name: "never fetched", fetch: true},
		{name: "50 minutes", last: &last, after: 50 * time.Minute},
		{name: "54 minutes", last: &last, after: 54*time.Minute + 59*time.Second},
		{name: "55 minutes", last: &last, after: 55 * time.Minute, fetch: true},
		{name: "an hour", last: &last, after: fetchEvery, fetch: true},
		{name: "a day", last: &last, after: 24 * time.Hour, fetch: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := newPubEnv(t)
			e.now = last.Add(tc.after)
			var at any
			if tc.last != nil {
				at = tc.last.Format(time.RFC3339)
			}
			if _, err := e.h.opts.Store.DB().ExecContext(context.Background(),
				`INSERT INTO module_publishers (publisher, url, fingerprint, created_at, last_fetch_at, last_fetch_result) VALUES ('acme', ?, 'SHA256:x', '2026-12-01T09:00:00Z', ?, ?)`,
				e.url("/catalog.json"), at, "ok"); err != nil {
				t.Fatal(err)
			}
			e.h.fetchDue(context.Background())
			if got := e.pubs.imports() == 1; got != tc.fetch {
				t.Fatalf("fetched %v, want %v", got, tc.fetch)
			}
		})
	}
}

// insertSub adds a subscription row; last is "" for never fetched.
func insertSub(t *testing.T, e *pubEnv, p, url, last string) {
	t.Helper()
	var at any
	if last != "" {
		at = last
	}
	if _, err := e.h.opts.Store.DB().ExecContext(context.Background(),
		`INSERT INTO module_publishers (publisher, url, fingerprint, created_at, last_fetch_at, last_fetch_result) VALUES (?, ?, 'SHA256:x', '2026-12-01T09:00:00Z', ?, 'ok')`,
		p, url, at); err != nil {
		t.Fatal(err)
	}
}

func refreshResults(t *testing.T, rec *httptest.ResponseRecorder) map[string]string {
	t.Helper()
	var got struct {
		Results map[string]string `json:"results"`
	}
	if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &got) != nil || got.Results == nil {
		t.Fatalf("refresh: %d %s", rec.Code, rec.Body)
	}
	return got.Results
}

// Acceptance 2: POST PublishersPath/refresh fetches only the subscriptions
// due, each once however often it is asked.
func TestRefreshPublishers(t *testing.T) {
	e := newPubEnv(t)
	e.pubs.known["etc"] = SupervisorPublisher{Publisher: "etc", Source: SourceServer, Fingerprint: "SHA256:y"}
	// now is 2026-12-07T09:00:00Z.
	insertSub(t, e, "never", e.url("/catalog.json"), "")
	insertSub(t, e, "old", e.url("/catalog.json"), "2026-12-07T08:45:00Z")
	insertSub(t, e, "fresh", e.url("/catalog.json"), "2026-12-07T08:46:00Z")
	refresh := PublishersPath + "/refresh"

	for _, tc := range []struct {
		name, who string
		h         *Handler
		status    int
		code      string
	}{
		{name: "member", who: "member", h: e.h, status: 403},
		{name: "no supervisor", who: "admin", h: newTestHandler(t, Options{Supervisor: &fakeSup{}}), status: 503, code: "supervisor_off"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rec := do(t, tc.h, tc.who, http.MethodPost, refresh, "")
			if rec.Code != tc.status || (tc.code != "" && errorCode(t, rec) != tc.code) {
				t.Fatalf("%d %s, want %d %s", rec.Code, rec.Body, tc.status, tc.code)
			}
			fetch := do(t, tc.h, tc.who, http.MethodPost, PublishersPath+"/never/fetch", "")
			if fetch.Code != rec.Code || (tc.code != "" && errorCode(t, fetch) != tc.code) {
				t.Fatalf("fetch answers %d %s, refresh %d", fetch.Code, fetch.Body, rec.Code)
			}
		})
	}
	if e.pubs.imports() != 0 {
		t.Fatal("fetched without the right")
	}

	// Two calls at the same time, without a fresh session: each due
	// subscription is fetched once, and each call names only what it
	// started or joined.
	var wg sync.WaitGroup
	answers := make([]map[string]string, 2)
	for i := range answers {
		wg.Go(func() { answers[i] = refreshResults(t, do(t, e.h, "stale", http.MethodPost, refresh, "")) })
	}
	wg.Wait()
	merged := map[string]string{}
	for _, a := range answers {
		for p, code := range a {
			if code != FetchOK {
				t.Fatalf("result %s %q", p, code)
			}
			merged[p] = code
		}
	}
	if len(merged) != 2 || merged["never"] != FetchOK || merged["old"] != FetchOK {
		t.Fatalf("results %v", answers)
	}
	n := 0
	for _, r := range e.cs.requests() {
		if r.URL.Path == "/catalog.json" {
			n++
		}
	}
	if n != 2 {
		t.Fatalf("catalog fetched %d times, want 2", n)
	}

	// Nothing due now; 15 minutes later all three are.
	if got := refreshResults(t, do(t, e.h, "admin", http.MethodPost, refresh, "")); len(got) != 0 {
		t.Fatalf("again at once: %v", got)
	}
	e.advance(14 * time.Minute)
	if got := refreshResults(t, do(t, e.h, "admin", http.MethodPost, refresh, "")); len(got) != 1 || got["fresh"] != FetchOK {
		t.Fatalf("14 minutes later: %v", got)
	}
	e.advance(time.Minute)
	if got := refreshResults(t, do(t, e.h, "admin", http.MethodPost, refresh, "")); len(got) != 2 || got["fresh"] != "" {
		t.Fatalf("15 minutes later: %v", got)
	}

	// A fetch that does not end in time is named pending.
	e.advance(refreshAfter)
	e.h.fetchMu.Lock()
	e.h.after = func(time.Duration) <-chan time.Time {
		c := make(chan time.Time, 1)
		c <- time.Time{}
		return c
	}
	got := refreshResults(t, do(t, e.h, "admin", http.MethodPost, refresh, ""))
	e.h.fetchMu.Unlock()
	if len(got) != 3 || got["never"] != FetchPending || got["fresh"] != FetchPending {
		t.Fatalf("pending: %v", got)
	}
	deadline := time.Now().Add(5 * time.Second)
	for {
		e.h.callsMu.Lock()
		left := len(e.h.fetchCalls)
		e.h.callsMu.Unlock()
		if left == 0 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the pending fetches did not end")
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// A fetch of the refresh that waited behind another one (the hourly
// fetch) does not ask the publisher again when that one just stored a
// result.
func TestFetchOneFresh(t *testing.T) {
	// now is 2026-12-07T09:00:00Z.
	for _, tc := range []struct {
		name, last string
		fresh      time.Duration
		requests   int
	}{
		{name: "fetched just now", last: "2026-12-07T09:00:00Z", fresh: refreshAfter, requests: 0},
		{name: "fetched 14 minutes ago", last: "2026-12-07T08:46:00Z", fresh: refreshAfter, requests: 0},
		{name: "fetched 15 minutes ago", last: "2026-12-07T08:45:00Z", fresh: refreshAfter, requests: 1},
		{name: "never fetched", last: "", fresh: refreshAfter, requests: 1},
		{name: "fetch now ignores it", last: "2026-12-07T09:00:00Z", fresh: 0, requests: 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := newPubEnv(t)
			insertSub(t, e, "acme", e.url("/catalog.json"), tc.last)
			code := e.h.fetchOne(context.Background(), "acme", e.url("/catalog.json"), tc.fresh)
			if code != FetchOK {
				t.Fatalf("code %q", code)
			}
			n := 0
			for _, r := range e.cs.requests() {
				if r.URL.Path == "/catalog.json" {
					n++
				}
			}
			if n != tc.requests {
				t.Fatalf("catalog fetched %d times, want %d", n, tc.requests)
			}
		})
	}
}

// Acceptance 3: the refresh uses the same fetcher, with its limits, and
// logs only the publisher and the code.
func TestRefreshRefused(t *testing.T) {
	e := newPubEnv(t)
	logger, logs := newLogger()
	e.h.log = logger
	insertSub(t, e, "plain", "http://"+strings.TrimPrefix(e.url("/catalog.json"), "https://"), "")
	insertSub(t, e, "private", "https://10.0.0.1/catalog.json", "")
	e.h.fetcher = newCatalogFetcher(e.cs.roots(), false)
	got := refreshResults(t, do(t, e.h, "admin", http.MethodPost, PublishersPath+"/refresh", ""))
	if got["plain"] != FetchUnreachable || got["private"] != FetchUnreachable {
		t.Fatalf("results %v", got)
	}
	if e.pubs.imports() != 0 || len(e.cs.requests()) != 0 {
		t.Fatalf("imports %d, requests %d", e.pubs.imports(), len(e.cs.requests()))
	}
	out := logs.String()
	if !strings.Contains(out, "publisher=plain") || !strings.Contains(out, "result="+FetchUnreachable) ||
		strings.Contains(out, "10.0.0.1") || strings.Contains(out, "catalog.json") {
		t.Fatalf("log %s", out)
	}
}

func TestCheckCatalogURL(t *testing.T) {
	for _, tc := range []struct {
		url  string
		want bool
	}{
		{"https://example.org/vereinos-catalog.json", true},
		{"https://example.org:8443/a/b.json", true},
		{"http://example.org/c.json", false},
		{"https://user@example.org/c.json", false},
		{"https://example.org/c.json?x", false},
		{"https://example.org/c.json?", false},
		{"https://example.org/c.json#x", false},
		{"https:///c.json", false},
		{"https://example.org/c json", false},
		{"ftp://example.org/c.json", false},
		{"https://example.org/" + strings.Repeat("a", 493), false},
	} {
		if got := CheckCatalogURL(tc.url); got != tc.want {
			t.Errorf("%q: %v, want %v", tc.url, got, tc.want)
		}
	}
}

func TestRefusedIP(t *testing.T) {
	for _, tc := range []struct {
		ip      string
		refused bool
	}{
		{"127.0.0.1", true},
		{"::1", true},
		{"169.254.169.254", true},
		{"fe80::1", true},
		{"0.0.0.0", true},
		{"224.0.0.1", true},
		{"10.1.2.3", true},
		{"172.16.0.1", true},
		{"192.168.1.10", true},
		{"fd00::1", true},
		{"100.64.0.1", true},
		{"64:ff9b::7f00:1", true},
		{"::ffff:192.168.1.1", true},
		{"93.184.215.14", false},
		{"2a01:4f8::1", false},
		{"100.128.0.1", false},
	} {
		if got := refusedIP(netip.MustParseAddr(tc.ip)); got != tc.refused {
			t.Errorf("%s: refused %v, want %v", tc.ip, got, tc.refused)
		}
	}
}
