package syshealth

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net"
	"reflect"
	"syscall"
	"testing"
	"time"

	"github.com/vereinos/vereinos/core/internal/certs"
	"github.com/vereinos/vereinos/core/internal/modules"
)

var t0 = time.Date(2026, 11, 18, 12, 0, 0, 0, time.UTC) // Wednesday of ISO week 47

const (
	hour = time.Hour
	day  = 24 * time.Hour
	mib  = uint64(1) << 20
	gib  = uint64(1) << 30
)

func TestBackupCheck(t *testing.T) {
	for _, tt := range []struct {
		name  string
		st    BackupState
		level Level
		code  string
		days  string
	}{
		{"never ran", BackupState{}, Warn, CodeBackupMissing, ""},
		{"not configured", BackupState{Configured: false, LastSuccess: t0.Add(-hour)}, Warn, CodeBackupMissing, ""},
		{"fresh", BackupState{Configured: true, LastSuccess: t0.Add(-hour)}, OK, CodeOK, "0"},
		{"exactly 48 h", BackupState{Configured: true, LastSuccess: t0.Add(-48 * hour)}, OK, CodeOK, "2"},
		{"just over 48 h", BackupState{Configured: true, LastSuccess: t0.Add(-48*hour - time.Second)}, Warn, CodeBackupStale, "2"},
		{"exactly 7 days", BackupState{Configured: true, LastSuccess: t0.Add(-7 * day)}, Warn, CodeBackupStale, "7"},
		{"just over 7 days", BackupState{Configured: true, LastSuccess: t0.Add(-7*day - time.Second)}, Error, CodeBackupStale, "7"},
		{"failed after success", BackupState{Configured: true, LastSuccess: t0.Add(-2 * day), LastFailure: t0.Add(-hour), FailureCode: "no_recipients"}, Error, CodeBackupFailed, "2"},
		{"failed, never succeeded", BackupState{Configured: true, LastFailure: t0.Add(-hour)}, Error, CodeBackupFailed, ""},
		{"failure before success", BackupState{Configured: true, LastSuccess: t0.Add(-hour), LastFailure: t0.Add(-2 * hour)}, OK, CodeOK, "0"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			c := backupCheck(tt.st, t0)[0]
			if c.ID != CheckBackup || c.Level != tt.level || c.Code != tt.code || c.Detail["days"] != tt.days {
				t.Fatalf("got %+v, want %s %s days %q", c, tt.level, tt.code, tt.days)
			}
		})
	}
}

// Criterion 11 of K3-i: the off-site copy.
func TestOffsiteCheck(t *testing.T) {
	for _, tt := range []struct {
		name  string
		st    OffsiteState
		level Level
		code  string
		days  string
	}{
		{"not set up", OffsiteState{}, OK, CodeOffsiteOff, ""},
		{"not set up, old status", OffsiteState{LastOK: t0.Add(-30 * day)}, OK, CodeOffsiteOff, ""},
		{"set up, never ran", OffsiteState{Configured: true}, Warn, CodeOffsiteMissing, ""},
		{"fresh", OffsiteState{Configured: true, LastRun: t0.Add(-hour), LastOK: t0.Add(-hour)}, OK, CodeOK, "0"},
		{"exactly 48 h", OffsiteState{Configured: true, LastOK: t0.Add(-48 * hour)}, OK, CodeOK, "2"},
		{"just over 48 h", OffsiteState{Configured: true, LastOK: t0.Add(-48*hour - time.Second)}, Warn, CodeOffsiteStale, "2"},
		{"just over 7 days", OffsiteState{Configured: true, LastOK: t0.Add(-7*day - time.Second)}, Error, CodeOffsiteStale, "7"},
		{"failed after success", OffsiteState{Configured: true, LastOK: t0.Add(-2 * day), LastRun: t0.Add(-hour), Failed: true, Code: "quota"}, Error, CodeOffsiteFailed, "2"},
		{"failed, never succeeded", OffsiteState{Configured: true, LastRun: t0.Add(-hour), Failed: true, Code: "auth"}, Error, CodeOffsiteFailed, ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			c := offsiteCheck(tt.st, t0)[0]
			if c.ID != CheckBackupOffsite || c.Level != tt.level || c.Code != tt.code || c.Detail["days"] != tt.days {
				t.Fatalf("got %+v, want %s %s days %q", c, tt.level, tt.code, tt.days)
			}
			if tt.code == CodeOffsiteFailed && c.Detail["code"] != tt.st.Code {
				t.Errorf("detail %v", c.Detail)
			}
		})
	}
}

