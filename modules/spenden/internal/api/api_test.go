package api

import (
	"maps"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/vereinos/vereinos/modules/spenden/internal/store"
)

// TestRights: every route of /api without a session 401, without its right
// 403, with it 2xx; writes with a foreign Origin 403, a body over 64 KiB
// 413 (AK 5).
func TestRights(t *testing.T) {
	e := newEnv(t, "2026-11-24")
	setup := e.signIn("sub-setup", RightRead, RightSetup)
	created := decodeBody[store.Exemption](t, e.do(setup, "POST", "/api/exemptions", validExemption()))
	for _, tc := range []struct {
		method, target string
		right          string
		body           func() any
		ok             int
	}{
		{"GET", "/api/settings", RightRead, nil, 200},
		{"PUT", "/api/settings", RightSetup, func() any { return validSettings() }, 200},
		{"GET", "/api/settings/mail", RightSetup, nil, 200},
		{"GET", "/api/settings/core-club", RightSetup, nil, 200},
		{"GET", "/api/exemptions", RightRead, nil, 200},
		{"GET", "/api/exemptions/status", RightRead, nil, 200},
		{"POST", "/api/exemptions", RightSetup, func() any { return validExemption() }, 201},
		{"DELETE", "/api/exemptions/" + created.ID, RightSetup, nil, 204},
		{"GET", "/api/setup", RightSetup, nil, 200},
		{"PUT", "/api/setup", RightSetup, func() any { return map[string]any{"state": "later"} }, 200},
	} {
		t.Run(tc.method+" "+tc.target, func(t *testing.T) {
			body := func() any {
				if tc.body == nil {
					return nil
				}
				return tc.body()
			}
			wantError(t, e.do(nil, tc.method, tc.target, body()), http.StatusUnauthorized, "unauthorized")
			var others []string
			for _, r := range allRights {
				if r != tc.right {
					others = append(others, r)
				}
			}
			wantError(t, e.do(e.signIn("sub-other", others...), tc.method, tc.target, body()), http.StatusForbidden, "forbidden")
			with := e.signIn("sub-with", tc.right)
			if tc.method != "GET" {
				wantError(t, e.doOrigin(with, "https://evil.example", tc.method, tc.target, body()), http.StatusForbidden, "forbidden")
				wantError(t, e.doOrigin(with, "", tc.method, tc.target, body()), http.StatusForbidden, "forbidden")
			}
			if tc.method == "PUT" || tc.method == "POST" {
				big := `{"club_name":"` + strings.Repeat("a", MaxBody) + `"}`
				wantError(t, e.do(with, tc.method, tc.target, big), http.StatusRequestEntityTooLarge, "too_large")
			}
			mustStatus(t, e.do(with, tc.method, tc.target, body()), tc.ok)
		})
	}
}

type settingsBody struct {
	store.Settings
	KeyState       string `json:"key_state"`
	RestorePending bool   `json:"restore_pending"`
}

