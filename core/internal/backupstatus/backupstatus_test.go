package backupstatus

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/vereinos/vereinos/core/internal/backup"
	"github.com/vereinos/vereinos/core/internal/modules"
)

var now = time.Date(2026, 11, 19, 12, 0, 0, 0, time.UTC)

type fakeSup struct {
	mods []modules.Status
	ov   modules.BackupOverview
	err  error
}

func (f *fakeSup) Modules(context.Context) ([]modules.Status, error) { return f.mods, f.err }
func (f *fakeSup) BackupOverview(context.Context) (modules.BackupOverview, error) {
	return f.ov, f.err
}

// env is a recipients file made age ago (none for age 0) and an empty
// backup directory of the core.
type env struct {
	recipients, coreDir         string
	offsiteConfig, offsiteState string
}

func newEnv(t *testing.T, age time.Duration) env {
	t.Helper()
	etc, state := t.TempDir(), t.TempDir()
	e := env{recipients: filepath.Join(etc, "backup-recipients.txt"), coreDir: t.TempDir(),
		offsiteConfig: filepath.Join(etc, "backup-offsite.json"), offsiteState: filepath.Join(state, "status.json")}
	if age > 0 {
		if _, _, err := backup.Keygen(e.recipients, now.Add(-age)); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(e.recipients, now.Add(-age), now.Add(-age)); err != nil {
			t.Fatal(err)
		}
	}
	return e
}

