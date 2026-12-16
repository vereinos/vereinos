package club

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/vereinos/vereinos/core/internal/access"
	"github.com/vereinos/vereinos/core/internal/audit"
	"github.com/vereinos/vereinos/core/internal/store/storetest"
)

// fakeAuth records the rights it was asked for and answers with err or
// principal.
type fakeAuth struct {
	err       error
	principal access.Principal
	rights    []access.Right
}

func (f *fakeAuth) Authorize(_ *http.Request, right access.Right) (access.Principal, error) {
	f.rights = append(f.rights, right)
	if f.err != nil {
		return access.Principal{}, f.err
	}
	return f.principal, nil
}

type fixture struct {
	t    *testing.T
	svc  *Service
	log  *audit.Log
	auth *fakeAuth
	h    http.Handler
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	st := storetest.New(t)
	log, err := audit.New(st, audit.Options{Key: make([]byte, audit.KeySize)})
	if err != nil {
		t.Fatal(err)
	}
	svc, err := New(st, log)
	if err != nil {
		t.Fatal(err)
	}
	auth := &fakeAuth{principal: access.Principal{ID: "acc-1"}}
	h, err := NewHandler(svc, auth)
	if err != nil {
		t.Fatal(err)
	}
	return &fixture{t: t, svc: svc, log: log, auth: auth, h: h}
}

func (f *fixture) do(method, path, body string) *httptest.ResponseRecorder {
	f.t.Helper()
	var r io.Reader
	if body != "" {
		r = strings.NewReader(body)
	}
	req := httptest.NewRequest(method, path, r)
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	rec := httptest.NewRecorder()
	f.h.ServeHTTP(rec, req)
	return rec
}

func (f *fixture) entries(action string) []audit.Record {
	f.t.Helper()
	recs, err := f.log.List(context.Background(), audit.Filter{Action: action})
	if err != nil {
		f.t.Fatal(err)
	}
	return recs
}

func TestNewNeedsStoreAndLog(t *testing.T) {
	if _, err := New(nil, nil); err == nil {
		t.Fatal("New(nil, nil) = nil error")
	}
	f := newFixture(t)
	if h, err := NewHandler(f.svc, nil); err == nil || h != nil {
		t.Fatalf("NewHandler(svc, nil) = %v, %v", h, err)
	}
	if h, err := NewHandler(nil, access.DenyAll{}); err == nil || h != nil {
		t.Fatalf("NewHandler(nil, DenyAll) = %v, %v", h, err)
	}
}

// A fresh database: unnamed club, default colour, wizard open at step 0.
// GET of the club needs no sign-in.
func TestFreshState(t *testing.T) {
	f := newFixture(t)
	f.auth.err = access.ErrUnauthenticated
	rec := f.do("GET", Prefix, "")
	if rec.Code != 200 || strings.TrimSpace(rec.Body.String()) != `{"name":"","color":null,"guests_enabled":false}` {
		t.Fatalf("GET club = %d %s", rec.Code, rec.Body)
	}
	if rec.Header().Get("Cache-Control") != "no-store" || rec.Header().Get("Content-Type") != "application/json" {
		t.Fatalf("headers = %v", rec.Header())
	}
	if len(f.auth.rights) != 0 {
		t.Fatalf("GET club asked for rights %v", f.auth.rights)
	}
	f.auth.err = nil
	rec = f.do("GET", Prefix+"/wizard", "")
	if rec.Code != 200 || strings.TrimSpace(rec.Body.String()) != `{"state":"open","step":0}` {
		t.Fatalf("GET wizard = %d %s", rec.Code, rec.Body)
	}
}