// TestSettings: the defaults, a valid PUT with SETTINGS_CHANGED and every
// invalid field (AK 6).
func TestSettings(t *testing.T) {
	e := newEnv(t, "2026-11-24")
	setup := e.signIn("sub-setup", RightRead, RightSetup)
	got := decodeBody[settingsBody](t, e.do(setup, "GET", "/api/settings", nil))
	if got.NotifyRole != "vorstand" || got.ClubName != nil || got.ClubAddress != nil || got.KeyState != "ok" || got.RestorePending {
		t.Fatalf("defaults %+v", got)
	}
	w := e.do(setup, "PUT", "/api/settings", validSettings())
	mustStatus(t, w, http.StatusOK)
	got = decodeBody[settingsBody](t, w)
	if *got.ClubName != "SV Grün-Weiß Chemnitz e. V." || got.ClubAddress.City != "Chemnitz" || got.NotifyRole != "kassenwart" || *got.TaxNumber != "214/123/45678" ||
		got.UpdatedAt == nil || got.KeyState != "ok" {
		t.Fatalf("saved %s", w.Body.String())
	}
	if strings.Contains(w.Body.String(), "sub-setup") {
		t.Fatal("answer names the subject")
	}
	// Optional fields go, notify_role null is the default again.
	minimal := validSettings()
	delete(minimal, "tax_number")
	minimal["signer_name"] = nil
	minimal["notify_role"] = nil
	got = decodeBody[settingsBody](t, e.do(setup, "PUT", "/api/settings", minimal))
	if got.TaxNumber != nil || got.SignerName != nil || got.NotifyRole != "vorstand" {
		t.Fatalf("minimal %+v", got)
	}
	if n := e.query(`SELECT count(*) FROM audit WHERE action = 'SETTINGS_CHANGED'`); n != int64(2) {
		t.Fatalf("audit rows %v", n)
	}
	for _, detail := range []string{"CREATED", "CHANGED"} {
		if n := e.query(`SELECT count(*) FROM audit WHERE detail = ? AND object_id = 'settings' AND sub = 'sub-setup'`, detail); n != int64(1) {
			t.Fatalf("%s: %v rows", detail, n)
		}
	}
	before := e.do(setup, "GET", "/api/settings", nil).Body.String()
	long := func(n int) string { return strings.Repeat("x", n) }
	for _, tc := range []struct {
		name  string
		field string
		value any
		// want is the field the 400 names; "" for a body that does not decode.
		want string
	}{
		{"club_name missing", "club_name", "<delete>", "club_name"},
		{"club_name empty", "club_name", "", "club_name"},
		{"club_name blank", "club_name", "   ", "club_name"},
		{"club_name too long", "club_name", long(201), "club_name"},
		{"club_name control", "club_name", "SV\nNord", "club_name"},
		{"club_name bidi override", "club_name", "SV \u202eNord", "club_name"},
		{"club_name zero width", "club_name", "SV\u200bNord", "club_name"},
		{"club_name byte order mark", "club_name", "\ufeffSV Nord", "club_name"},
		{"signer_name bidi isolate", "signer_name", "Erika \u2066Muster", "signer_name"},
		{"tax_number soft hyphen", "tax_number", "214/123\u00ad/45678", "tax_number"},
		{"club_name number", "club_name", 5, ""},
		{"club_address missing", "club_address", "<delete>", "club_address"},
		{"club_address null", "club_address", nil, "club_address"},
		{"street empty", "club_address", map[string]any{"street": "", "postcode": "09111", "city": "Chemnitz"}, "club_address.street"},
		{"postcode too long", "club_address", map[string]any{"street": "a", "postcode": long(101), "city": "Chemnitz"}, "club_address.postcode"},
		{"city missing", "club_address", map[string]any{"street": "a", "postcode": "09111"}, "club_address.city"},
		{"address extra field", "club_address", map[string]any{"street": "a", "postcode": "09111", "city": "c", "country": "DE"}, ""},
		{"tax_office missing", "tax_office", "<delete>", "tax_office"},
		{"tax_office too long", "tax_office", long(101), "tax_office"},
		{"tax_number too long", "tax_number", long(31), "tax_number"},
		{"tax_number empty", "tax_number", "", "tax_number"},
		{"signer_name too long", "signer_name", long(101), "signer_name"},
		{"signer_name empty", "signer_name", "", "signer_name"},
		{"notify_role upper case", "notify_role", "Vorstand", "notify_role"},
		{"notify_role too short", "notify_role", "v", "notify_role"},
		{"notify_role admin form", "notify_role", "-x", "notify_role"},
		{"tax_office bidi override", "tax_office", "Finanzamt \u202eSüd", "tax_office"},
		{"city zero width", "club_address", map[string]any{"street": "a", "postcode": "09111", "city": "Chem\u200bnitz"}, "club_address.city"},
		{"unknown field", "notice_key", "x", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			body := maps.Clone(validSettings())
			if tc.value == "<delete>" {
				delete(body, tc.field)
			} else {
				body[tc.field] = tc.value
			}
			w := e.do(setup, "PUT", "/api/settings", body)
			wantError(t, w, http.StatusBadRequest, "invalid")
			got := decodeBody[map[string]string](t, w)
			if f, ok := got["field"]; f != tc.want || ok != (tc.want != "") {
				t.Fatalf("field %q (%v), want %q", f, ok, tc.want)
			}
		})
	}
	wantError(t, e.do(setup, "PUT", "/api/settings", `{"club_name":"a"} {}`), http.StatusBadRequest, "invalid")
	wantError(t, e.do(setup, "PUT", "/api/settings", "not json"), http.StatusBadRequest, "invalid")
	if after := e.do(setup, "GET", "/api/settings", nil).Body.String(); after != before {
		t.Fatalf("an invalid PUT changed the settings:\n%s\n%s", before, after)
	}
	if n := e.query(`SELECT count(*) FROM audit`); n != int64(2) {
		t.Fatalf("audit rows %v", n)
	}
}

// TestSettingsRole: an unknown role is 422, a core that does not answer
// 503; both change nothing (AK 6).
func TestSettingsRole(t *testing.T) {
	e := newEnv(t, "2026-11-24")
	setup := e.signIn("sub-setup", RightRead, RightSetup)
	body := validSettings()
	body["notify_role"] = "jugendwart"
	wantError(t, e.do(setup, "PUT", "/api/settings", body), http.StatusUnprocessableEntity, "unknown_role")
	e.core.SetRoles("jugendwart")
	mustStatus(t, e.do(setup, "PUT", "/api/settings", body), http.StatusOK)
	for _, status := range []int{http.StatusInternalServerError, http.StatusForbidden} {
		e.core.SetRolesStatus(status)
		body["club_name"] = "Anders"
		wantError(t, e.do(setup, "PUT", "/api/settings", body), http.StatusServiceUnavailable, "core_unavailable")
	}
	// Without a role the core is not asked.
	delete(body, "notify_role")
	mustStatus(t, e.do(setup, "PUT", "/api/settings", body), http.StatusOK)
	if name := e.query(`SELECT club_name FROM settings`); name != "Anders" {
		t.Fatalf("club_name %v", name)
	}
}

// TestSettingsKeyState: GET /api/settings shows a changed key and a
// pending restore.
func TestSettingsKeyState(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "spenden.db")
	newEnv := func(o store.Options) *env {
		e := newEnvAt(t, path, "2026-11-24", o)
		return e
	}
	first := newEnv(store.Options{Key: dataKey(t, 1)})
	if err := first.store.Close(); err != nil {
		t.Fatal(err)
	}
	marker := filepath.Join(dir, "restored_at")
	if err := os.WriteFile(marker, []byte("2026-11-01T03:00:00Z\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name    string
		opts    store.Options
		state   string
		pending bool
	}{
		{"other key", store.Options{Key: dataKey(t, 2)}, "key_changed", false},
		{"no key", store.Options{}, "key_unavailable", false},
		{"restored", store.Options{Key: dataKey(t, 1), RestoredAtFile: marker}, "ok", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := newEnv(tc.opts)
			defer e.store.Close()
			got := decodeBody[settingsBody](t, e.do(e.signIn("sub-reader", RightRead), "GET", "/api/settings", nil))
			if got.KeyState != tc.state || got.RestorePending != tc.pending {
				t.Fatalf("%+v", got)
			}
		})
	}
}
