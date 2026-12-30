package main

import (
	"errors"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"vereinos.org/vereinos/sdk/vosauth/vosauthtest"
	"vereinos.org/vereinos/sdk/vosconform/conformtest"
)

const (
	testIssuer = "https://verein.example"
	testModule = "beispiel"
)

// newTestModule starts the module against a fake core that serves only
// the JWKS of key, as <VOS_CORE_URL>/oidc/jwks.
func newTestModule(t *testing.T, key vosauthtest.Key) (*httptest.Server, *server) {
	t.Helper()
	core := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/oidc/jwks" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(vosauthtest.JWKS(key))
	}))
	t.Cleanup(core.Close)
	cfg := config{Issuer: testIssuer, ModuleID: testModule, CoreURL: core.URL, DataDir: t.TempDir()}
	st, err := openStore(cfg.DataDir)
	if err != nil {
		t.Fatal(err)
	}
	loans, err := openLoans(cfg.DataDir)
	if err != nil {
		t.Fatal(err)
	}
	s := newModule(cfg, st, loans, core.Client(), time.Now)
	mod := httptest.NewServer(s.routes())
	t.Cleanup(mod.Close)
	return mod, s
}

// TestConformance puts the module through every check of the contract
// (sdk/pflicht-endpunkte.md), with refusals without and with a forged
// call token first.
func TestConformance(t *testing.T) {
	key := vosauthtest.NewKey(t, "k1")
	mod, s := newTestModule(t, key)
	const (
		anna = "subject-anna"
		bert = "pseudonym-bert"
	)
	saveLoans(t, s.loans, loanRow("INV-1", "Zelt", bert, "2026-12-17"))
	if err := s.store.Remember(anna, time.Date(2026, 12, 17, 9, 0, 0, 0, time.UTC)); err != nil {
		t.Fatal(err)
	}
	raw := func(method, target, authorization string) *http.Response {
		req, err := http.NewRequest(method, mod.URL+target, nil)
		if err != nil {
			t.Fatal(err)
		}
		if authorization != "" {
			req.Header.Set("Authorization", authorization)
		}
		resp, err := mod.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		return resp
	}
	call := func(method, target string) *http.Response {
		return raw(method, target, "Bearer "+key.CallToken(t, testIssuer, testModule, method, target, time.Now()))
	}
	conformtest.Run(t, call, conformtest.Options{
		ModuleID: testModule, Subject: anna, UnknownSubject: "never-seen",
		MemberSubject: bert, UnknownMemberSubject: "pseudonym-never-seen",
		RequireRecordsV2: true,
		Raw:              raw,
		Issuer:           testIssuer,
		Kid:              key.Kid,
	})
	if day := s.store.FirstSeen(anna); day != "" {
		t.Errorf("after the run FirstSeen = %q, want it erased", day)
	}
}

// TestStoreSurvivesRestart: what the store keeps is in the data
// directory, and an erasure is too.
func TestStoreSurvivesRestart(t *testing.T) {
	dir := t.TempDir()
	st, err := openStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	first := time.Date(2026, 12, 17, 23, 30, 0, 0, time.FixedZone("CET", 3600))
	for _, at := range []time.Time{first, first.AddDate(0, 0, 3)} {
		if err := st.Remember("a", at); err != nil {
			t.Fatal(err)
		}
	}
	if err := st.Remember("b", first); err != nil {
		t.Fatal(err)
	}
	if err := st.Erase("b"); err != nil {
		t.Fatal(err)
	}
	again, err := openStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	for subject, want := range map[string]string{"a": "2026-12-17", "b": ""} {
		if got := again.FirstSeen(subject); got != want {
			t.Errorf("FirstSeen(%q) = %q, want %q", subject, got, want)
		}
	}
}

// TestStoreFailedSave: a change that could not be saved is not taken
// over, so a retry fails again instead of reporting success. The data
// directory is removed to make saving fail; that works as root and on
// Windows too.
func TestStoreFailedSave(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "data")
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	st, err := openStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	at := time.Date(2026, 12, 17, 9, 0, 0, 0, time.UTC)
	if err := st.Remember("a", at); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(dir); err != nil {
		t.Fatal(err)
	}
	for i := range 2 {
		if err := st.Erase("a"); err == nil {
			t.Errorf("Erase %d: no error, want one while the store cannot be saved", i+1)
		}
		if err := st.Remember("b", at); err == nil {
			t.Errorf("Remember %d: no error, want one while the store cannot be saved", i+1)
		}
	}
	if got := st.FirstSeen("a"); got != "2026-12-17" {
		t.Errorf("FirstSeen(a) = %q, want the day still kept on disk", got)
	}
	if got := st.FirstSeen("b"); got != "" {
		t.Errorf("FirstSeen(b) = %q, want nothing that was never saved", got)
	}
}

// TestStoreRemovesStaleCopy: a copy left by a broken save does not
// survive the next start.
func TestStoreRemovesStaleCopy(t *testing.T) {
	dir := t.TempDir()
	for file, open := range map[string]func() error{
		storeFile: func() error { _, err := openStore(dir); return err },
		loansFile: func() error { _, err := openLoans(dir); return err },
	} {
		stale := filepath.Join(dir, file+tmpSuffix)
		if err := os.WriteFile(stale, []byte(`{"erased":"2026-01-01"}`), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := open(); err != nil {
			t.Fatal(err)
		}
		if _, err := os.Stat(stale); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("stale copy %s still there: %v", stale, err)
		}
	}
}

func TestConfigFromEnv(t *testing.T) {
	full := map[string]string{
		"VOS_OIDC_ISSUER": testIssuer,
		"VOS_MODULE_ID":   testModule,
		"VOS_CORE_URL":    "http://core:8080",
	}
	for _, tc := range []struct {
		name    string
		env     map[string]string
		dataDir string
		missing []string
	}{
		{"defaults", full, "/data", nil},
		{"data directory", with(full, "VOS_DATA_DIR", "/tmp/x"), "/tmp/x", nil},
		{"no issuer", with(full, "VOS_OIDC_ISSUER", ""), "/data", []string{"VOS_OIDC_ISSUER"}},
		{"nothing", map[string]string{}, "/data", []string{"VOS_OIDC_ISSUER", "VOS_MODULE_ID", "VOS_CORE_URL"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c, err := configFromEnv(func(k string) string { return tc.env[k] })
			if c.DataDir != tc.dataDir {
				t.Errorf("DataDir = %q, want %q", c.DataDir, tc.dataDir)
			}
			if (err != nil) != (len(tc.missing) > 0) {
				t.Fatalf("err = %v, want missing %v", err, tc.missing)
			}
			for _, name := range tc.missing {
				if !strings.Contains(err.Error(), name) {
					t.Errorf("err = %v, lacks %s", err, name)
				}
			}
		})
	}
}

func with(env map[string]string, k, v string) map[string]string {
	out := map[string]string{k: v}
	for key, val := range env {
		if key != k {
			out[key] = val
		}
	}
	return out
}

// TestNoSurface: the template has no surface, outside /vos it answers 404.
func TestNoSurface(t *testing.T) {
	mod, _ := newTestModule(t, vosauthtest.NewKey(t, "k1"))
	resp, err := mod.Client().Get(mod.URL + "/")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusNotFound {
		t.Errorf("GET / = %d, want 404", resp.StatusCode)
	}
}