type offsiteFunc func() (OffsiteState, error)

func (f offsiteFunc) OffsiteState(context.Context) (OffsiteState, error) { return f() }

func TestOffsiteUnreadable(t *testing.T) {
	s, err := New(Options{Offsite: offsiteFunc(func() (OffsiteState, error) { return OffsiteState{}, errors.New("x") }), Logger: slog.New(slog.DiscardHandler)})
	if err != nil {
		t.Fatal(err)
	}
	for _, src := range []*Service{s, {log: slog.New(slog.DiscardHandler)}} {
		c := src.offsite(context.Background(), t0)[0]
		if c.ID != CheckBackupOffsite || c.Level != Unknown || c.Code != CodeBackupUnreadable {
			t.Errorf("%+v", c)
		}
	}
}

func TestTLSCheck(t *testing.T) {
	valid := func(left time.Duration) certs.HostStatus {
		return certs.HostStatus{Host: "verein.example", State: "valid", NotAfter: t0.Add(left)}
	}
	for _, tt := range []struct {
		name  string
		hosts []certs.HostStatus
		level Level
		code  string
	}{
		{"no hosts", nil, OK, CodeOK},
		{"60 days left", []certs.HostStatus{valid(60 * day)}, OK, CodeOK},
		{"exactly 14 days", []certs.HostStatus{valid(14 * day)}, OK, CodeOK},
		{"just under 14 days", []certs.HostStatus{valid(14*day - time.Second)}, Warn, CodeTLSExpiring},
		{"exactly 3 days", []certs.HostStatus{valid(3 * day)}, Warn, CodeTLSExpiring},
		{"just under 3 days", []certs.HostStatus{valid(3*day - time.Second)}, Error, CodeTLSExpiring},
		{"expired", []certs.HostStatus{valid(-day)}, Error, CodeTLSExpiring},
		{"worst host counts", []certs.HostStatus{valid(60 * day), valid(10 * day)}, Warn, CodeTLSExpiring},
		{"paused", []certs.HostStatus{valid(60 * day), {Host: "x.verein.example", State: "paused"}}, Error, CodeTLSPaused},
		{"pending without certificate", []certs.HostStatus{{Host: "verein.example", State: "pending"}}, OK, CodeTLSPending},
	} {
		t.Run(tt.name, func(t *testing.T) {
			c := tlsCheck(tt.hosts, t0)[0]
			if c.Level != tt.level || c.Code != tt.code {
				t.Fatalf("got %+v, want %s %s", c, tt.level, tt.code)
			}
		})
	}
}

func TestTLSOffAndUnreadable(t *testing.T) {
	s, _ := New(Options{TLSOff: true})
	if c := s.tls(context.Background(), t0)[0]; c.Level != OK || c.Code != CodeTLSOff {
		t.Fatalf("off: %+v", c)
	}
	s, _ = New(Options{Certs: func(context.Context) ([]certs.HostStatus, error) { return nil, errors.New("db gone") }})
	if c := s.tls(context.Background(), t0)[0]; c.Level != Unknown || c.Code != CodeTLSUnreadable {
		t.Fatalf("unreadable: %+v", c)
	}
}

func TestDiskLevel(t *testing.T) {
	// 100 GiB with no reserved blocks: avail = free.
	size := 100 * gib
	at := func(usedPercent uint64) Usage {
		free := size - size*usedPercent/100
		return Usage{Total: size, Free: free, Avail: free}
	}
	for _, tt := range []struct {
		name    string
		u       Usage
		level   Level
		percent string
	}{
		{"half full", at(50), OK, "50"},
		{"84 %", at(84), OK, "84"},
		{"85 %", at(85), Warn, "85"},
		{"94 %", at(94), Warn, "94"},
		{"95 %", at(95), Error, "95"},
		{"exactly 2 GiB free", Usage{Total: 10 * gib, Free: 2 * gib, Avail: 2 * gib}, OK, "80"},
		{"just under 2 GiB free", Usage{Total: 12 * gib, Free: 2*gib - 1, Avail: 2*gib - 1}, Warn, "84"},
		{"small disk, 1 GiB free", Usage{Total: 8 * gib, Free: 4 * gib, Avail: 1 * gib}, Warn, "80"},
		{"exactly 500 MiB free", Usage{Total: 4 * gib, Free: 3 * gib, Avail: 500 * mib}, Warn, "68"},
		{"just under 500 MiB free", Usage{Total: 4 * gib, Free: 3 * gib, Avail: 500*mib - 1}, Error, "68"},
		{"empty file system", Usage{}, Error, "0"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			l, d := diskLevel(tt.u)
			if l != tt.level || d["percent"] != tt.percent {
				t.Fatalf("got %s %v, want %s %s %%", l, d, tt.level, tt.percent)
			}
		})
	}
}

