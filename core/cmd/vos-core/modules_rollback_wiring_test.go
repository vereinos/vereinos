package main

import (
	"bytes"
	"context"
	"reflect"
	"testing"
	"time"

	"github.com/vereinos/vereinos/core/internal/audit"
	"github.com/vereinos/vereinos/core/internal/erasure"
	"github.com/vereinos/vereinos/core/internal/modules"
	"github.com/vereinos/vereinos/core/internal/oidc"
)

// Acceptance 9 and 10 through the real handler: the rollback of a
// completed update gives the client back its old manifest, and with data
// the erasures recorded since the update began are queued about
// module/imkerei and done at once; a failed rollback does neither.
func TestModulesRollbackWiring(t *testing.T) {
	for _, result := range []string{"succeeded", "failed"} {
		t.Run(result, func(t *testing.T) {
			ctx := context.Background()
			f := newProvisionFixture(t)
			f.admin.want(f.install(), 202)
			f.sup.succeed()
			f.admin.want(f.admin.do("GET", modules.JobsPath, nil), 200)
			old := catalogManifest(t)
			updated := bytes.Replace(old, []byte(`"2026.10.0"`), []byte(`"2026.11.0"`), 1)
			f.sup.set(func(s *fakeJobSupervisor) { s.manifest, s.installed = updated, []string{"imkerei"} })
			body := map[string]any{"version": "2026.11.0", "manifest_sha256": modules.ManifestSHA256(updated), "publisher": "vereinos"}
			f.admin.want(f.admin.do("POST", modules.Prefix+"/imkerei/update", body), 202)
			f.sup.succeed()
			f.admin.want(f.admin.do("GET", modules.JobsPath, nil), 200)
			if cs, _ := oidc.ListClients(ctx, f.c.st); len(cs) != 1 || cs[0].Manifest.Version != "2026.11.0" {
				t.Fatalf("clients after the update: %+v", cs)
			}

			// Erased while the new version ran.
			since := time.Now().UTC().Truncate(time.Second).Add(-time.Minute)
			gone := erasure.Target{Type: erasure.TargetMember, ID: "aaaaaaaa-0000-4000-8000-00000000000f"}
			if _, err := f.c.audit.Append(ctx, audit.Entry{Actor: audit.Actor{Type: audit.ActorUser, ID: f.adminID}, Action: "member.erase",
				Target: audit.Target{Type: "member", ID: gone.ID}}); err != nil {
				t.Fatal(err)
			}
			f.sup.set(func(s *fakeJobSupervisor) {
				s.version, s.previous = "2026.11.0", old
				s.rollback = map[string]any{"kind": "completed", "version": "2026.10.0", "with_data": true,
					"since": since.Format(time.RFC3339), "until": since.Add(7 * 24 * time.Hour).Format(time.RFC3339)}
			})
			if rb, _ := f.overview()["rollback"].(map[string]any); rb["version"] != "2026.10.0" || rb["kind"] != "completed" {
				t.Fatalf("overview rollback %v", f.overview()["rollback"])
			}
			f.admin.want(f.admin.do("POST", modules.Prefix+"/imkerei/rollback", map[string]any{"version": "2026.10.0"}), 202)
			if got := f.sup.lastBody(); !reflect.DeepEqual(got, map[string]any{"action": "rollback", "module": "imkerei", "version": "2026.10.0"}) {
				t.Fatalf("job body %v", got)
			}
			if es := f.entries(modules.ActionRollbackRequested); len(es) != 1 || es[0].Details["with_data"] != "true" || es[0].Details["kind"] != "completed" {
				t.Fatalf("requested %+v", es)
			}
			if result == "succeeded" {
				f.sup.set(func(s *fakeJobSupervisor) { s.version, s.rollback, s.previous = "2026.10.0", nil, nil })
				f.sup.succeed()
			} else {
				f.sup.done("rollback_differs")
			}
			f.admin.want(f.admin.do("GET", modules.JobsPath, nil), 200)
			cs, _ := oidc.ListClients(ctx, f.c.st)
			queued := f.entries(erasure.ActionReplayQueued)
			var erased int
			if err := f.c.st.DB().QueryRow(`SELECT COUNT(*) FROM erasures WHERE target_type = 'member' AND target_id = ?`, gone.ID).Scan(&erased); err != nil {
				t.Fatal(err)
			}
			if result == "failed" {
				if cs[0].Manifest.Version != "2026.11.0" || len(queued) != 0 || erased != 0 {
					t.Fatalf("failed rollback: client %s, queued %+v, erased %d", cs[0].Manifest.Version, queued, erased)
				}
				return
			}
			if cs[0].Manifest.Version != "2026.10.0" {
				t.Fatalf("client after the rollback: %+v", cs[0].Manifest)
			}
			if len(queued) != 1 || queued[0].Target != (audit.Target{Type: "module", ID: "imkerei"}) || queued[0].Details["count"] != "1" {
				t.Fatalf("replay_queued %+v", queued)
			}
			// The replays run in the background, outside the lock of settling.
			var left int
			for deadline := time.Now().Add(5 * time.Second); ; time.Sleep(10 * time.Millisecond) {
				err := f.c.st.DB().QueryRow(`SELECT COUNT(*) FROM erasure_replays`).Scan(&left)
				if err == nil {
					err = f.c.st.DB().QueryRow(`SELECT COUNT(*) FROM erasures WHERE target_type = 'member' AND target_id = ?`, gone.ID).Scan(&erased)
				}
				if err == nil && left == 0 && erased == 1 {
					break
				}
				if time.Now().After(deadline) {
					t.Fatalf("replays left %d, erasures of the member %d (%v)", left, erased, err)
				}
			}
			// Settling again does not queue them twice.
			f.admin.want(f.admin.do("GET", modules.JobsPath, nil), 200)
			if n := len(f.entries(erasure.ActionReplayQueued)); n != 1 {
				t.Fatalf("%d replay_queued entries", n)
			}
		})
	}
}
