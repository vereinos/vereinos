package oidc

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/vereinos/vereinos/core/internal/access"
)

// hostRights is a Rights whose rights change while a test runs: accMember
// hosts accGuest, hostsErr fails GuestHosts.
type hostRights struct {
	mu       sync.Mutex
	m        map[string][]access.Right
	hostsErr error
}

func (h *hostRights) HasRight(_ context.Context, id string, r access.Right) (bool, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	return slices.Contains(h.m[id], r), nil
}

func (h *hostRights) Guest(_ context.Context, id string) (bool, error) { return id == accGuest, nil }

func (h *hostRights) GuestHosts(_ context.Context, id string) ([]string, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.hostsErr != nil {
		return nil, h.hostsErr
	}
	if id == accGuest {
		return []string{accMember}, nil
	}
	return []string{}, nil
}

func (h *hostRights) set(id string, rights ...access.Right) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.m[id] = rights
}

// newGuestEnv is newEnv with the guest account accGuest, imkerei with the
// confirmed guest right imkerei.helfen in its stored manifest, kasse
// without guest rights, and accMember holding imkerei.staende.lesen.
func newGuestEnv(t *testing.T) (*env, *hostRights) {
	t.Helper()
	e := newEnv(t)
	if _, err := e.st.DB().Exec(`INSERT INTO accounts (id, display_name, created_at, kind) VALUES (?, 'Tom', '2026-10-01T08:00:00Z', 'guest')`, accGuest); err != nil {
		t.Fatal(err)
	}
	m := testManifest("imkerei", "imkerei.staende.lesen", "imkerei.staende.schreiben", "imkerei.helfen")
	m.Provides.GuestRights = []string{"imkerei.helfen"}
	e.setClient(m, imkereiRedirect)
	r := &hostRights{m: map[string][]access.Right{
		accMember: {"imkerei.staende.lesen", "kasse.buchen"},
		// What a guest might hold by mistake never reaches a module.
		accGuest: {"imkerei.staende.lesen", access.MembersRead},
	}}
	e.rights = r
	e.restart(testKey)
	return e, r
}

// guestAuthorize calls the authorize endpoint as the signed-in guest.
func (e *env) guestAuthorize(q url.Values) *httptest.ResponseRecorder {
	r := httptest.NewRequest("GET", AuthorizePath+"?"+q.Encode(), nil)
	r.Header.Set("X-Test-Guest", "1")
	r.Header.Set("Accept", "text/html")
	return e.serve(r)
}

// guestCode returns a code of accGuest for imkerei.
func (e *env) guestCode(prompt string) string {
	e.t.Helper()
	q := authParams("imkerei")
	if prompt != "" {
		q.Set("prompt", prompt)
	}
	got := e.redirected(e.guestAuthorize(q), imkereiRedirect)
	if got.Get("code") == "" || got.Has("error") || got.Get("state") != "st-1" {
		e.t.Fatalf("redirect query = %v", got)
	}
	return got.Get("code")
}

// A guest with an effective guest right gets a code for its own account,
// with prompt=none as well, and the claims name only its guest rights and
// vos_guest; auth_time is the start of its device session.
func TestGuestSignsIn(t *testing.T) {
	e, _ := newGuestEnv(t)
	for _, prompt := range []string{"", "none"} {
		code := e.guestCode(prompt)
		rec := e.postToken(tokenForm("imkerei", code), "imkerei", e.secrets["imkerei"])
		if rec.Code != http.StatusOK {
			t.Fatalf("prompt %q: token %d %s", prompt, rec.Code, rec.Body)
		}
		var tr tokenResponse
		if err := json.Unmarshal(rec.Body.Bytes(), &tr); err != nil {
			t.Fatal(err)
		}
		_, idt := e.verifyIDToken(tr.IDToken)
		if idt["vos_guest"] != true || idt["name"] != "Tom" || idt["auth_time"] != float64(signedIn.Unix()) {
			t.Fatalf("id_token = %v", idt)
		}
		if got := idt["vos_rights"].([]any); len(got) != 1 || got[0] != "imkerei.helfen" {
			t.Fatalf("vos_rights = %v, want only the guest right", got)
		}
		ui := e.userinfo("GET", tr.AccessToken)
		claims := decodeJSON(t, ui.Body)
		if ui.Code != http.StatusOK || claims["vos_guest"] != true || claims["sub"] != idt["sub"] || len(claims["vos_rights"].([]any)) != 1 {
			t.Fatalf("userinfo %d %v", ui.Code, claims)
		}
	}
	// The code belongs to the guest account.
	var n int
	if err := e.st.DB().QueryRow(`SELECT COUNT(*) FROM oidc_tokens WHERE account_id = ?`, accGuest).Scan(&n); err != nil || n != 2 {
		t.Fatalf("tokens of the guest = %d, %v", n, err)
	}
	// A member gets no vos_guest.
	tr := e.exchange(accMember, "imkerei")
	if _, idt := e.verifyIDToken(tr.IDToken); idt["vos_guest"] != nil {
		t.Fatalf("member id_token carries vos_guest: %v", idt)
	}
	if ui := decodeJSON(t, e.userinfo("GET", tr.AccessToken).Body); ui["vos_guest"] != nil {
		t.Fatalf("member userinfo carries vos_guest: %v", ui)
	}
}