func TestPutClub(t *testing.T) {
	cases := []struct {
		name     string
		body     string
		want     int
		wantBody string
	}{
		{"name and colour", `{"name":" TSV Musterstadt 1890 e. V. ","color":"#1E6B52"}`, 200, `{"name":"TSV Musterstadt 1890 e. V.","color":"#1e6b52","guests_enabled":false}`},
		{"default colour", `{"name":"TSV","color":null}`, 200, `{"name":"TSV","color":null,"guests_enabled":false}`},
		{"colour left out", `{"name":"TSV"}`, 200, `{"name":"TSV","color":null,"guests_enabled":false}`},
		{"100 characters", `{"name":"` + strings.Repeat("ä", 100) + `","color":null}`, 200, `"name":"` + strings.Repeat("ä", 100) + `"`},
		{"empty name", `{"name":"","color":"#1e6b52"}`, 400, `{"error":"invalid","fields":{"name":"required"}}`},
		{"blank name", `{"name":"   ","color":null}`, 400, `{"error":"invalid","fields":{"name":"required"}}`},
		{"name missing", `{"color":null}`, 400, `{"error":"invalid","fields":{"name":"required"}}`},
		{"101 characters", `{"name":"` + strings.Repeat("x", 101) + `","color":null}`, 400, `{"error":"invalid","fields":{"name":"too_long"}}`},
		{"control character", `{"name":"TSV\u0007","color":null}`, 400, `{"error":"invalid","fields":{"name":"invalid_chars"}}`},
		{"line break", `{"name":"TSV\nMusterstadt","color":null}`, 400, `{"error":"invalid","fields":{"name":"invalid_chars"}}`},
		{"zero width space", `{"name":"TSV​","color":null}`, 400, `{"error":"invalid","fields":{"name":"invalid_chars"}}`},
		{"colour name", `{"name":"TSV","color":"red"}`, 400, `{"error":"invalid","fields":{"color":"invalid"}}`},
		{"short colour", `{"name":"TSV","color":"#12345"}`, 400, `{"error":"invalid","fields":{"color":"invalid"}}`},
		{"colour without #", `{"name":"TSV","color":"1e6b52"}`, 400, `{"error":"invalid","fields":{"color":"invalid"}}`},
		{"css injection", `{"name":"TSV","color":"#123456;}"}`, 400, `{"error":"invalid","fields":{"color":"invalid"}}`},
		{"empty colour", `{"name":"TSV","color":""}`, 400, `{"error":"invalid","fields":{"color":"invalid"}}`},
		{"both invalid", `{"name":"","color":"red"}`, 400, `{"error":"invalid","fields":{"color":"invalid","name":"required"}}`},
		{"unknown field", `{"name":"TSV","logo":"x"}`, 400, `{"error":"invalid_body"}`},
		{"wrong type", `{"name":1}`, 400, `{"error":"invalid_body"}`},
		{"too large", `{"name":"` + strings.Repeat("x", 5<<10) + `"}`, 413, `{"error":"too_large"}`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t)
			rec := f.do("PUT", Prefix, tc.body)
			if rec.Code != tc.want || !strings.Contains(rec.Body.String(), tc.wantBody) {
				t.Fatalf("PUT = %d %s, want %d with %s", rec.Code, rec.Body, tc.want, tc.wantBody)
			}
			if got := f.auth.rights; len(got) != 1 || got[0] != access.ClubWrite {
				t.Fatalf("asked for rights %v, want [core.club.write]", got)
			}
			if tc.want != 200 {
				if rec := f.do("GET", Prefix, ""); strings.TrimSpace(rec.Body.String()) != `{"name":"","color":null,"guests_enabled":false}` {
					t.Fatalf("refused PUT changed the club: %s", rec.Body)
				}
				if n := len(f.entries(ActionUpdate)); n != 0 {
					t.Fatalf("refused PUT wrote %d audit entries", n)
				}
			}
		})
	}
}

func TestPutNeedsRight(t *testing.T) {
	for _, tc := range []struct {
		err  error
		want int
		body string
	}{
		{access.ErrUnauthenticated, 401, `{"error":"unauthenticated"}`},
		{access.ErrForbidden, 403, `{"error":"forbidden"}`},
		{errors.New("db down"), 500, `{"error":"internal"}`},
	} {
		f := newFixture(t)
		f.auth.err = tc.err
		for _, r := range []struct{ method, path, body string }{
			{"PUT", Prefix, `{"name":"TSV","color":"#1e6b52"}`},
			{"PUT", Prefix, `kaputt`},
			{"GET", Prefix + "/wizard", ""},
			{"PUT", Prefix + "/wizard", `{"state":"done","step":2}`},
		} {
			rec := f.do(r.method, r.path, r.body)
			if rec.Code != tc.want || strings.TrimSpace(rec.Body.String()) != tc.body {
				t.Errorf("%v: %s %s = %d %s, want %d", tc.err, r.method, r.path, rec.Code, rec.Body, tc.want)
			}
		}
		c, _ := f.svc.Get(context.Background())
		w, _ := f.svc.Wizard(context.Background())
		if c != (Club{}) || w != (Wizard{State: WizardOpen}) {
			t.Fatalf("denied requests changed %+v %+v", c, w)
		}
	}
}

