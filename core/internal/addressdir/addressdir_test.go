package addressdir

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/vereinos/vereinos/core/internal/access"
	"github.com/vereinos/vereinos/core/internal/audit"
	"github.com/vereinos/vereinos/core/internal/manifest"
	"github.com/vereinos/vereinos/core/internal/oidc"
	"github.com/vereinos/vereinos/core/internal/pace"
	"github.com/vereinos/vereinos/core/internal/pace/pacetest"
	"github.com/vereinos/vereinos/core/internal/store"
	"github.com/vereinos/vereinos/core/internal/store/storetest"
	"github.com/vereinos/vereinos/sdk/vosconform"
)

const (
	memErika = "00000000-0000-4000-8000-0000000000b1"
	memMax   = "00000000-0000-4000-8000-0000000000b2"
	memNoCC  = "00000000-0000-4000-8000-0000000000b3"
	memEmpty = "00000000-0000-4000-8000-0000000000b4"
	memGone  = "00000000-0000-4000-8000-0000000000b5"
	stamp    = "2026-10-01T08:00:00Z"
	allOn    = "city,country,postal_code,street"
)

type noSessions struct{}

func (noSessions) Identify(*http.Request) (access.Principal, error) {
	return access.Principal{}, access.ErrUnauthenticated
}

type noAccounts struct{}

func (noAccounts) Account(context.Context, string) (oidc.Account, error) {
	return oidc.Account{}, oidc.ErrNoAccount
}

type noRights struct{}

func (noRights) HasRight(context.Context, string, access.Right) (bool, error) { return false, nil }

func (noRights) Guest(context.Context, string) (bool, error) { return false, nil }

func (noRights) GuestHosts(context.Context, string) ([]string, error) { return []string{}, nil }

// failingAudit fails every Append.
type failingAudit struct{}

func (failingAudit) Append(context.Context, audit.Entry) (int64, error) {
	return 0, errors.New("disk full")
}

type env struct {
	t       *testing.T
	st      *store.Store
	p       *oidc.Provider
	log     *audit.Log
	h       http.Handler
	secrets map[string]string
	logs    *bytes.Buffer
}

func moduleManifest(id string, perms ...string) *manifest.Manifest {
	return &manifest.Manifest{
		ID: id, Version: "2026.11.0", Name: map[string]string{"en": id}, Image: "ghcr.io/vereinos/vereinos-" + id,
		Permissions: perms,
		Resources:   manifest.Resources{MemoryMB: 64, CPU: 0.5},
	}
}

// newEnv has four modules: spenden with the permission and the consent,
// nozust with the permission but no consent, chat with the consent but
// without the permission, kasse with neither. Every address field is on.
func newEnv(t *testing.T, opts ...func(*Options)) *env {
	t.Helper()
	ctx := context.Background()
	st := storetest.New(t)
	log, err := audit.New(st, audit.Options{Key: make([]byte, audit.KeySize)})
	if err != nil {
		t.Fatal(err)
	}
	e := &env{t: t, st: st, log: log, secrets: map[string]string{}, logs: &bytes.Buffer{}}
	logger := slog.New(slog.NewTextHandler(e.logs, &slog.HandlerOptions{Level: slog.LevelDebug}))
	for _, m := range []*manifest.Manifest{
		moduleManifest("spenden", manifest.RegisterRead, manifest.RegisterAddress),
		moduleManifest("nozust", manifest.RegisterRead, manifest.RegisterAddress),
		moduleManifest("chat", manifest.RegisterRead),
		moduleManifest("kasse", manifest.TilesWrite),
	} {
		secret, err := oidc.SetClient(ctx, st, log, audit.Actor{Type: audit.ActorSystem, ID: "cli"}, m, []string{"https://" + m.ID + ".verein.example/cb"}, time.Now())
		if err != nil {
			t.Fatal(err)
		}
		e.secrets[m.ID] = secret
	}
	for _, id := range []string{"spenden", "chat"} {
		e.exec(`INSERT INTO module_address_consents (module_id, granted_at, granted_by) VALUES (?, ?, 'acc-1')`, id, stamp)
	}
	e.p, err = oidc.New(ctx, st, log, oidc.Options{
		Issuer: "http://localhost:8300", Key: bytes.Repeat([]byte{0x42}, 32),
		Sessions: noSessions{}, Accounts: noAccounts{}, Rights: noRights{}, Logger: logger,
	})
	if err != nil {
		t.Fatal(err)
	}
	o := Options{Store: st, Clients: e.p, Audit: log, Logger: logger, Floor: pacetest.None()}
	for _, f := range opts {
		f(&o)
	}
	if e.h, err = New(o); err != nil {
		t.Fatal(err)
	}
	e.fields(allOn)
	e.member(memErika, "Erika", "Hauptstr. 1", "09111", "Chemnitz", "DE")
	e.member(memMax, "Max", "Rue de la Paix 3", "75002", "Paris", "FR")
	e.member(memNoCC, "Nora", "Am Markt 2", "01067", "Dresden", nil)
	e.member(memEmpty, "Emil", nil, "01067", "Dresden", "DE")
	return e
}

