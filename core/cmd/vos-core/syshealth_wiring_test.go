package main

import (
	"context"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"codeberg.org/oerm/vereinos/core/internal/store/storetest"
	"codeberg.org/oerm/vereinos/core/internal/syshealth"
	"codeberg.org/oerm/vereinos/core/internal/transport"
)

// The state through the real handler: 401 without sign-in, 403 without
// core.system.read, the checks for admin; a run notifies admin; a refusal
// of the transport lands in the error list.
func TestSysHealthWiring(t *testing.T) {
	c, h, code := newWiredCore(t, storetest.New(t))
	t.Cleanup(c.ingress.Close)
	anon := newBrowser(t, h)
	anon.want(anon.do("GET", syshealth.HealthPath, nil), http.StatusUnauthorized)

	admin := newBrowser(t, h)
	adminID := admin.setup(code)
	member, _, _ := invited(t, h, admin, "Klausdieter")
	r := member.want(member.do("GET", syshealth.HealthPath, nil), http.StatusForbidden)
	if rights, _ := r.body["rights"].([]any); len(rights) != 1 || rights[0] != "core.system.read" {
		t.Fatalf("403 body %v", r.body)
	}

	r = admin.want(admin.do("GET", syshealth.HealthPath+"?refresh=1", nil), http.StatusOK)
	checks, _ := r.body["checks"].([]any)
	got := map[string]string{}
	for _, raw := range checks {
		ch, _ := raw.(map[string]any)
		got[ch["id"].(string)] = ch["level"].(string) + " " + ch["code"].(string)
	}
	// No backup in the audit log, TLS off in tests, no supervisor.
	if got["backup"] != "warn backup_missing" || got["tls"] != "ok tls_off" || got["modules"] != "unknown supervisor_off" ||
		got["core_update"] != "unknown update_not_configured" || r.str("status") != "warn" || r.header.Get("Cache-Control") != "no-store" {
		t.Fatalf("checks %v, status %s", got, r.str("status"))
	}

	c.health.RunOnce(context.Background())
	var n int
	if err := c.st.DB().QueryRow(`SELECT count(*) FROM notifications WHERE account_id = ? AND source = ? AND kind = 'system.backup'`, adminID, syshealth.Source).Scan(&n); err != nil || n != 1 {
		t.Fatalf("notifications of admin: %d, %v", n, err)
	}

	c.health.Record(syshealth.AreaTransport, transport.CodeStructureConflict)
	r = admin.want(admin.do("GET", syshealth.HealthPath, nil), http.StatusOK)
	events, _ := r.body["events"].([]any)
	if first, _ := events[0].(map[string]any); first["area"] != "transport" || first["code"] != "structure_conflict" || first["at"] == "" {
		t.Fatalf("events %v", events)
	}
}

// The data root of Docker in the check is the one of the package.
func TestDockerDataDir(t *testing.T) {
	unit, err := os.ReadFile(filepath.Join("..", "..", "..", "packaging", "systemd", "vos-docker.service"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(unit), "--data-root "+dockerDataDir) {
		t.Fatalf("vos-docker.service does not use --data-root %s", dockerDataDir)
	}
}