// A change writes exactly one club.update with the acting account and the
// changed fields, never the name; a PUT that changes nothing and the
// wizard write none.
func TestPutClubAudit(t *testing.T) {
	f := newFixture(t)
	if rec := f.do("PUT", Prefix, `{"name":"TSV Musterstadt","color":"#1e6b52"}`); rec.Code != 200 {
		t.Fatalf("PUT = %d %s", rec.Code, rec.Body)
	}
	recs := f.entries(ActionUpdate)
	if len(recs) != 1 {
		t.Fatalf("entries = %d, want 1", len(recs))
	}
	e := recs[0]
	if e.Actor != (audit.Actor{Type: audit.ActorUser, ID: "acc-1"}) || e.Target != (audit.Target{Type: "club", ID: "club"}) || e.Details["fields"] != "name,color" {
		t.Fatalf("entry = %+v", e)
	}
	for _, v := range e.Details {
		if strings.Contains(v, "Musterstadt") {
			t.Fatalf("entry holds the name: %+v", e.Details)
		}
	}

	f.do("PUT", Prefix, `{"name":"TSV Musterstadt","color":"#1E6B52"}`)
	if n := len(f.entries(ActionUpdate)); n != 1 {
		t.Fatalf("unchanged PUT: entries = %d, want 1", n)
	}
	f.do("PUT", Prefix, `{"name":"TSV Musterstadt","color":null}`)
	if recs := f.entries(ActionUpdate); len(recs) != 2 || recs[0].Details["fields"] != "color" {
		t.Fatalf("colour change: %+v", recs)
	}

	all, err := f.log.List(context.Background(), audit.Filter{})
	if err != nil {
		t.Fatal(err)
	}
	if rec := f.do("PUT", Prefix+"/wizard", `{"state":"later","step":1}`); rec.Code != 200 {
		t.Fatalf("PUT wizard = %d %s", rec.Code, rec.Body)
	}
	after, err := f.log.List(context.Background(), audit.Filter{})
	if err != nil {
		t.Fatal(err)
	}
	if len(after) != len(all) {
		t.Fatalf("PUT wizard wrote %d audit entries", len(after)-len(all))
	}
}

func TestPutWizard(t *testing.T) {
	cases := []struct {
		name     string
		body     string
		want     int
		wantBody string
	}{
		{"later", `{"state":"later","step":1}`, 200, `{"state":"later","step":1}`},
		{"dismissed", `{"state":"dismissed","step":0}`, 200, `{"state":"dismissed","step":0}`},
		{"done", `{"state":"done","step":3}`, 200, `{"state":"done","step":3}`},
		{"step of the person resumes at the club", `{"state":"later","step":2}`, 200, `{"state":"later","step":1}`},
		{"last step", `{"state":"later","step":4}`, 200, `{"state":"later","step":4}`},
		{"open", `{"state":"open","step":0}`, 200, `{"state":"open","step":0}`},
		{"unknown state", `{"state":"closed","step":0}`, 400, `{"error":"invalid","fields":{"state":"invalid"}}`},
		{"empty state", `{"state":"","step":0}`, 400, `{"error":"invalid","fields":{"state":"invalid"}}`},
		{"step too high", `{"state":"later","step":5}`, 400, `{"error":"invalid","fields":{"step":"invalid"}}`},
		{"negative step", `{"state":"later","step":-1}`, 400, `{"error":"invalid","fields":{"step":"invalid"}}`},
		{"both invalid", `{"state":"x","step":9}`, 400, `{"error":"invalid","fields":{"state":"invalid","step":"invalid"}}`},
		{"missing", `{}`, 400, `{"error":"invalid","fields":{"state":"required","step":"required"}}`},
		{"fractional step", `{"state":"later","step":1.5}`, 400, `{"error":"invalid_body"}`},
		{"unknown field", `{"state":"later","step":1,"x":1}`, 400, `{"error":"invalid_body"}`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t)
			rec := f.do("PUT", Prefix+"/wizard", tc.body)
			if rec.Code != tc.want || !strings.Contains(rec.Body.String(), tc.wantBody) {
				t.Fatalf("PUT = %d %s, want %d with %s", rec.Code, rec.Body, tc.want, tc.wantBody)
			}
			got := f.do("GET", Prefix+"/wizard", "")
			want := tc.wantBody
			if tc.want != 200 {
				want = `{"state":"open","step":0}`
			}
			if strings.TrimSpace(got.Body.String()) != want {
				t.Fatalf("GET wizard = %s, want %s", got.Body, want)
			}
		})
	}
}