func (e *env) exec(q string, args ...any) {
	e.t.Helper()
	if _, err := e.st.DB().Exec(q, args...); err != nil {
		e.t.Fatalf("%s: %v", q, err)
	}
}

func (e *env) fields(list string) {
	e.t.Helper()
	e.exec(`UPDATE member_field_config SET fields = ? WHERE id = 1`, list)
}

func (e *env) member(id, given string, street, postal, city, country any) {
	e.t.Helper()
	e.exec(`INSERT INTO members (id, given_name, family_name, joined_on, created_at, updated_at, street, postal_code, city, country)
		VALUES (?, ?, 'Quaxel', '2020-01-01', ?, ?, ?, ?, ?, ?)`, id, given, stamp, stamp, street, postal, city, country)
}

func (e *env) pseudonym(module, member string) string { return e.p.MemberPseudonym(module, member) }

type reply struct {
	status int
	header http.Header
	raw    string
}

func (e *env) do(module, method, body string, mods ...func(*http.Request)) reply {
	e.t.Helper()
	req := httptest.NewRequest(method, Path, strings.NewReader(body))
	if module != "" {
		req = req.WithContext(oidc.WithModule(req.Context(), module))
	}
	req.Header.Set("Content-Type", "application/json")
	req.SetBasicAuth(url.QueryEscape(module), url.QueryEscape(e.secrets[module]))
	for _, m := range mods {
		m(req)
	}
	rec := httptest.NewRecorder()
	e.h.ServeHTTP(rec, req)
	return reply{rec.Code, rec.Header(), rec.Body.String()}
}

func membersBody(ps ...string) string {
	b, _ := json.Marshal(map[string][]string{"members": ps})
	return string(b)
}

type answerJSON struct {
	AddressEnabled bool `json:"address_enabled"`
	Addresses      []struct {
		Member  string
		Status  string
		Address *struct {
			Street     string  `json:"street"`
			PostalCode string  `json:"postal_code"`
			City       string  `json:"city"`
			Country    *string `json:"country"`
		}
	}
}

// ask posts ps as spenden and fails unless the answer is 200, has
// Cache-Control no-store and passes vos-address.v1.
func (e *env) ask(ps ...string) answerJSON {
	e.t.Helper()
	r := e.do("spenden", http.MethodPost, membersBody(ps...))
	if r.status != http.StatusOK || r.header.Get("Content-Type") != "application/json" || r.header.Get("Cache-Control") != "no-store" {
		e.t.Fatalf("POST: %d %v %s", r.status, r.header, r.raw)
	}
	if err := vosconform.Validate("vos-address.v1", []byte(r.raw)); err != nil {
		e.t.Fatalf("contract: %v\n%s", err, r.raw)
	}
	var a answerJSON
	if err := json.Unmarshal([]byte(r.raw), &a); err != nil {
		e.t.Fatal(err)
	}
	if len(a.Addresses) != len(ps) {
		e.t.Fatalf("%d entries for %d pseudonyms", len(a.Addresses), len(ps))
	}
	for i, p := range ps {
		if a.Addresses[i].Member != p {
			e.t.Fatalf("entry %d is %q, want %q", i, a.Addresses[i].Member, p)
		}
	}
	return a
}

