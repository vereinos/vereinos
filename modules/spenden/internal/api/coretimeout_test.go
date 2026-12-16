package api

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/vereinos/vereinos/modules/spenden/internal/coredir"
)

// TestCoreHangs: with a core that takes requests but does not answer,
// every route that needs it answers 503 core_unavailable after about the
// limit, never from a register it does not have; GET /api/me answers 503
// without a right of the module and self false with one (AK 7).
func TestCoreHangs(t *testing.T) {
	const limit = 200 * time.Millisecond
	e := newEnv(t, "2026-12-10")
	m := e.mine()
	member := e.signIn(subA)
	setup := e.signIn("sub-setup", RightSetup)
	defer e.core.HoldRegister()()
	defer e.core.HoldRoles()()
	for _, tc := range []struct {
		name string
		do   func() *httptest.ResponseRecorder
		code int
	}{
		{"GET /api/members", func() *httptest.ResponseRecorder { return e.do(m.kasse, "GET", "/api/members", nil) }, 503},
		{"GET /api/my", func() *httptest.ResponseRecorder { return e.do(member, "GET", "/api/my", nil) }, 503},
		{"POST copy", func() *httptest.ResponseRecorder { return e.copyOf(member, m.validA) }, 503},
		{"POST /api/donors", func() *httptest.ResponseRecorder {
			return e.do(m.kasse, "POST", "/api/donors", map[string]any{"member": memberC})
		}, 503},
		{"PUT /api/settings", func() *httptest.ResponseRecorder { return e.do(setup, "PUT", "/api/settings", validSettings()) }, 503},
		{"GET /api/me without a right", func() *httptest.ResponseRecorder { return e.do(member, "GET", "/api/me", nil) }, 503},
		{"GET /api/me with a right", func() *httptest.ResponseRecorder { return e.do(m.kasse, "GET", "/api/me", nil) }, 200},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e.withDirectory(coredir.New(coredir.Config{CoreURL: e.core.URL(), ClientID: moduleID, ClientSecret: secret,
				Client: &http.Client{Timeout: 5 * time.Second}, Timeout: limit, Logger: e.log}))
			start := time.Now()
			w := tc.do()
			if d := time.Since(start); d > limit+time.Second {
				t.Fatalf("took %v", d)
			}
			if tc.code == http.StatusOK {
				mustStatus(t, w, http.StatusOK)
				if got := decodeBody[map[string]any](t, w); got["self"] != false {
					t.Fatalf("me %v", got)
				}
				return
			}
			wantError(t, w, http.StatusServiceUnavailable, "core_unavailable")
		})
	}
	if n := e.query(`SELECT count(*) FROM audit WHERE action = 'RECEIPT_SELF_VIEWED'`); n != int64(0) {
		t.Fatalf("copy given out: %v", n)
	}
}
