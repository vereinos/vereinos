package api

import (
	"maps"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/vereinos/vereinos/modules/finanzen/internal/store"
)

// TestRights: every route of /api without a session 401, without its right
// 403, with it 2xx; writes with a foreign Origin 403, a body over 64 KiB
// 413 (AK 5). GET /api/me opens to several rights: TestMe.
func TestRights(t *testing.T) {
	e := newEnv(t, "2026-11-25")
	setup := e.signIn("sub-setup", RightRead, RightSetup)
	e.openYears(setup, 2025, 2026)
	acc := e.createAccount(setup, bank())
	for _, tc := range []struct {
		method, target string
		right          string
		body           any
		ok             int
	}{
		{"GET", "/api/settings", RightRead, nil, 200},
		{"PUT", "/api/settings", RightSetup, map[string]any{"small_business": true}, 200},
		{"GET", "/api/years", RightRead, nil, 200},
		{"POST", "/api/years", RightSetup, map[string]any{"year": 2027}, 201},
		{"GET", "/api/accounts", RightRead, nil, 200},
		{"GET", "/api/accounts?year=2026", RightRead, nil, 200},
		{"POST", "/api/accounts", RightSetup, map[string]any{"code": "Z", "name": "Tagesgeld", "kind": "BANK"}, 201},
		{"PATCH", "/api/accounts/" + acc.ID, RightSetup, map[string]any{"name": "Girokonto"}, 200},
		{"PUT", "/api/accounts/" + acc.ID + "/opening/2026", RightSetup, map[string]any{"amount_cents": 100}, 200},
		{"GET", "/api/setup", RightSetup, nil, 200},
		{"PUT", "/api/setup", RightSetup, map[string]any{"state": "later"}, 200},
	} {
		t.Run(tc.method+" "+tc.target, func(t *testing.T) {
			wantError(t, e.do(nil, tc.method, tc.target, tc.body), http.StatusUnauthorized, "unauthorized")
			var others []string
			for _, r := range allRights {
				if r != tc.right {
					others = append(others, r)
				}
			}
			wantError(t, e.do(e.signIn("sub-other", others...), tc.method, tc.target, tc.body), http.StatusForbidden, "forbidden")
			with := e.signIn("sub-with", tc.right)
			if tc.method != "GET" {
				wantError(t, e.doOrigin(with, "https://evil.example", tc.method, tc.target, tc.body), http.StatusForbidden, "forbidden")
				wantError(t, e.doOrigin(with, "", tc.method, tc.target, tc.body), http.StatusForbidden, "forbidden")
				big := `{"name":"` + strings.Repeat("a", MaxBody) + `"}`
				wantError(t, e.do(with, tc.method, tc.target, big), http.StatusRequestEntityTooLarge, "too_large")
			}
			mustStatus(t, e.do(with, tc.method, tc.target, tc.body), tc.ok)
		})
	}
	// The suggested role kassenpruefer (lesen, pruefen) reads, but sets
	// nothing up.
	auditor := e.signIn("sub-auditor", RightRead, RightAudit)
	mustStatus(t, e.do(auditor, "GET", "/api/accounts?year=2026", nil), http.StatusOK)
	wantError(t, e.do(auditor, "POST", "/api/accounts", cash()), http.StatusForbidden, "forbidden")
	wantError(t, e.do(auditor, "PUT", "/api/accounts/"+acc.ID+"/opening/2026", map[string]any{"amount_cents": 1}), http.StatusForbidden, "forbidden")
}

type settingsBody struct {
	store.Settings
	KeyState       string `json:"key_state"`
	RestorePending bool   `json:"restore_pending"`
}