func TestAddresses(t *testing.T) {
	str := func(s string) *string { return &s }
	type want struct {
		status               string
		street, postal, city string
		country              *string
	}
	unavailable := want{status: StatusUnavailable}
	for _, tc := range []struct {
		name    string
		fields  string
		member  string
		module  string // whose pseudonym; spenden if ""
		enabled bool
		want    want
	}{
		{"all four", allOn, memErika, "", true, want{StatusOK, "Hauptstr. 1", "09111", "Chemnitz", str("DE")}},
		{"other country", allOn, memMax, "", true, want{StatusOK, "Rue de la Paix 3", "75002", "Paris", str("FR")}},
		{"country empty", allOn, memNoCC, "", true, want{StatusOK, "Am Markt 2", "01067", "Dresden", nil}},
		{"country off", "city,postal_code,street", memErika, "", true, want{StatusOK, "Hauptstr. 1", "09111", "Chemnitz", nil}},
		{"street empty", allOn, memEmpty, "", true, unavailable},
		{"street off", "city,country,postal_code", memErika, "", false, unavailable},
		{"postal code off", "city,country,street", memErika, "", false, unavailable},
		{"city off", "country,postal_code,street", memErika, "", false, unavailable},
		{"all off", "", memErika, "", false, unavailable},
		{"erased member", allOn, memGone, "", true, unavailable},
		{"pseudonym of another module", allOn, memErika, "chat", true, unavailable},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := newEnv(t)
			e.fields(tc.fields)
			mod := tc.module
			if mod == "" {
				mod = "spenden"
			}
			a := e.ask(e.pseudonym(mod, tc.member))
			got := a.Addresses[0]
			if a.AddressEnabled != tc.enabled || got.Status != tc.want.status {
				t.Fatalf("enabled %v, status %q; want %v, %q", a.AddressEnabled, got.Status, tc.enabled, tc.want.status)
			}
			if tc.want.status == StatusUnavailable {
				if got.Address != nil {
					t.Fatalf("address %+v", got.Address)
				}
				return
			}
			ad := got.Address
			if ad == nil || ad.Street != tc.want.street || ad.PostalCode != tc.want.postal || ad.City != tc.want.city ||
				(ad.Country == nil) != (tc.want.country == nil) || (ad.Country != nil && *ad.Country != *tc.want.country) {
				t.Fatalf("address %+v, want %+v", ad, tc.want)
			}
		})
	}
}

// Order and length follow the request; country null is written out.
func TestAddressesOrder(t *testing.T) {
	e := newEnv(t)
	ps := []string{e.pseudonym("spenden", memNoCC), e.pseudonym("chat", memMax), e.pseudonym("spenden", memErika), e.pseudonym("spenden", memEmpty)}
	a := e.ask(ps...)
	var got []string
	for _, x := range a.Addresses {
		got = append(got, x.Status)
	}
	if strings.Join(got, ",") != "ok,unavailable,ok,unavailable" {
		t.Fatalf("statuses %v", got)
	}
	r := e.do("spenden", http.MethodPost, membersBody(ps[0]))
	if !strings.Contains(r.raw, `"country":null`) || !strings.Contains(r.raw, `"address_enabled":true`) {
		t.Fatalf("answer %s", r.raw)
	}
	r = e.do("spenden", http.MethodPost, membersBody(ps[1]))
	if !strings.Contains(r.raw, `"address":null`) {
		t.Fatalf("answer %s", r.raw)
	}
}

