package main

import (
	"context"
	"encoding/base64"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"codeberg.org/oerm/vereinos/core/internal/access"
	"codeberg.org/oerm/vereinos/core/internal/ai"
	"codeberg.org/oerm/vereinos/core/internal/audit"
	"codeberg.org/oerm/vereinos/core/internal/config"
	"codeberg.org/oerm/vereinos/core/internal/members"
	"codeberg.org/oerm/vereinos/core/internal/oidc"
	"codeberg.org/oerm/vereinos/core/internal/stand"
	"codeberg.org/oerm/vereinos/core/internal/store/storetest"
	"codeberg.org/oerm/vereinos/core/internal/version"
)

// Every key of the configuration file must be decided on for the stand,
// so a new (maybe secret) setting cannot slip in unseen.
func TestStandConfigKeys(t *testing.T) {
	keys := config.Keys()
	for _, k := range keys {
		if _, ok := standConfigKeys[k]; !ok {
			t.Errorf("config key %q is missing in standConfigKeys: decide whether the stand carries it", k)
		}
	}
	for k := range standConfigKeys {
		if !slices.Contains(keys, k) {
			t.Errorf("standConfigKeys has %q, which the configuration does not know", k)
		}
	}
	got, err := standConfig(config.Defaults())
	if err != nil {
		t.Fatal(err)
	}
	for k, in := range standConfigKeys {
		if _, ok := got[k]; ok != in {
			t.Errorf("config key %q in the stand: %v, want %v", k, ok, in)
		}
	}
}