// coreBackup puts a complete core backup made age ago into the directory.
func (e env) coreBackup(t *testing.T, age time.Duration, sum bool) {
	t.Helper()
	name := backup.FileName(backup.KindCore, now.Add(-age))
	names := []string{name}
	if sum {
		names = append(names, name+backup.SumSuffix)
	}
	for _, n := range names {
		if err := os.WriteFile(filepath.Join(e.coreDir, n), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

func (e env) run(t *testing.T, r backup.Run) {
	t.Helper()
	if err := backup.WriteRun(e.coreDir, backup.KindCore, r); err != nil {
		t.Fatal(err)
	}
}

func modBackup(id string, age time.Duration, sum bool) modules.Backup {
	at := now.Add(-age)
	return modules.Backup{Module: id, File: backup.FileName(backup.ModuleKind(id), at), CreatedAt: at, Checksum: sum}
}

func TestReport(t *testing.T) {
	const old = 10 * 24 * time.Hour
	type want struct {
		level, supervisor string
		grace             bool
		// parts maps each part to whether it warns.
		parts map[string]bool
	}
	cases := []struct {
		name  string
		setup func(t *testing.T) (env, Supervisor)
		want  want
	}{
		{"off without recipients", func(t *testing.T) (env, Supervisor) {
			e := newEnv(t, 0)
			e.coreBackup(t, time.Hour, true)
			return e, nil
		}, want{LevelOff, SupervisorOff, false, map[string]bool{PartCore: false}}},
		{"ok", func(t *testing.T) (env, Supervisor) {
			e := newEnv(t, old)
			e.coreBackup(t, time.Hour, true)
			e.run(t, backup.OKRun(now.Add(-time.Hour)))
			return e, nil
		}, want{LevelOK, SupervisorOff, false, map[string]bool{PartCore: false}}},
		{"47 h ok", func(t *testing.T) (env, Supervisor) {
			e := newEnv(t, old)
			e.coreBackup(t, 47*time.Hour, true)
			return e, nil
		}, want{LevelOK, SupervisorOff, false, map[string]bool{PartCore: false}}},
		{"49 h warning", func(t *testing.T) (env, Supervisor) {
			e := newEnv(t, old)
			e.coreBackup(t, 49*time.Hour, true)
			return e, nil
		}, want{LevelWarning, SupervisorOff, false, map[string]bool{PartCore: true}}},
		{"newest without checksum file", func(t *testing.T) (env, Supervisor) {
			e := newEnv(t, old)
			e.coreBackup(t, 50*time.Hour, true)
			e.coreBackup(t, time.Hour, false)
			return e, nil
		}, want{LevelWarning, SupervisorOff, false, map[string]bool{PartCore: true}}},
		{"no backup", func(t *testing.T) (env, Supervisor) { return newEnv(t, old), nil },
			want{LevelWarning, SupervisorOff, false, map[string]bool{PartCore: true}}},
		{"last run failed", func(t *testing.T) (env, Supervisor) {
			e := newEnv(t, old)
			e.coreBackup(t, 20*time.Hour, true)
			e.run(t, backup.FailedRun(now.Add(-time.Hour), backup.CodeLocked))
			return e, nil
		}, want{LevelWarning, SupervisorOff, false, map[string]bool{PartCore: true}}},
		{"grace period", func(t *testing.T) (env, Supervisor) {
			e := newEnv(t, time.Hour)
			e.run(t, backup.FailedRun(now.Add(-time.Hour), backup.CodeFailed))
			return e, nil
		}, want{LevelOK, SupervisorOff, true, map[string]bool{PartCore: false}}},
		{"supervisor gone", func(t *testing.T) (env, Supervisor) {
			e := newEnv(t, old)
			e.coreBackup(t, time.Hour, true)
			return e, &fakeSup{err: errors.New("dial unix: no such file")}
		}, want{LevelUnknown, SupervisorUnavailable, false, map[string]bool{PartCore: false}}},
		{"supervisor gone, core too old", func(t *testing.T) (env, Supervisor) {
			e := newEnv(t, old)
			e.coreBackup(t, 49*time.Hour, true)
			return e, &fakeSup{err: errors.New("timeout")}
		}, want{LevelWarning, SupervisorUnavailable, false, map[string]bool{PartCore: true}}},
		{"modules", func(t *testing.T) (env, Supervisor) {
			e := newEnv(t, old)
			e.coreBackup(t, time.Hour, true)
			return e, &fakeSup{
				mods: []modules.Status{{ID: "imkerei", Database: "postgres"}, {ID: "chor"}, {ID: "info"}, {ID: "kasse", Database: "postgres"}},
				ov: modules.BackupOverview{
					Backups: []modules.Backup{
						modBackup("imkerei", 2*time.Hour, true), modBackup("imkerei", 30*time.Hour, true),
						// sqlite: the supervisor names no database, the backup tells.
						modBackup("chor", 60*time.Hour, true),
						// removed meanwhile: no part
						modBackup("alt", time.Hour, true),
						// without checksum file: not complete
						modBackup("kasse", time.Hour, false),
					},
					LastRuns: []modules.BackupRun{{Module: "imkerei", Run: backup.OKRun(now.Add(-2 * time.Hour))}, {Module: "alt", Run: backup.FailedRun(now, "failed")}},
				},
			}
		}, want{LevelWarning, SupervisorOK, false, map[string]bool{PartCore: false, "chor": true, "imkerei": false, "kasse": true}}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			e, sup := tc.setup(t)
			src, err := New(Options{Recipients: e.recipients, CoreDir: e.coreDir, OffsiteConfig: e.offsiteConfig, OffsiteStatus: e.offsiteState, Supervisor: sup, Now: func() time.Time { return now }})
			if err != nil {
				t.Fatal(err)
			}
			r := src.Report(context.Background())
			if r.Level != tc.want.level || r.Supervisor != tc.want.supervisor || r.Grace != tc.want.grace {
				t.Fatalf("level %s supervisor %s grace %v, want %+v", r.Level, r.Supervisor, r.Grace, tc.want)
			}
			if len(r.Parts) != len(tc.want.parts) || r.Parts[0].Part != PartCore {
				t.Fatalf("parts %+v", r.Parts)
			}
			for i, p := range r.Parts {
				warn, ok := tc.want.parts[p.Part]
				if !ok || warn != p.Warning {
					t.Errorf("part %s: warning %v, want %v (%v)", p.Part, p.Warning, warn, ok)
				}
				if i > 1 && r.Parts[i-1].Part >= p.Part {
					t.Errorf("modules not sorted: %+v", r.Parts)
				}
				if (p.LastOK == nil) != (p.AgeHours == nil) {
					t.Errorf("part %s: last_ok %v, age %v", p.Part, p.LastOK, p.AgeHours)
				}
			}
		})
	}
}

func TestReportDetails(t *testing.T) {
	e := newEnv(t, 10*24*time.Hour)
	e.coreBackup(t, 47*time.Hour+59*time.Minute, true)
	e.run(t, backup.FailedRun(now.Add(-time.Hour), backup.CodeNoRecipients))
	src, _ := New(Options{Recipients: e.recipients, CoreDir: e.coreDir, OffsiteConfig: e.offsiteConfig, OffsiteStatus: e.offsiteState, Now: func() time.Time { return now }})
	p := src.Report(context.Background()).Parts[0]
	if *p.AgeHours != 47 || !p.LastOK.Equal(now.Add(-47*time.Hour-59*time.Minute)) || !p.LastRun.Equal(now.Add(-time.Hour)) ||
		p.Result != backup.RunFailed || p.Code != backup.CodeNoRecipients || !p.Warning {
		t.Fatalf("%+v", p)
	}
}

func TestSummary(t *testing.T) {
	t1, t2, t3 := now.Add(-3*time.Hour), now.Add(-2*time.Hour), now.Add(-time.Hour)
	cases := []struct {
		name string
		r    Report
		want Summary
	}{
		{"off", Report{Key: backup.RecipientsMissing, Parts: []Part{{Part: PartCore}}}, Summary{}},
		{"oldest of the newest", Report{Key: backup.RecipientsOK, Parts: []Part{{Part: PartCore, LastOK: &t3}, {Part: "a", LastOK: &t1}, {Part: "b", LastOK: &t2}}},
			Summary{Configured: true, LastSuccess: t1}},
		{"a part without backup", Report{Key: backup.RecipientsOK, Parts: []Part{{Part: PartCore, LastOK: &t3}, {Part: "a"}}},
			Summary{Configured: true}},
		{"newest failure", Report{Key: backup.RecipientsOK, Parts: []Part{
			{Part: PartCore, LastOK: &t1, LastRun: &t2, Result: backup.RunFailed, Code: "locked"},
			{Part: "a", LastOK: &t1, LastRun: &t3, Result: backup.RunFailed, Code: "failed"},
		}}, Summary{Configured: true, LastSuccess: t1, LastFailure: t3, FailureCode: "failed"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.r.Summary(); got != tc.want {
				t.Fatalf("%+v, want %+v", got, tc.want)
			}
		})
	}
}

// The log names only the kind of a failure, never the text of the error
// with its path (as TestLogsCarryNoErrorTexts of syshealth).
func TestLogsCarryNoErrorTexts(t *testing.T) {
	e := newEnv(t, 48*time.Hour)
	// The core directory is a file: reading it fails with its path in the error.
	secret := filepath.Join(t.TempDir(), "geheim-backups")
	if err := os.WriteFile(secret, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	var logs bytes.Buffer
	sup := &fakeSup{err: fmt.Errorf("modules: %w", &net.OpError{Op: "dial", Net: "unix", Addr: &net.UnixAddr{Name: "/run/geheim/supervisor.sock"}, Err: syscall.ECONNREFUSED})}
	s, err := New(Options{Recipients: e.recipients, CoreDir: secret, OffsiteConfig: e.offsiteConfig, OffsiteStatus: e.offsiteState,
		Supervisor: sup, Now: func() time.Time { return now }, Logger: slog.New(slog.NewTextHandler(&logs, nil))})
	if err != nil {
		t.Fatal(err)
	}
	if r := s.Report(context.Background()); r.Supervisor != SupervisorUnavailable {
		t.Fatalf("report %+v", r)
	}
	out := logs.String()
	for _, bad := range []string{"geheim", "supervisor.sock", "not a directory", "err="} {
		if strings.Contains(out, bad) {
			t.Errorf("logs contain %q: %s", bad, out)
		}
	}
	for _, want := range []string{"kind=unreachable", "kind=failed"} {
		if !strings.Contains(out, want) {
			t.Errorf("logs lack %q: %s", want, out)
		}
	}
}

func TestErrKind(t *testing.T) {
	for _, tt := range []struct {
		err  error
		want string
	}{
		{fmt.Errorf("x: %w", context.DeadlineExceeded), "timeout"},
		{context.Canceled, "canceled"},
		{&fs.PathError{Op: "open", Path: "/x", Err: fs.ErrNotExist}, "not_found"},
		{&fs.PathError{Op: "open", Path: "/x", Err: fs.ErrPermission}, "permission"},
		{syscall.ECONNREFUSED, "unreachable"},
		{&net.OpError{Op: "dial", Err: errors.New("no route")}, "unreachable"},
		{&net.DNSError{Err: "no such host", Name: "nas.example"}, "unreachable"},
		{fmt.Errorf("x: %w", &net.DNSError{Err: "no such host", Name: "nas.example", IsNotFound: true}), "unreachable"},
		{errors.New("other"), "failed"},
	} {
		if got := errKind(tt.err); got != tt.want {
			t.Errorf("errKind(%v) = %q, want %q", tt.err, got, tt.want)
		}
	}
}
