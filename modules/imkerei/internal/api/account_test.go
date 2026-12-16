package api_test

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/vereinos/vereinos/modules/imkerei/internal/api"
)

// accountOf is the value GET /api/me hands the UI for u.
func accountOf(u user) string {
	sum := sha256.Sum256([]byte("imkerei-offline\x00" + u.sub))
	return base64.RawURLEncoding.EncodeToString(sum[:16])
}

// TestOfflineAccountHeader: a command of the offline queue names the
// account it was made under; another account gets 412 before the handler
// runs, and without the header nothing changes.
func TestOfflineAccountHeader(t *testing.T) {
	f := newBatchFixture(t)
	var insp idJSON
	decodeBody(t, f.call(f.c, "POST", "/api/inspections", map[string]any{"hiveId": f.a, "date": "2026-10-20T10:00:00.000Z"}), &insp)
	if insp.ID == "" {
		t.Fatal("no inspection")
	}
	readOnly := f.signIn(user{anna.sub, anna.name, []string{api.RightRead}})
	berndRO := f.signIn(user{bernd.sub, bernd.name, []string{api.RightRead}})
	n := 0
	newID := func() string {
		n++
		return fmt.Sprintf("11111111-2222-4333-8444-%012d", n)
	}

	type route struct {
		name, method, path string
		body               func() map[string]any
		ok                 int
	}
	routes := []route{
		{"create inspection", "POST", "/api/inspections", func() map[string]any {
			return map[string]any{"id": newID(), "hiveId": f.a, "date": "2026-10-21T10:00:00.000Z"}
		}, http.StatusCreated},
		{"update inspection", "PATCH", "/api/inspections/" + insp.ID, func() map[string]any {
			return map[string]any{"notes": "ruhig"}
		}, http.StatusOK},
		{"create quick check", "POST", "/api/quick-checks", func() map[string]any {
			return map[string]any{"id": newID(), "apiaryId": f.apiary, "hiveId": f.a, "date": "2026-10-21T10:00:00.000Z", "tags": []string{"calm"}}
		}, http.StatusCreated},
		{"read", "GET", "/api/apiaries", nil, http.StatusOK},
	}
	own := accountOf(anna)
	headers := []struct {
		name   string
		values []string // nil: no header
		ok     bool
	}{
		{"no header", nil, true},
		{"own account", []string{own}, true},
		{"other account", []string{accountOf(bernd)}, false},
		{"empty", []string{""}, false},
		{"twice the own", []string{own, own}, false},
		{"own and other", []string{own, accountOf(bernd)}, false},
		{"the sub itself", []string{anna.sub}, false},
	}
	for _, rt := range routes {
		for _, h := range headers {
			t.Run(rt.name+"/"+h.name, func(t *testing.T) {
				var body []byte
				if rt.body != nil {
					body, _ = json.Marshal(rt.body())
				}
				before := records(t, f)
				r := httptest.NewRequest(rt.method, rt.path, strings.NewReader(string(body)))
				r.AddCookie(f.c)
				if rt.method != "GET" {
					r.Header.Set("Origin", moduleURL)
					r.Header.Set("Content-Type", "application/json")
				}
				if h.values != nil {
					r.Header[api.HeaderAccount] = h.values
				}
				w := f.do(r)
				if h.ok {
					mustStatus(t, w, rt.ok)
					return
				}
				mustStatus(t, w, http.StatusPreconditionFailed)
				var e struct {
					StatusCode int    `json:"statusCode"`
					Message    string `json:"message"`
				}
				decodeBody(t, w, &e)
				if e.StatusCode != http.StatusPreconditionFailed || e.Message != "offline_account_mismatch" {
					t.Fatalf("answer %+v", e)
				}
				if got := records(t, f); got != before {
					t.Fatalf("records %d → %d", before, got)
				}
			})
		}
	}

	// The order of the checks: session, Origin, account, right, Content-Type.
	order := []struct {
		name, origin, contentType, account string
		cookie                             *http.Cookie
		want                               int
	}{
		{"no session", moduleURL, "application/json", accountOf(bernd), nil, http.StatusUnauthorized},
		{"foreign origin", "https://evil.example", "application/json", accountOf(bernd), f.c, http.StatusForbidden},
		{"other account without write right", moduleURL, "application/json", accountOf(anna), berndRO, http.StatusPreconditionFailed},
		{"own account without write right", moduleURL, "application/json", accountOf(anna), readOnly, http.StatusForbidden},
		{"other account, form post", moduleURL, "text/plain", accountOf(bernd), f.c, http.StatusPreconditionFailed},
		{"own account, form post", moduleURL, "text/plain", accountOf(anna), f.c, http.StatusUnsupportedMediaType},
	}
	for _, tc := range order {
		t.Run("order/"+tc.name, func(t *testing.T) {
			body, _ := json.Marshal(map[string]any{"id": newID(), "hiveId": f.a, "date": "2026-10-22T10:00:00.000Z"})
			r := httptest.NewRequest("POST", "/api/inspections", strings.NewReader(string(body)))
			if tc.cookie != nil {
				r.AddCookie(tc.cookie)
			}
			r.Header.Set("Origin", tc.origin)
			r.Header.Set("Content-Type", tc.contentType)
			r.Header.Set(api.HeaderAccount, tc.account)
			mustStatus(t, f.do(r), tc.want)
		})
	}

	// Neither the header nor the account reaches the log.
	for _, word := range []string{own, accountOf(bernd), anna.sub, bernd.sub} {
		if strings.Contains(f.logs.String(), word) {
			t.Errorf("log holds %q", word)
		}
	}
}

// records counts the inspections and quick checks of hive A; a refused
// call must not change it.
func records(t *testing.T, f *batchFixture) int {
	t.Helper()
	w := f.call(f.c, "GET", "/api/inspections?hiveId="+f.a, nil)
	mustStatus(t, w, http.StatusOK)
	var list []json.RawMessage
	decodeBody(t, w, &list)
	return len(list) + len(f.quickChecks(f.c, "?hiveId="+f.a))
}