func TestErrors(t *testing.T) {
	ok := strings.Repeat("A", 43)
	many := make([]string, MaxMembers+1)
	for i := range many {
		many[i] = strings.Repeat("A", 40) + string(rune('A'+i/26)) + string(rune('a'+i%26)) + "x"
	}
	ctJSON := func(ct string) func(*http.Request) { return func(r *http.Request) { r.Header.Set("Content-Type", ct) } }
	noModule := func(r *http.Request) { *r = *r.WithContext(context.Background()) }
	for _, tc := range []struct {
		name   string
		module string
		method string
		body   string
		mods   []func(*http.Request)
		status int
		want   string
		allow  string
	}{
		{"no JSON", "spenden", "POST", `members`, nil, 400, `{"error":"invalid_body"}`, ""},
		{"unknown field", "spenden", "POST", `{"members":["` + ok + `"],"names":true}`, nil, 400, `{"error":"invalid_body"}`, ""},
		{"text after the object", "spenden", "POST", `{"members":["` + ok + `"]} {}`, nil, 400, `{"error":"invalid_body"}`, ""},
		{"wrong type", "spenden", "POST", `{"members":"` + ok + `"}`, nil, 400, `{"error":"invalid_body"}`, ""},
		{"empty", "spenden", "POST", `{"members":[]}`, nil, 400, `{"error":"invalid","fields":{"members":"required"}}`, ""},
		{"missing", "spenden", "POST", `{}`, nil, 400, `{"error":"invalid","fields":{"members":"required"}}`, ""},
		{"too many", "spenden", "POST", membersBody(many...), nil, 400, `{"error":"invalid","fields":{"members":"too_many"}}`, ""},
		{"pattern", "spenden", "POST", membersBody(ok, "kurz"), nil, 400, `{"error":"invalid","fields":{"members":"invalid"}}`, ""},
		{"member ID", "spenden", "POST", membersBody(memErika), nil, 400, `{"error":"invalid","fields":{"members":"invalid"}}`, ""},
		{"duplicate", "spenden", "POST", membersBody(ok, ok), nil, 400, `{"error":"invalid","fields":{"members":"duplicate"}}`, ""},
		{"no credentials", "spenden", "POST", membersBody(ok), []func(*http.Request){func(r *http.Request) { r.Header.Del("Authorization") }}, 401, `{"error":"invalid_client"}`, ""},
		{"wrong secret", "spenden", "POST", membersBody(ok), []func(*http.Request){func(r *http.Request) { r.SetBasicAuth("spenden", "falsch") }}, 401, `{"error":"invalid_client"}`, ""},
		{"no permission", "kasse", "POST", membersBody(ok), nil, 403, `{"error":"forbidden","rights":["core.register.address"]}`, ""},
		{"consent without permission", "chat", "POST", membersBody(ok), nil, 403, `{"error":"forbidden","rights":["core.register.address"]}`, ""},
		{"permission without consent", "nozust", "POST", membersBody(ok), nil, 403, `{"error":"forbidden","rights":["core.register.address"]}`, ""},
		{"not over the back channel", "spenden", "POST", membersBody(ok), []func(*http.Request){noModule}, 404, `{"error":"not_found"}`, ""},
		{"GET", "spenden", "GET", "", nil, 405, "", "POST"},
		{"HEAD", "spenden", "HEAD", "", nil, 405, "", "POST"},
		{"PUT", "spenden", "PUT", membersBody(ok), nil, 405, "", "POST"},
		{"too large", "spenden", "POST", `{"members":["` + strings.Repeat("A", maxBody) + `"]}`, nil, 413, `{"error":"too_large"}`, ""},
		{"not JSON", "spenden", "POST", membersBody(ok), []func(*http.Request){ctJSON("text/plain")}, 415, `{"error":"unsupported_media_type"}`, ""},
		{"no content type", "spenden", "POST", membersBody(ok), []func(*http.Request){func(r *http.Request) { r.Header.Del("Content-Type") }}, 415, `{"error":"unsupported_media_type"}`, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := newEnv(t)
			r := e.do(tc.module, tc.method, tc.body, tc.mods...)
			if r.status != tc.status || (tc.want != "" && strings.TrimSpace(r.raw) != tc.want) {
				t.Fatalf("%d %s, want %d %s", r.status, r.raw, tc.status, tc.want)
			}
			if r.header.Get("Allow") != tc.allow || r.header.Get("Cache-Control") != "no-store" {
				t.Fatalf("headers %v", r.header)
			}
			if n := e.reads(); n != 0 {
				t.Fatalf("%d audit entries", n)
			}
		})
	}
	// Another path below the prefix is 404 too.
	e := newEnv(t)
	req := httptest.NewRequest(http.MethodPost, Path+"/x", strings.NewReader(membersBody(ok)))
	req = req.WithContext(oidc.WithModule(req.Context(), "spenden"))
	rec := httptest.NewRecorder()
	e.h.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("other path: %d", rec.Code)
	}
}

func (e *env) reads() int {
	e.t.Helper()
	recs, err := e.log.List(context.Background(), audit.Filter{Action: ActionRead})
	if err != nil {
		e.t.Fatal(err)
	}
	return len(recs)
}