// Without an effective guest right, in a module without stored guest
// rights or when the check fails, a guest gets the error page: 403
// guest_not_allowed, no Location, no code.
func TestGuestNotAllowed(t *testing.T) {
	for _, tc := range []struct {
		name   string
		client string
		setup  func(*env, *hostRights)
	}{
		{"host without a member right", "imkerei", func(_ *env, r *hostRights) { r.set(accMember, "imkerei.helfen") }},
		{"module without guest rights", "kasse", nil},
		{"error of the rights service", "imkerei", func(_ *env, r *hostRights) { r.hostsErr = errors.New("db gone") }},
		{"guest rights only in the catalog", "imkerei", func(e *env, _ *hostRights) {
			// An update the administration has not agreed to yet: the
			// stored manifest keeps the version without guest rights.
			e.setClient(testManifest("imkerei", "imkerei.staende.lesen", "imkerei.staende.schreiben", "imkerei.helfen"), imkereiRedirect)
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e, r := newGuestEnv(t)
			if tc.setup != nil {
				tc.setup(e, r)
			}
			for _, prompt := range []string{"", "none"} {
				q := authParams(tc.client)
				if prompt != "" {
					q.Set("prompt", prompt)
				}
				rec := e.guestAuthorize(q)
				if rec.Code != http.StatusForbidden || rec.Header().Get("Location") != "" || !strings.Contains(rec.Body.String(), "guest_not_allowed") {
					t.Fatalf("prompt %q: %d %q %s", prompt, rec.Code, rec.Header().Get("Location"), rec.Body)
				}
			}
			if n := e.count("oidc_codes"); n != 0 {
				t.Fatalf("codes = %d", n)
			}
			if strings.Contains(e.logs.String(), accGuest) {
				t.Fatalf("the logs name the guest: %s", e.logs)
			}
		})
	}
}

// The host loses the module right between code and token: the token
// endpoint refuses with invalid_grant. After a token, UserInfo refuses
// with 401 once the host lost the right.
func TestGuestLosesRights(t *testing.T) {
	e, r := newGuestEnv(t)
	code := e.guestCode("")
	r.set(accMember)
	rec := e.postToken(tokenForm("imkerei", code), "imkerei", e.secrets["imkerei"])
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "invalid_grant") {
		t.Fatalf("token: %d %s", rec.Code, rec.Body)
	}

	r.set(accMember, "imkerei.staende.lesen")
	rec = e.postToken(tokenForm("imkerei", e.guestCode("")), "imkerei", e.secrets["imkerei"])
	var tr tokenResponse
	if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &tr) != nil {
		t.Fatalf("token: %d %s", rec.Code, rec.Body)
	}
	if ui := e.userinfo("GET", tr.AccessToken); ui.Code != http.StatusOK {
		t.Fatalf("userinfo: %d %s", ui.Code, ui.Body)
	}
	r.set(accMember)
	if ui := e.userinfo("GET", tr.AccessToken); ui.Code != http.StatusUnauthorized {
		t.Fatalf("userinfo after the host lost the right: %d %s", ui.Code, ui.Body)
	}
}

// A failure of the rights check at the token endpoint is a server error,
// never claims without the check.
func TestGuestClaimsError(t *testing.T) {
	e, r := newGuestEnv(t)
	code := e.guestCode("")
	r.hostsErr = errors.New("db gone")
	rec := e.postToken(tokenForm("imkerei", code), "imkerei", e.secrets["imkerei"])
	if rec.Code != http.StatusInternalServerError || strings.Contains(rec.Body.String(), "id_token") {
		t.Fatalf("token: %d %s", rec.Code, rec.Body)
	}
}
