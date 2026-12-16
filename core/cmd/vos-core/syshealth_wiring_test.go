package main

import (
	"context"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/vereinos/vereinos/core/internal/backup"
	"github.com/vereinos/vereinos/core/internal/backupstatus"

	"github.com/vereinos/vereinos/core/internal/store/storetest"
	"github.com/vereinos/vereinos/core/internal/syshealth"
	"github.com/vereinos/vereinos/core/internal/transport"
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
	// No backup key in tests, TLS off, no supervisor.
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

// One start of the core builds the backup status once: the backup API and
// the system state share it.
func TestBackupStatusBuiltOnce(t *testing.T) {
	var n int
	backupStatusTestOptions = func(*backupstatus.Options) { n++ }
	t.Cleanup(func() { backupStatusTestOptions = nil })
	c, _, _ := newWiredCore(t, storetest.New(t))
	t.Cleanup(c.ingress.Close)
	if n != 1 || c.backups == nil {
		t.Fatalf("newBackupStatus ran %d times, source %v", n, c.backups)
	}
}

// The check "backup" gets the summary of the backup status unchanged.
func TestBackupStatusAdapter(t *testing.T) {
	now := time.Now().UTC().Truncate(time.Second)
	for _, tt := range []struct {
		name   string
		key    bool
		backup bool
		run    *backup.Run
		want   syshealth.BackupState
	}{
		{name: "nothing set up"},
		{name: "key, no backup yet", key: true, want: syshealth.BackupState{Configured: true}},
		{name: "backup", key: true, backup: true, want: syshealth.BackupState{Configured: true, LastSuccess: now.Add(-time.Hour)}},
		{name: "failure after the backup", key: true, backup: true, run: &backup.Run{At: now, Result: backup.RunFailed, Code: "locked"},
			want: syshealth.BackupState{Configured: true, LastSuccess: now.Add(-time.Hour), LastFailure: now, FailureCode: "locked"}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			recipients, dir := filepath.Join(t.TempDir(), "backup-recipients.txt"), t.TempDir()
			if tt.key {
				if _, _, err := backup.Keygen(recipients, now); err != nil {
					t.Fatal(err)
				}
			}
			if tt.backup {
				name := backup.FileName(backup.KindCore, now.Add(-time.Hour))
				for _, n := range []string{name, name + backup.SumSuffix} {
					if err := os.WriteFile(filepath.Join(dir, n), nil, 0o600); err != nil {
						t.Fatal(err)
					}
				}
			}
			if tt.run != nil {
				if err := backup.WriteRun(dir, backup.KindCore, *tt.run); err != nil {
					t.Fatal(err)
				}
			}
			src, err := backupstatus.New(backupstatus.Options{Recipients: recipients, CoreDir: dir})
			if err != nil {
				t.Fatal(err)
			}
			got, err := backupStatus{src: src}.BackupState(context.Background())
			if err != nil || !got.LastSuccess.Equal(tt.want.LastSuccess) || !got.LastFailure.Equal(tt.want.LastFailure) ||
				got.Configured != tt.want.Configured || got.FailureCode != tt.want.FailureCode {
				t.Fatalf("got %+v, %v; want %+v", got, err, tt.want)
			}
		})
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
