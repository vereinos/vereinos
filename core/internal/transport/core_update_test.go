package transport

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/vereinos/vereinos/core/internal/coreupdate"
	"github.com/vereinos/vereinos/core/internal/coreupdate/coreupdatetest"
	"github.com/vereinos/vereinos/core/internal/sshsig/sshsigtest"
	"github.com/vereinos/vereinos/core/internal/stand"
	"github.com/vereinos/vereinos/core/internal/updateproto"
)

// newCoreTarget is test with core 2026.11.2: the plan needs core_update.
func newCoreTarget() stand.Stand {
	s := test()
	s.Core.Version = "2026.11.2"
	return s
}

// withCoreUpdate gives e a real core update manager on signed releases of
// 2026.11.1 and 2026.11.2 over https.
func withCoreUpdate(t *testing.T, e *env) (*coreupdatetest.Releases, coreupdate.Options) {
	t.Helper()
	rel := coreupdatetest.NewReleases(t, "2026.11.1", "2026.11.2")
	opts := rel.Options(t)
	opts.Store, opts.Audit = e.st, e.log
	m, err := coreupdate.New(opts)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(m.Close)
	e.h.opts.CoreUpdate = m
	return rel, opts
}

func (e *env) get(who, path string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodGet, path, nil)
	req.Header.Set("X-Test", who)
	rec := httptest.NewRecorder()
	e.h.ServeHTTP(rec, req)
	return rec
}

func TestCoreUpdateRequest(t *testing.T) {
	e := newEnv(t)
	_, opts := withCoreUpdate(t, e)
	target := newCoreTarget()
	p := planOf(t, e, target)
	if p.Refusal != RefusalCoreUpdate {
		t.Fatalf("refusal %q", p.Refusal)
	}
	body := applyBody(target, p.PlanID)
	for _, tc := range []struct {
		name, who string
		terminal  bool
		status    int
		code      string
	}{
		{"without the right", "member", false, http.StatusForbidden, "forbidden"},
		{"not signed in", "", false, http.StatusUnauthorized, "unauthenticated"},
		{"without a fresh session", "stale", false, http.StatusForbidden, "reauth_required"},
		{"from a web terminal", "admin", true, http.StatusForbidden, "reauth_required"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var rec *httptest.ResponseRecorder
			if tc.terminal {
				rec = e.do(tc.who, CoreUpdatePath, body, "t1")
			} else {
				rec = e.do(tc.who, CoreUpdatePath, body)
			}
			if rec.Code != tc.status || errorOf(rec) != tc.code {
				t.Fatalf("%d %s", rec.Code, rec.Body)
			}
		})
	}
	if rec := e.do("admin", CoreUpdatePath, applyBody(target, strings.Repeat("0", 64))); rec.Code != http.StatusConflict || errorOf(rec) != "plan_changed" {
		t.Fatalf("other plan: %d %s", rec.Code, rec.Body)
	}
	if rec := e.do("admin", CoreUpdatePath, applyBody(test(), planOf(t, e, test()).PlanID)); rec.Code != http.StatusConflict || errorOf(rec) != CodeNoCoreUpdate {
		t.Fatalf("plan without core_update: %d %s", rec.Code, rec.Body)
	}
	if _, err := os.Stat(filepath.Join(opts.DataDir, updateproto.RequestDir, updateproto.RequestFile)); err == nil {
		t.Fatal("request.json after refusals")
	}

	rec := e.do("admin", CoreUpdatePath, body)
	var ans struct {
		ID string `json:"id"`
	}
	if rec.Code != http.StatusAccepted || json.Unmarshal(rec.Body.Bytes(), &ans) != nil || !updateproto.ValidID(ans.ID) {
		t.Fatalf("request: %d %s", rec.Code, rec.Body)
	}
	if rec := e.do("admin", CoreUpdatePath, body); rec.Code != http.StatusConflict || errorOf(rec) != CodeCoreUpdateRunning {
		t.Fatalf("second request: %d %s", rec.Code, rec.Body)
	}
	rec = e.get("admin", CoreUpdatePath)
	var st coreUpdateJSON
	if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &st) != nil || st.Update == nil || st.Update.ID != ans.ID ||
		st.Update.From != "2026.11.1" || st.Update.To != "2026.11.2" || !st.Available || (st.Phase != "downloading" && st.Phase != "requested") ||
		!strings.HasPrefix(st.Source, "https://") {
		t.Fatalf("status: %d %s", rec.Code, rec.Body)
	}
	if rec := e.get("member", CoreUpdatePath); rec.Code != http.StatusForbidden {
		t.Fatalf("status without the right: %d", rec.Code)
	}
	if rec := e.do("admin", CoreUpdateAckPath, `{"id":"`+ans.ID+`"}`); rec.Code != http.StatusNotFound {
		t.Fatalf("ack of a running update: %d %s", rec.Code, rec.Body)
	}
}

// A release signed by a foreign key is refused with 422 before anything
// is downloaded or requested.
func TestCoreUpdateSignatureInvalid(t *testing.T) {
	e := newEnv(t)
	rel, opts := withCoreUpdate(t, e)
	foreign, _ := sshsigtest.NewKey(t)
	rel.Put(t, "2026.11.2", foreign, updateproto.Namespace)
	target := newCoreTarget()
	rec := e.do("admin", CoreUpdatePath, applyBody(target, planOf(t, e, target).PlanID))
	if rec.Code != http.StatusUnprocessableEntity || errorOf(rec) != CodeSignatureInvalid {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	if _, err := os.Stat(filepath.Join(opts.DataDir, updateproto.RequestDir, updateproto.RequestFile)); err == nil {
		t.Fatal("request.json was written")
	}
	for _, g := range rel.Gets() {
		if strings.HasSuffix(g, ".deb") {
			t.Fatalf("downloaded %s", g)
		}
	}
	rel.Set("/v2026.11.2/SHA256SUMS", nil)
	if rec := e.do("admin", CoreUpdatePath, applyBody(target, planOf(t, e, target).PlanID)); rec.Code != http.StatusUnprocessableEntity || errorOf(rec) != CodeReleaseUnavailable {
		t.Fatalf("missing release: %d %s", rec.Code, rec.Body)
	}
}

// Without vos-upgrade (development, Windows) the answer is 503.
func TestCoreUpdaterMissing(t *testing.T) {
	e := newEnv(t)
	target := newCoreTarget()
	if rec := e.do("admin", CoreUpdatePath, applyBody(target, planOf(t, e, target).PlanID)); rec.Code != http.StatusServiceUnavailable || errorOf(rec) != CodeUpdaterMissing {
		t.Fatalf("no manager: %d %s", rec.Code, rec.Body)
	}
	_, opts := withCoreUpdate(t, e)
	if err := os.Remove(opts.Updater); err != nil {
		t.Fatal(err)
	}
	if rec := e.do("admin", CoreUpdatePath, applyBody(target, planOf(t, e, target).PlanID)); rec.Code != http.StatusServiceUnavailable || errorOf(rec) != CodeUpdaterMissing {
		t.Fatalf("no vos-upgrade: %d %s", rec.Code, rec.Body)
	}
	rec := e.get("admin", CoreUpdatePath)
	var st coreUpdateJSON
	if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &st) != nil || st.Available || st.Update != nil {
		t.Fatalf("status: %d %s", rec.Code, rec.Body)
	}
}
