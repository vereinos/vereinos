package main

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/vereinos/vereinos/core/internal/audit"
	"github.com/vereinos/vereinos/core/internal/auth"
	"github.com/vereinos/vereinos/core/internal/members"
	"github.com/vereinos/vereinos/core/internal/oidc"
	"github.com/vereinos/vereinos/core/internal/roles"
	"github.com/vereinos/vereinos/core/internal/store/storetest"
)

// signInRemember signs b in with its passkey and "stay signed in".
func (b *browser) signInRemember() reply {
	b.t.Helper()
	r := b.want(b.do("POST", auth.Prefix+"/login/begin", nil), http.StatusOK)
	opts, err := json.Marshal(r.body["options"])
	if err != nil {
		b.t.Fatal(err)
	}
	cred, err := b.key.Get(opts)
	if err != nil {
		b.t.Fatal(err)
	}
	return b.want(b.do("POST", auth.Prefix+"/login/finish", map[string]any{"ceremony": r.str("ceremony"), "credential": json.RawMessage(cred), "remember": true},
		func(r *http.Request) {
			r.Header.Set("User-Agent", "Mozilla/5.0 (iPhone; CPU iPhone OS 18_1 like Mac OS X) Version/18.1 Mobile/15E148 Safari/604.1")
		}), http.StatusOK)
}

// Acceptance 5 with the real roles and members: a device session older
// than auth.ReauthWindow may not change roles, lock an account or erase a
// member until it confirms again.
func TestDeviceSessionNeedsFreshConfirmation(t *testing.T) {
	c, h, code := newWiredCore(t, storetest.New(t))
	admin := newBrowser(t, h)
	admin.setup(code)
	_, kID, _ := invited(t, h, admin, "Klaus")
	_, lID, _ := invited(t, h, admin, "Lena")
	_, _, annaMember := invited(t, h, admin, "Anna")

	phone := newBrowser(t, h)
	phone.key = admin.key
	phone.signInRemember()
	if _, err := c.st.DB().Exec(`UPDATE sessions SET verified_at = ? WHERE remember = 1`,
		time.Now().Add(-auth.ReauthWindow-time.Minute).UTC().Format(time.RFC3339)); err != nil {
		t.Fatal(err)
	}
	for _, req := range []struct{ method, path string }{
		{"PUT", roles.Prefix + "/admin/principals/" + kID},
		{"POST", auth.AccountsPrefix + "/" + lID + "/lock"},
		{"POST", members.Prefix + "/" + annaMember + "/erase"},
	} {
		if r := phone.do(req.method, req.path, nil); r.status != http.StatusForbidden || r.str("error") != "reauth_required" {
			t.Fatalf("%s %s with a stale device session = %d %v", req.method, req.path, r.status, r.body)
		}
	}
	phone.want(phone.ceremony("reauth", nil), http.StatusOK)
	phone.want(phone.do("PUT", roles.Prefix+"/admin/principals/"+kID, nil), http.StatusNoContent)
	phone.want(phone.do("POST", auth.AccountsPrefix+"/"+lID+"/lock", nil), http.StatusOK)
	phone.want(phone.do("POST", members.Prefix+"/"+annaMember+"/erase", nil), http.StatusOK)
}