// TestSettings: the defaults, a valid PUT with SETTINGS_CHANGED and every
// invalid body, which changes nothing (AK 6).
func TestSettings(t *testing.T) {
	e := newEnv(t, "2026-11-25")
	setup := e.signIn("sub-setup", RightRead, RightSetup)
	got := decodeBody[settingsBody](t, e.do(setup, "GET", "/api/settings", nil))
	if got.NotifyRole != "vorstand" || !got.SmallBusiness || got.CreatedAt == "" || got.UpdatedAt != nil || got.KeyState != "ok" || got.RestorePending {
		t.Fatalf("defaults %+v", got)
	}
	w := e.do(setup, "PUT", "/api/settings", map[string]any{"notify_role": "kassenwart", "small_business": false})
	mustStatus(t, w, http.StatusOK)
	got = decodeBody[settingsBody](t, w)
	if got.NotifyRole != "kassenwart" || got.SmallBusiness || got.UpdatedAt == nil || got.KeyState != "ok" {
		t.Fatalf("saved %s", w.Body.String())
	}
	if strings.Contains(w.Body.String(), "sub-setup") {
		t.Fatal("answer names the subject")
	}
	got = decodeBody[settingsBody](t, e.do(setup, "PUT", "/api/settings", map[string]any{"notify_role": nil, "small_business": true}))
	if got.NotifyRole != "vorstand" || !got.SmallBusiness {
		t.Fatalf("back to the defaults %+v", got)
	}
	if n := e.query(`SELECT count(*) FROM audit_log WHERE action = 'SETTINGS_CHANGED' AND object_id = 'settings' AND detail = 'UPDATED' AND sub = 'sub-setup'`); n != int64(2) {
		t.Fatalf("audit rows %v", n)
	}
	before := e.do(setup, "GET", "/api/settings", nil).Body.String()
	valid := map[string]any{"notify_role": "kassenwart", "small_business": true}
	for _, tc := range []struct {
		name  string
		field string
		value any
	}{
		{"small_business missing", "small_business", "<delete>"},
		{"small_business null", "small_business", nil},
		{"small_business text", "small_business", "ja"},
		{"small_business number", "small_business", 1},
		{"notify_role upper case", "notify_role", "Vorstand"},
		{"notify_role too short", "notify_role", "v"},
		{"notify_role too long", "notify_role", strings.Repeat("v", 33)},
		{"notify_role leading dash", "notify_role", "-x"},
		{"notify_role number", "notify_role", 5},
		{"unknown field", "key_check", "x"},
		{"restore_ack", "restore_ack", "2026-01-01T00:00:00Z"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			body := maps.Clone(valid)
			if tc.value == "<delete>" {
				delete(body, tc.field)
			} else {
				body[tc.field] = tc.value
			}
			wantError(t, e.do(setup, "PUT", "/api/settings", body), http.StatusBadRequest, "invalid")
		})
	}
	wantError(t, e.do(setup, "PUT", "/api/settings", `{"small_business":true} {}`), http.StatusBadRequest, "invalid")
	wantError(t, e.do(setup, "PUT", "/api/settings", "not json"), http.StatusBadRequest, "invalid")
	wantError(t, e.do(setup, "PUT", "/api/settings", nil), http.StatusUnsupportedMediaType, "unsupported_media_type")
	if after := e.do(setup, "GET", "/api/settings", nil).Body.String(); after != before {
		t.Fatalf("an invalid PUT changed the settings:\n%s\n%s", before, after)
	}
	if n := e.query(`SELECT count(*) FROM audit_log`); n != int64(2) {
		t.Fatalf("audit rows %v", n)
	}
}

// TestSettingsRole: an unknown role is 422, a core that does not answer
// 503; both change nothing (AK 6).
func TestSettingsRole(t *testing.T) {
	e := newEnv(t, "2026-11-25")
	setup := e.signIn("sub-setup", RightRead, RightSetup)
	body := map[string]any{"notify_role": "jugendwart", "small_business": true}
	wantError(t, e.do(setup, "PUT", "/api/settings", body), http.StatusUnprocessableEntity, "unknown_role")
	e.core.SetRoles("jugendwart")
	mustStatus(t, e.do(setup, "PUT", "/api/settings", body), http.StatusOK)
	for _, status := range []int{http.StatusInternalServerError, http.StatusForbidden} {
		e.core.SetRolesStatus(status)
		body["small_business"] = false
		wantError(t, e.do(setup, "PUT", "/api/settings", body), http.StatusServiceUnavailable, "core_unavailable")
	}
	if sb := e.query(`SELECT small_business FROM settings`); sb != int64(1) {
		t.Fatalf("small_business %v", sb)
	}
	// Without a role the core is not asked.
	mustStatus(t, e.do(setup, "PUT", "/api/settings", map[string]any{"small_business": false}), http.StatusOK)
	if n := e.query(`SELECT count(*) FROM audit_log WHERE action = 'SETTINGS_CHANGED'`); n != int64(2) {
		t.Fatalf("audit rows %v", n)
	}
}

// TestSettingsKeyState: GET /api/settings shows the state of the data key
// and a pending restore (AK 4).
func TestSettingsKeyState(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "finanzen.db")
	first := newEnvAt(t, path, "2026-11-25", store.Options{Key: dataKey(t, 1)})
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
		{"same key", store.Options{Key: dataKey(t, 1)}, "ok", false},
		{"other key", store.Options{Key: dataKey(t, 2)}, "key_changed", false},
		{"no key", store.Options{}, "key_unavailable", false},
		{"restored", store.Options{Key: dataKey(t, 1), RestoredAtFile: marker}, "ok", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := newEnvAt(t, path, "2026-11-25", tc.opts)
			defer e.store.Close()
			got := decodeBody[settingsBody](t, e.do(e.signIn("sub-reader", RightRead), "GET", "/api/settings", nil))
			if got.KeyState != tc.state || got.RestorePending != tc.pending {
				t.Fatalf("%+v", got)
			}
		})
	}
}
