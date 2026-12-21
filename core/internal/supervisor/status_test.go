package supervisor

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"os"
	"strings"
	"testing"
	"time"
)

// The status of a module tells the phase of an unfinished update, never
// its versions, digests or backup path.
func TestModuleStatusUpdate(t *testing.T) {
	for _, tc := range []struct {
		name  string
		mark  func(t *testing.T, dir string)
		want  string
		state string
	}{
		{"no update", nil, "", "running"},
		{"interrupted update", func(t *testing.T, dir string) {
			if err := writeUpdateMarker(dir, updateMarker{ID: "imkerei", From: "2026.10.0", To: "2026.11.0", StartedAt: time.Now()}); err != nil {
				t.Fatal(err)
			}
		}, "updating", "updating"},
		{"restore pending", func(t *testing.T, dir string) {
			if err := writeUpdateMarker(dir, updateMarker{ID: "imkerei", From: "2026.10.0", To: "2026.11.0", Database: "sqlite",
				Backup: "/var/backups/vereinos/secret-path.age", Phase: phaseRestorePending, StartedAt: time.Now()}); err != nil {
				t.Fatal(err)
			}
		}, "restore_pending", "restore pending"},
		{"damaged mark", func(t *testing.T, dir string) {
			if err := os.WriteFile(updateMarkerPath(dir, "imkerei"), []byte("{not json"), 0o600); err != nil {
				t.Fatal(err)
			}
		}, "updating", "updating"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir, d := installed(t)
			if tc.mark != nil {
				tc.mark(t, dir)
			}
			mods, _, err := collect(context.Background(), d, dir, false, time.Now(), slog.New(slog.NewTextHandler(io.Discard, nil)))
			if err != nil || len(mods) != 1 {
				t.Fatalf("collect: %+v, %v", mods, err)
			}
			if mods[0].Update != tc.want {
				t.Fatalf("update %q, want %q", mods[0].Update, tc.want)
			}
			raw, err := json.Marshal(mods[0])
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(string(raw), `"update":"`+tc.want+`"`) || strings.Contains(string(raw), "secret-path") || strings.Contains(string(raw), "2026.11.0") {
				t.Fatalf("json: %s", raw)
			}
			if r := runMain(t, d, "list", "--dir", dir); r.code != 0 || !strings.Contains(r.stdout, tc.state) {
				t.Fatalf("list: %d %q", r.code, r.stdout)
			}
		})
	}
}

// The status names the publisher the module is bound to: vereinos for
// the project catalog and for a module installed by hand, the other
// publisher otherwise. The core tells catalog and hand by the digest.
func TestModuleStatusPublisher(t *testing.T) {
	for _, tc := range []struct{ stored, want string }{
		{"", "vereinos"},
		{"acme", "acme"},
	} {
		t.Run(tc.want, func(t *testing.T) {
			dir, d := installed(t)
			mdir := modulesDir(dir) + "/imkerei"
			s, err := readState(mdir)
			if err != nil || s == nil {
				t.Fatalf("state: %v", err)
			}
			s.Publisher = tc.stored
			if err := writeState(mdir, *s); err != nil {
				t.Fatal(err)
			}
			mods, _, err := collect(context.Background(), d, dir, false, time.Now(), slog.New(slog.DiscardHandler))
			if err != nil || len(mods) != 1 {
				t.Fatalf("collect: %+v, %v", mods, err)
			}
			raw, err := json.Marshal(mods[0])
			if err != nil {
				t.Fatal(err)
			}
			if mods[0].Publisher != tc.want || !strings.Contains(string(raw), `"publisher":"`+tc.want+`"`) {
				t.Fatalf("publisher %q, json %s", mods[0].Publisher, raw)
			}
		})
	}
}