// Acceptance 6 through the real handler: RotateCookies is wired, an old
// token after the grace ends the session and is recorded.
func TestDeviceSessionRotationThroughHandler(t *testing.T) {
	ctx := context.Background()
	c, h, code := newWiredCore(t, storetest.New(t))
	admin := newBrowser(t, h)
	adminID := admin.setup(code)
	phone := newBrowser(t, h)
	phone.key = admin.key
	r := phone.signInRemember()
	if r.str("expires_at") == "" {
		t.Fatalf("sign-in answer = %v", r.body)
	}
	old := *phone.cookie

	list := phone.want(phone.do("GET", auth.Prefix+"/sessions", nil), http.StatusOK)
	var device map[string]any
	for _, s := range list.body["sessions"].([]any) {
		if m := s.(map[string]any); m["current"] == true {
			device = m
		}
	}
	if device["device_name"] != "iPhone · Safari" || device["remember"] != true {
		t.Fatalf("device entry = %v", device)
	}

	if _, err := c.st.DB().Exec(`UPDATE sessions SET rotated_at = ? WHERE remember = 1`,
		time.Now().Add(-auth.DeviceRotateInterval-time.Minute).UTC().Format(time.RFC3339)); err != nil {
		t.Fatal(err)
	}
	phone.want(phone.do("GET", auth.Prefix+"/status", nil, sameOrigin), http.StatusOK)
	if phone.cookie == nil || phone.cookie.Value == old.Value {
		t.Fatal("no new cookie after a day")
	}
	phone.want(phone.do("GET", auth.Prefix+"/status", nil, sameOrigin), http.StatusOK)
	if _, err := c.st.DB().Exec(`UPDATE sessions SET prev_valid_until = ? WHERE remember = 1`,
		time.Now().Add(-time.Second).UTC().Format(time.RFC3339)); err != nil {
		t.Fatal(err)
	}
	thief := newBrowser(t, h)
	thief.cookie = &old
	thief.want(thief.do("GET", auth.Prefix+"/sessions", nil, sameOrigin), http.StatusUnauthorized)
	phone.want(phone.do("GET", auth.Prefix+"/sessions", nil, sameOrigin), http.StatusUnauthorized)
	es, err := c.audit.List(ctx, audit.Filter{Action: "auth.session_reuse"})
	if err != nil || len(es) != 1 || es[0].Actor.ID != adminID {
		t.Fatalf("session_reuse entries = %+v, %v", es, err)
	}
}

func sameOrigin(r *http.Request) { r.Header.Set("Sec-Fetch-Site", "same-origin") }

// Acceptance 9: prompt=none with a valid device session yields a code; as
// a top-level navigation of the same site it moves last_seen_at, as fetch
// it does not.
func TestDeviceSessionModuleRenewal(t *testing.T) {
	ctx := context.Background()
	st := storetest.New(t)
	log, err := audit.New(st, audit.Options{Key: testKey})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := oidc.SetClient(ctx, st, log, cliActor, imkereiManifest(), []string{wiredRedirect}, time.Now()); err != nil {
		t.Fatal(err)
	}
	c, h, code := newWiredCore(t, st)
	admin := newBrowser(t, h)
	admin.setup(code)
	phone := newBrowser(t, h)
	phone.key = admin.key
	phone.signInRemember()

	sum := sha256.Sum256([]byte(strings.Repeat("v", 43)))
	q := url.Values{
		"response_type": {"code"}, "client_id": {"imkerei"}, "redirect_uri": {wiredRedirect}, "scope": {"openid"}, "prompt": {"none"},
		"code_challenge": {base64.RawURLEncoding.EncodeToString(sum[:])}, "code_challenge_method": {"S256"},
	}
	lastSeen := func() string {
		t.Helper()
		var s string
		if err := c.st.DB().QueryRow(`SELECT last_seen_at FROM sessions WHERE remember = 1`).Scan(&s); err != nil {
			t.Fatal(err)
		}
		return s
	}
	for _, tc := range []struct {
		name       string
		mode, dest string
		moves      bool
	}{
		{"navigation", "navigate", "document", true},
		{"fetch", "cors", "empty", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := c.st.DB().Exec(`UPDATE sessions SET last_seen_at = ? WHERE remember = 1`, time.Now().Add(-time.Hour).UTC().Format(time.RFC3339)); err != nil {
				t.Fatal(err)
			}
			before := lastSeen()
			req := httptest.NewRequest("GET", oidc.AuthorizePath+"?"+q.Encode(), nil)
			req.AddCookie(&http.Cookie{Name: phone.cookie.Name, Value: phone.cookie.Value})
			req.Header.Set("Sec-Fetch-Site", "same-site")
			req.Header.Set("Sec-Fetch-Mode", tc.mode)
			req.Header.Set("Sec-Fetch-Dest", tc.dest)
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			loc, err := url.Parse(rec.Header().Get("Location"))
			if rec.Code != http.StatusFound || err != nil || loc.Query().Get("code") == "" {
				t.Fatalf("authorize: %d %q", rec.Code, rec.Header().Get("Location"))
			}
			if moved := lastSeen() != before; moved != tc.moves {
				t.Fatalf("last_seen_at moved = %v, want %v", moved, tc.moves)
			}
		})
	}
}