func TestDiskCheck(t *testing.T) {
	ok := Usage{Total: 100 * gib, Free: 50 * gib, Avail: 50 * gib}
	full := Usage{Total: 100 * gib, Free: 1 * gib, Avail: 1 * gib}
	for _, tt := range []struct {
		name  string
		fs    map[string]any // path → Usage or error
		level Level
		code  string
		area  string
	}{
		{"both fine", map[string]any{"/d": ok, "/docker": ok}, OK, CodeOK, "data"},
		{"docker full", map[string]any{"/d": ok, "/docker": full}, Error, CodeDiskLow, "docker"},
		{"no docker here", map[string]any{"/d": ok, "/docker": fs.ErrNotExist}, OK, CodeOK, "data"},
		{"docker not readable", map[string]any{"/d": ok, "/docker": fs.ErrPermission}, Unknown, CodeDiskUnreadable, "docker"},
		{"data dir missing", map[string]any{"/d": fs.ErrNotExist, "/docker": ok}, Unknown, CodeDiskUnreadable, "data"},
		{"no statfs here", map[string]any{"/d": ErrUnsupported, "/docker": ok}, Unknown, CodeDiskUnsupported, ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s, err := New(Options{
				Disks: []Disk{{Area: "data", Path: "/d"}, {Area: "docker", Path: "/docker"}},
				Statfs: func(p string) (Usage, error) {
					switch v := tt.fs[p].(type) {
					case Usage:
						return v, nil
					case error:
						return Usage{}, fmt.Errorf("statfs %s: %w", p, v)
					}
					return Usage{}, errors.New("unexpected path")
				},
			})
			if err != nil {
				t.Fatal(err)
			}
			c := s.disk(context.Background(), t0)[0]
			if c.Level != tt.level || c.Code != tt.code || c.Detail["area"] != tt.area {
				t.Fatalf("got %+v, want %s %s area %q", c, tt.level, tt.code, tt.area)
			}
		})
	}
}

// fakeModules is the supervisor of the tests.
type fakeModules struct {
	mods   []modules.Status
	cat    []modules.CatalogModule
	err    error
	catErr error
}

func (f *fakeModules) Modules(context.Context) ([]modules.Status, error) { return f.mods, f.err }
func (f *fakeModules) Catalog(context.Context) ([]modules.CatalogModule, error) {
	return f.cat, f.catErr
}