// One entry per answered request, with counts only; neither it nor the
// logs name a pseudonym, a name or a value of an address.
func TestAuditAndLogs(t *testing.T) {
	e := newEnv(t)
	ps := []string{e.pseudonym("spenden", memErika), e.pseudonym("spenden", memEmpty), e.pseudonym("chat", memMax)}
	e.ask(ps...)
	recs, err := e.log.List(context.Background(), audit.Filter{Action: ActionRead})
	if err != nil || len(recs) != 1 {
		t.Fatalf("%v %v", recs, err)
	}
	r := recs[0]
	if r.Actor != (audit.Actor{Type: audit.ActorModule, ID: "spenden"}) || r.Target != (audit.Target{Type: "module", ID: "spenden"}) ||
		len(r.Details) != 2 || r.Details["requested"] != "3" || r.Details["delivered"] != "1" {
		t.Fatalf("entry %+v", r)
	}
	// Refused requests leave the logs as clean.
	e.do("spenden", http.MethodPost, membersBody(ps[0], ps[0]))
	e.do("nozust", http.MethodPost, membersBody(ps[0]))
	details, _ := json.Marshal(r.Details)
	for _, secret := range append(ps, memErika, memMax, memEmpty, "Erika", "Quaxel", "Hauptstr", "09111", "Chemnitz", "Paris", "75002") {
		if strings.Contains(e.logs.String(), secret) || strings.Contains(string(details), secret) {
			t.Errorf("%q in logs or audit details:\n%s\n%s", secret, e.logs, details)
		}
	}
	if !strings.Contains(e.logs.String(), "addresses served") {
		t.Fatalf("logs %s", e.logs)
	}
}

// Without the audit entry no address goes out.
func TestAuditFails(t *testing.T) {
	e := newEnv(t, func(o *Options) { o.Audit = failingAudit{} })
	r := e.do("spenden", http.MethodPost, membersBody(e.pseudonym("spenden", memErika)))
	if r.status != http.StatusInternalServerError || strings.Contains(r.raw, "Chemnitz") {
		t.Fatalf("%d %s", r.status, r.raw)
	}
}

// Every authenticated answer, refused or served, waits for the floor
// once before its first byte; a request before the client check does not.
func TestPace(t *testing.T) {
	rec := &pacetest.Recorder{}
	e := newEnv(t, func(o *Options) { o.Floor = rec.Floor() })
	e.h = rec.Wrap(e.h)
	p := e.pseudonym("spenden", memErika)
	for _, c := range []struct {
		module, body string
		floor        bool
	}{
		{"spenden", membersBody(p), true},
		{"spenden", membersBody(strings.Repeat("B", 43)), true},
		{"nozust", membersBody(p), true},
		{"spenden", `{}`, true},
	} {
		rec.Reset()
		e.do(c.module, http.MethodPost, c.body)
		if err := rec.CheckOnce(); err != nil {
			t.Errorf("%s %s: %v", c.module, c.body, err)
		}
	}
	rec.Reset()
	e.do("spenden", http.MethodGet, "")
	if err := rec.CheckNone(); err != nil {
		t.Error(err)
	}
	if pace.Module <= 0 {
		t.Fatal("no floor")
	}
}

func TestTooLargeCloses(t *testing.T) {
	e := newEnv(t)
	back := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		e.h.ServeHTTP(w, r.WithContext(oidc.WithModule(r.Context(), "spenden")))
	})
	pacetest.CheckTooLargeCloses(t, back, http.MethodPost, Path, maxBody, func(r *http.Request) {
		r.SetBasicAuth("spenden", url.QueryEscape(e.secrets["spenden"]))
	})
}

// The consent goes with the client of the module, however it goes.
func TestConsentGoesWithClient(t *testing.T) {
	e := newEnv(t)
	if err := oidc.RemoveClient(context.Background(), e.st, e.log, audit.Actor{Type: audit.ActorSystem, ID: "cli"}, "spenden"); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := e.st.DB().QueryRow(`SELECT COUNT(*) FROM module_address_consents`).Scan(&n); err != nil || n != 1 {
		t.Fatalf("%d rows left (%v), want only chat's", n, err)
	}
}