// A URL in the configuration may carry a password or a token; with tls
// "off" the configuration does not check acme_directory_url at all.
func TestStandConfigURLs(t *testing.T) {
	for in, want := range map[string]string{
		"":                                    "",
		"https://ca.example/directory":        "https://ca.example/directory",
		"https://user:pass@ca.example/dir":    "https://ca.example/dir",
		"https://ca.example/dir?token=s3cret": "https://ca.example/dir",
		"https://ca.example/dir?":             "https://ca.example/dir",
		"https://ca.example/dir#s3cret":       "https://ca.example/dir",
		"https://u@ca.example:8443/d?a=b#c":   "https://ca.example:8443/d",
		"http://ca.example/%zz":               invalidURL,
	} {
		if got := standURL(in); got != want {
			t.Errorf("standURL(%q) = %q, want %q", in, got, want)
		}
	}
	cfg := config.Defaults()
	cfg.TLS = "off"
	cfg.ACMEDirectoryURL = "https://user:pass@ca.example/dir?token=s3cret"
	got, err := standConfig(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if got["acme_directory_url"] != "https://ca.example/dir" {
		t.Fatalf("acme_directory_url: %q", got["acme_directory_url"])
	}
}

// The way of a config_set step: the plan names the command, a person runs
// it (vos-core config set) and restarts the core; the stand the core then
// reads from the file plans to nothing.
func TestStandConfigSetFlow(t *testing.T) {
	path := filepath.Join(t.TempDir(), "core.json")
	env := []string{"VOS_CONFIG=" + path}
	if code, _, stderr := runConfigCmd(env, "set", "member_retention_years", "3"); code != 0 {
		t.Fatalf("set: %d %s", code, stderr)
	}
	standOf := func() stand.Stand {
		t.Helper()
		cfg, err := config.Load(env)
		if err != nil {
			t.Fatal(err)
		}
		values, err := standConfig(cfg)
		if err != nil {
			t.Fatal(err)
		}
		return stand.Stand{Format: stand.Format, Core: stand.Core{Version: "2026.11.1", Schema: 40}, Config: values, Modules: []stand.Module{}, Roles: []stand.Role{}}
	}
	current := standOf()
	target := standOf()
	target.Config["member_retention_years"] = "2"
	target.Config["inbox_quota_mb"] = "4096"
	target.Config["log_level"] = "debug"

	res := stand.Plan(target, current)
	if len(res.Blockers) != 0 || len(res.Steps) != 4 || res.Steps[1].Kind != stand.StepConfigSet || res.Steps[2].Kind != stand.StepConfigSet {
		t.Fatalf("plan %+v", res)
	}
	for _, s := range res.Steps[1:3] {
		code, out, stderr := runConfigCmd(env, "set", s.Key, s.To)
		if code != 0 || !strings.Contains(out, "sudo systemctl restart vos-core") {
			t.Fatalf("set %s %s: %d %q %q", s.Key, s.To, code, out, stderr)
		}
	}
	// The restart: the core reads the file again.
	after := stand.Plan(target, standOf())
	if len(after.Steps) != 0 || len(after.Blockers) != 0 || !slices.Equal(after.Notes, []stand.Note{{Code: stand.NoteConfig, Path: "config.log_level"}}) {
		t.Fatalf("plan after the restart %+v", after)
	}
}

// standGet asks for the stand as b and returns status and body.
func standGet(t *testing.T, h http.Handler, b *browser) (int, string, http.Header) {
	t.Helper()
	req := httptest.NewRequest("GET", standPath, nil)
	req.Header.Set("Origin", b.origin)
	if b.cookie != nil {
		req.AddCookie(&http.Cookie{Name: b.cookie.Name, Value: b.cookie.Value})
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec.Code, rec.Body.String(), rec.Header()
}

func TestStandWiring(t *testing.T) {
	ctx := context.Background()
	st := storetest.New(t)
	log, err := audit.New(st, audit.Options{Key: testKey})
	if err != nil {
		t.Fatal(err)
	}
	clientSecret, err := oidc.SetClient(ctx, st, log, cliActor, surfaceManifest(), []string{wiredRedirect}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	c, h, code := newWiredCore(t, st)
	t.Cleanup(c.ingress.Close)

	anon := newBrowser(t, h)
	if status, _, _ := standGet(t, h, anon); status != http.StatusUnauthorized {
		t.Fatalf("without sign-in: %d", status)
	}

	admin := newBrowser(t, h)
	adminID := admin.setup(code)
	const aiKey = "sk-stand-test-4f9a1c0e7b"
	if _, err := c.ai.Set(ctx, cliActor, ai.Input{BaseURL: "https://api.mistral.example/v1", Model: "mistral-small", APIKey: aiKey,
		Tasks: []string{ai.TaskImportMapping}, Country: "FR", Recipient: "Mistral AI SAS"}); err != nil {
		t.Fatal(err)
	}
	memberID := admin.want(admin.do("POST", members.Prefix, map[string]string{"given_name": "Ottilie", "family_name": "Quastenflosser", "joined_on": "2019-04-01"}), http.StatusCreated).str("id")
	member, accountID, invitedMemberID := invited(t, h, admin, "Klausdieter")
	by := audit.Actor{Type: audit.ActorUser, ID: adminID}
	if _, err := c.roles.CreateRole(ctx, by, "vorstand", "Vorstand", []access.Right{access.ClubWrite, access.MembersRead}); err != nil {
		t.Fatal(err)
	}
	if err := c.roles.AssignAs(ctx, by, accountID, "vorstand"); err != nil {
		t.Fatal(err)
	}
	// Both rights are missing, and the answer names both.
	if status, body, header := standGet(t, h, member); status != http.StatusForbidden ||
		body != `{"error":"forbidden","rights":["core.roles.read","core.system.read"]}`+"\n" || header.Get("Cache-Control") != "no-store" {
		t.Fatalf("without core.system.read: %d %v %s", status, header, body)
	}
	// The stand shows every role definition: system.read alone is not enough.
	technik, technikID, _ := invited(t, h, admin, "Technik")
	if _, err := c.roles.CreateRole(ctx, by, "technik", "Technik", []access.Right{access.SystemRead}); err != nil {
		t.Fatal(err)
	}
	if err := c.roles.AssignAs(ctx, by, technikID, "technik"); err != nil {
		t.Fatal(err)
	}
	if status, body, _ := standGet(t, h, technik); status != http.StatusForbidden || body != `{"error":"forbidden","rights":["core.roles.read"]}`+"\n" {
		t.Fatalf("with core.system.read only: %d %s", status, body)
	}

	status, body, header := standGet(t, h, admin)
	if status != http.StatusOK || header.Get("Content-Type") != "application/json" || header.Get("Cache-Control") != "no-store" {
		t.Fatalf("admin: %d %v\n%s", status, header, body)
	}
	s, err := stand.Decode([]byte(body))
	if err != nil {
		t.Fatalf("not a stand: %v\n%s", err, body)
	}
	if string(stand.Encode(s)) != body {
		t.Fatalf("answer is not the encoded stand:\n%s", body)
	}
	if s.Modules != nil || !strings.Contains(body, `"modules": null`) {
		t.Fatalf("without supervisor: modules %v", s.Modules)
	}
	schema, err := st.SchemaVersion(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if s.Core.Version != version.Version || s.Core.Schema != schema || s.Config["public_url"] != config.Defaults().PublicURL ||
		len(s.Config) != len(config.Keys()) {
		t.Fatalf("stand: %+v", s)
	}
	i := slices.IndexFunc(s.Roles, func(r stand.Role) bool { return r.ID == "vorstand" })
	if i < 0 || s.Roles[i].Name != "Vorstand" || s.Roles[i].Builtin || !slices.Equal(s.Roles[i].Rights, []string{"core.club.write", "core.members.read"}) {
		t.Fatalf("roles: %+v", s.Roles)
	}
	if !slices.ContainsFunc(s.Roles, func(r stand.Role) bool { return r.ID == "admin" && r.Builtin }) {
		t.Fatalf("no admin role: %+v", s.Roles)
	}

	// No secrets, no members, accounts or assignments.
	secrets := map[string]string{
		"core key (hex)":    hex.EncodeToString(testKey),
		"core key (base64)": base64.StdEncoding.EncodeToString(testKey),
		"core key (url)":    base64.RawURLEncoding.EncodeToString(testKey),
		"client secret":     clientSecret,
		"AI API key":        aiKey,
		"AI host":           "mistral",
		"session":           admin.cookie.Value,
		"member session":    member.cookie.Value,
		"given name":        "Ottilie",
		"family name":       "Quastenflosser",
		"invited name":      "Klausdieter",
		"member id":         memberID,
		"invited member id": invitedMemberID,
		"admin account":     adminID,
		"account":           accountID,
		"technik account":   technikID,
	}
	for what, v := range secrets {
		if v == "" {
			t.Fatalf("%s is empty", what)
		}
		if strings.Contains(body, v) {
			t.Errorf("the stand contains the %s", what)
		}
	}

	// With a supervisor: its modules with version and digest.
	const digest = "sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	c.supervisorSocket = supervisorSocket(t, `{"modules":[
		{"id":"kasse","name":{"en":"Till"},"version":"2026.10.1","digest":"`+digest+`","installed_at":"2026-10-24T10:00:00Z",
		 "database":"postgres","state":"exited","health":"","db_state":"exited","db_health":"",
		 "resources":{"memory_limit_mb":384,"cpu_limit":1.5,"memory_used_bytes":0,"cpu_percent":0}},
		{"id":"imkerei","name":{"de":"Imkerei"},"version":"2026.10.0","installed_at":"2026-10-23T10:00:00Z",
		 "database":"","state":"running","health":"","db_state":"","db_health":"",
		 "resources":{"memory_limit_mb":64,"cpu_limit":0.5,"memory_used_bytes":1048576,"cpu_percent":0.5}}]}`)
	if h, _, err = newHandler(c); err != nil {
		t.Fatal(err)
	}
	status, body, _ = standGet(t, h, admin)
	if s, err = stand.Decode([]byte(body)); status != http.StatusOK || err != nil {
		t.Fatalf("with supervisor: %d %v\n%s", status, err, body)
	}
	want := []stand.Module{{ID: "imkerei", Version: "2026.10.0"}, {ID: "kasse", Version: "2026.10.1", Digest: digest}}
	if !slices.Equal(s.Modules, want) {
		t.Fatalf("modules: %+v", s.Modules)
	}

	// A supervisor that does not answer, or not as it should: no stand.
	for name, socket := range map[string]string{
		"unreachable": filepath.Join(t.TempDir(), "none.sock"),
		"invalid":     supervisorSocket(t, `{"modules": 7}`),
	} {
		c.supervisorSocket = socket
		if h, _, err = newHandler(c); err != nil {
			t.Fatal(err)
		}
		if status, body, _ := standGet(t, h, admin); status != http.StatusServiceUnavailable || !strings.Contains(body, `"supervisor_unavailable"`) {
			t.Fatalf("%s supervisor: %d %s", name, status, body)
		}
	}
	if status, _, _ := standGet(t, h, member); status != http.StatusForbidden {
		t.Fatalf("without core.system.read, supervisor down: %d", status)
	}
}