func TestModuleChecks(t *testing.T) {
	running := modules.Status{ID: "chat", State: "running", Health: "healthy"}
	type want struct {
		level  Level
		code   string
		module string
	}
	for _, tt := range []struct {
		name string
		f    *fakeModules
		want []want
	}{
		{"all running", &fakeModules{mods: []modules.Status{running}}, []want{{OK, CodeOK, ""}}},
		{"no modules", &fakeModules{}, []want{{OK, CodeOK, ""}}},
		{"exited", &fakeModules{mods: []modules.Status{running, {ID: "imkerei", State: "exited"}}}, []want{{Error, CodeModuleDown, "imkerei"}}},
		{"unhealthy", &fakeModules{mods: []modules.Status{{ID: "chat", State: "running", Health: "unhealthy"}}}, []want{{Error, CodeModuleDown, "chat"}}},
		{"restarting", &fakeModules{mods: []modules.Status{{ID: "chat", State: "restarting"}}}, []want{{Error, CodeModuleDown, "chat"}}},
		{"database down", &fakeModules{mods: []modules.Status{{ID: "imkerei", State: "running", Database: "postgres", DBState: "exited"}}}, []want{{Error, CodeModuleDown, "imkerei"}}},
		{"starting", &fakeModules{mods: []modules.Status{{ID: "chat", State: "running", Health: "starting"}}}, []want{{OK, CodeOK, ""}}},
		{"updating", &fakeModules{mods: []modules.Status{{ID: "chat", State: "exited", Update: modules.UpdateRunning}}}, []want{{OK, CodeOK, ""}}},
		{"supervisor gone", &fakeModules{err: modules.ErrUnreachable}, []want{{Error, CodeSupervisorDown, ""}}},
		{"update available", &fakeModules{mods: []modules.Status{running},
			cat: []modules.CatalogModule{{ID: "chat", Installed: true, UpdateAvailable: true, Version: "2026.11.3"}, {ID: "kalender", UpdateAvailable: false}}},
			[]want{{Warn, CodeModuleUpdate, "chat"}}},
		{"down beats update", &fakeModules{mods: []modules.Status{{ID: "chat", State: "dead"}},
			cat: []modules.CatalogModule{{ID: "chat", Installed: true, UpdateAvailable: true, Version: "2026.11.3"}}},
			[]want{{Error, CodeModuleDown, "chat"}}},
		{"catalog fails", &fakeModules{mods: []modules.Status{running}, catErr: modules.ErrStatus}, []want{{OK, CodeOK, ""}}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s, _ := New(Options{Modules: tt.f})
			var got []want
			for _, c := range s.modules(context.Background(), t0) {
				got = append(got, want{c.Level, c.Code, c.Detail["module"]})
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("got %+v, want %+v", got, tt.want)
			}
		})
	}
	s, _ := New(Options{})
	if c := s.modules(context.Background(), t0)[0]; c.Level != Unknown || c.Code != CodeSupervisorOff {
		t.Fatalf("without supervisor: %+v", c)
	}
}

type fakeUpdate struct {
	version, kind string
	err           error
}

func (f fakeUpdate) Latest(context.Context) (string, string, error) { return f.version, f.kind, f.err }

func TestCoreUpdateCheck(t *testing.T) {
	for _, tt := range []struct {
		name  string
		src   UpdateSource
		level Level
		code  string
	}{
		{"not set up", nil, Unknown, CodeUpdateNotConfigured},
		{"current", fakeUpdate{}, OK, CodeOK},
		{"feature", fakeUpdate{version: "2026.12.0", kind: "feature"}, Warn, CodeUpdateAvailable},
		{"security", fakeUpdate{version: "2026.12.0", kind: "security"}, Error, CodeUpdateAvailable},
		{"failed", fakeUpdate{err: errors.New("offline")}, Unknown, CodeUpdateCheckFailed},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s, _ := New(Options{Update: tt.src})
			if c := s.coreUpdate(context.Background(), t0)[0]; c.Level != tt.level || c.Code != tt.code {
				t.Fatalf("got %+v, want %s %s", c, tt.level, tt.code)
			}
		})
	}
}

func TestClean(t *testing.T) {
	got := clean(map[string]string{"module": "chat", "path": "/var/lib/vereinos", "host": "verein.example", "code": "bad value/with slash", "days": "3"})
	if !reflect.DeepEqual(got, map[string]string{"module": "chat", "days": "3"}) {
		t.Fatalf("clean = %v", got)
	}
}

func TestErrKind(t *testing.T) {
	tests := []struct {
		name string
		err  error
		want string
	}{
		{"timeout", fmt.Errorf("x: %w", context.DeadlineExceeded), "timeout"},
		{"canceled", context.Canceled, "canceled"},
		{"no socket", &fs.PathError{Op: "open", Path: "/run/x.sock", Err: fs.ErrNotExist}, "unreachable"},
		{"refused", &net.OpError{Op: "dial", Net: "unix", Err: syscall.ECONNREFUSED}, "unreachable"},
		{"permission", &fs.PathError{Op: "open", Path: "/etc/x", Err: fs.ErrPermission}, "permission"},
		{"bare refused", syscall.ECONNREFUSED, "unreachable"},
		{"bare errno", syscall.EIO, "failed"},
		{"wrapped errno", fmt.Errorf("read: %w", syscall.EIO), "failed"},
		{"op error", &net.OpError{Op: "read", Net: "tcp", Err: errors.New("connection reset")}, "network"},
		{"dns", &net.DNSError{Err: "no such host", Name: "katalog.example"}, "network"},
		{"other", errors.New("bad answer from /run/x"), "failed"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := errKind(tt.err); got != tt.want {
				t.Fatalf("errKind = %q, want %q", got, tt.want)
			}
		})
	}
}