func TestRejectsOtherContentTypes(t *testing.T) {
	f := newFixture(t)
	for _, ct := range []string{"", "text/plain", "application/x-www-form-urlencoded"} {
		req := httptest.NewRequest("PUT", Prefix, strings.NewReader(`{"name":"TSV"}`))
		if ct != "" {
			req.Header.Set("Content-Type", ct)
		}
		rec := httptest.NewRecorder()
		f.h.ServeHTTP(rec, req)
		if rec.Code != http.StatusUnsupportedMediaType {
			t.Errorf("Content-Type %q: %d", ct, rec.Code)
		}
	}
	if rec := f.do("DELETE", Prefix, ""); rec.Code != http.StatusMethodNotAllowed {
		t.Errorf("DELETE = %d, want 405", rec.Code)
	}
	if rec := f.do("GET", Prefix+"/other", ""); rec.Code != http.StatusNotFound {
		t.Errorf("GET other = %d, want 404", rec.Code)
	}
}

// wizard_step keeps 0 to 3 (language, club, domain, security): a step
// stored before the person step came keeps its meaning.
func TestStoredSteps(t *testing.T) {
	for _, tc := range []struct{ stored, api int }{{0, 0}, {1, 1}, {2, 3}, {3, 4}} {
		if got := apiStep(tc.stored); got != tc.api {
			t.Errorf("apiStep(%d) = %d, want %d", tc.stored, got, tc.api)
		}
		if got := storedStep(tc.api); got != tc.stored {
			t.Errorf("storedStep(%d) = %d, want %d", tc.api, got, tc.stored)
		}
	}
	if got := storedStep(stepPerson); got != 1 {
		t.Errorf("storedStep(stepPerson) = %d, want 1", got)
	}
}

// The switch for guests: off by default, set alone or with name and colour,
// recorded with its new state; without the right nothing changes.
func TestGuestsEnabled(t *testing.T) {
	f := newFixture(t)
	rec := f.do("PUT", Prefix, `{"guests_enabled":true}`)
	if rec.Code != 200 || strings.TrimSpace(rec.Body.String()) != `{"name":"","color":null,"guests_enabled":true}` {
		t.Fatalf("PUT guests = %d %s", rec.Code, rec.Body)
	}
	if got := f.auth.rights; len(got) != 1 || got[0] != access.ClubWrite {
		t.Fatalf("asked for rights %v", got)
	}
	// The same state again records nothing; name and switch together.
	f.do("PUT", Prefix, `{"guests_enabled":true}`)
	rec = f.do("PUT", Prefix, `{"name":"TSV","guests_enabled":false}`)
	if rec.Code != 200 || strings.TrimSpace(rec.Body.String()) != `{"name":"TSV","color":null,"guests_enabled":false}` {
		t.Fatalf("PUT both = %d %s", rec.Code, rec.Body)
	}
	if n := len(f.entries(ActionGuests)); n != 2 {
		t.Fatalf("%d club.guests entries, want 2", n)
	}
	// An invalid name changes the switch neither.
	if rec := f.do("PUT", Prefix, `{"name":"","guests_enabled":true}`); rec.Code != 400 {
		t.Fatalf("PUT invalid = %d", rec.Code)
	}
	if c, err := f.svc.Get(t.Context()); err != nil || c.GuestsEnabled {
		t.Fatalf("after refused PUT: %+v %v", c, err)
	}
	f.auth.err = access.Forbidden(access.ClubWrite)
	if rec := f.do("PUT", Prefix, `{"guests_enabled":true}`); rec.Code != 403 {
		t.Fatalf("PUT without right = %d", rec.Code)
	}
}
