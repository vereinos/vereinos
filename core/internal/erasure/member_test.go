package erasure

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/vereinos/vereinos/core/internal/modcall"
)

const (
	withRegister    = `{"permissions":["core.register.read"]}`
	withMemberships = `{"permissions":["core.departments.read","core.memberships.read"]}`
)

var member = Target{Type: TargetMember, ID: "m-1"}

// openParts returns part, subject_kind and subject of the open parts,
// sorted, as "part kind subject".
func (e *env) openParts() []string {
	e.t.Helper()
	rows, err := e.st.DB().Query(`SELECT part, subject_kind, coalesce(subject, '') FROM erasure_parts ORDER BY part, subject_kind`)
	if err != nil {
		e.t.Fatal(err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var p, k, sub string
		if err := rows.Scan(&p, &k, &sub); err != nil {
			e.t.Fatal(err)
		}
		out = append(out, strings.TrimSpace(p+" "+k+" "+sub))
	}
	return out
}

// AC 2: an erasure of a member gets a part for every module that ever
// had a member permission, with its pseudonym, also without route; a
// module without such a permission gets none. An account is as before.
func TestMemberParts(t *testing.T) {
	e := newEnv(t)
	e.addModule("chat", erased("chat"))
	e.addModuleWith("beitraege", withRegister, erased("beitraege"))
	e.addModuleWith("kasse", withMemberships, erased("kasse"))
	e.exec(`DELETE FROM module_ingress WHERE module_id = 'kasse'`)

	mods, err := e.svc.MemberModules(context.Background())
	if err != nil || !slices.Equal(mods, []string{"beitraege", "kasse"}) {
		t.Fatalf("MemberModules = %v, %v", mods, err)
	}
	e.enqueue(member, "admin")
	pseudo := subjects{}.MemberPseudonym
	want := []string{
		"beitraege member " + pseudo("beitraege", "m-1"),
		"core account",
		"kasse member " + pseudo("kasse", "m-1"),
	}
	if got := e.openParts(); !slices.Equal(got, want) {
		t.Fatalf("parts:\n%q\nwant\n%q", got, want)
	}
	e.runOnce()
	if got := e.openParts(); !slices.Equal(got, want[2:]) {
		t.Fatalf("after a run, open parts %q, want the waiting kasse only", got)
	}
	if got := e.entries(); got[0] != "erasure.start member/m-1 modules=2 reason=admin" {
		t.Fatalf("start entry %q", got[0])
	}

	e.enqueue(account, "admin")
	sub := subjects{}.Subject
	want = []string{
		"beitraege account " + sub("beitraege", "acc-1"),
		"chat account " + sub("chat", "acc-1"),
		"core account",
		"kasse account " + sub("kasse", "acc-1"),
		"kasse member " + pseudo("kasse", "m-1"),
	}
	if got := e.openParts(); !slices.Equal(got, want) {
		t.Fatalf("parts with an account:\n%q\nwant\n%q", got, want)
	}
	e.noSecrets()
}

// AC 3: the worker calls a member part with subject_kind=member and an
// account part as before; only an answer that reports the member counts.
func TestMemberPartCall(t *testing.T) {
	for _, tc := range []struct {
		name   string
		target Target
		answer func(id string) func(w http.ResponseWriter, r *http.Request)
		done   bool
	}{
		{"member reported", member, func(id string) func(http.ResponseWriter, *http.Request) { return erased(id) }, true},
		{"member not reported", member, func(id string) func(http.ResponseWriter, *http.Request) {
			return body(`{"contract":"vos-erase.v1","module":"` + id + `","status":"erased","retained":[]}`)
		}, false},
		{"member reported as account", member, func(id string) func(http.ResponseWriter, *http.Request) {
			return body(`{"contract":"vos-erase.v1","module":"` + id + `","subject_kind":"account","status":"erased","retained":[]}`)
		}, false},
		{"member reported wrongly", member, func(id string) func(http.ResponseWriter, *http.Request) {
			return body(`{"contract":"vos-erase.v1","module":"` + id + `","subject_kind":"guest","status":"erased","retained":[]}`)
		}, false},
		{"account not reported", account, func(id string) func(http.ResponseWriter, *http.Request) { return erased(id) }, true},
		{"account reported as member", account, func(id string) func(http.ResponseWriter, *http.Request) {
			return body(`{"contract":"vos-erase.v1","module":"` + id + `","subject_kind":"member","status":"erased","retained":[]}`)
		}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := newEnv(t)
			m := e.addModuleWith("beitraege", withRegister, tc.answer("beitraege"))
			e.enqueue(tc.target, "admin")
			e.runOnce()
			kind, subject := modcall.SubjectAccount, subjects{}.Subject("beitraege", tc.target.ID)
			if tc.target.Type == TargetMember {
				kind, subject = modcall.SubjectMember, subjects{}.MemberPseudonym("beitraege", tc.target.ID)
			}
			wantTarget := modcall.EraseTarget(subject, kind)
			if got := m.requestTargets(); len(got) != 1 || got[0] != wantTarget {
				t.Fatalf("targets %q, want %q", got, wantTarget)
			}
			if strings.Contains(wantTarget, "subject_kind") != (tc.target.Type == TargetMember) {
				t.Fatalf("target %q", wantTarget)
			}
			if tc.done {
				if e.count("erasures") != 0 {
					t.Fatalf("open parts %q", e.openParts())
				}
			} else if _, _, lastErr := e.part("beitraege"); lastErr.String != ErrInvalidResponse {
				t.Fatalf("last error %v, want %s", lastErr, ErrInvalidResponse)
			}
			e.noSecrets()
		})
	}
}

// AC 1: a module stays in erasure_member_modules until ModulePurged; the
// purge closes its member parts like its account parts.
func TestMemberModulePurged(t *testing.T) {
	e := newEnv(t)
	e.addModuleWith("beitraege", withRegister, erased("beitraege"))
	e.exec(`UPDATE oidc_clients SET manifest = '{}' WHERE id = 'beitraege'`)
	e.exec(`DELETE FROM oidc_clients WHERE id = 'beitraege'`)
	e.enqueue(member, "admin")
	if got := e.openParts(); len(got) != 2 {
		t.Fatalf("parts of a member after the module went without purge: %q", got)
	}
	ctx := context.Background()
	if err := e.svc.ModulePurged(ctx, "beitraege", time.Now().Add(-time.Hour)); err != nil {
		t.Fatal(err)
	}
	if e.count("erasure_member_modules") != 1 {
		t.Fatal("a purge that finished before the permission was granted dropped the module")
	}
	if err := e.svc.ModulePurged(ctx, "beitraege", time.Now().Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	if n := e.count("erasure_member_modules"); n != 0 {
		t.Fatalf("%d member modules after the purge", n)
	}
	if got := e.openParts(); !slices.Equal(got, []string{"core account"}) {
		t.Fatalf("parts after the purge %q", got)
	}
	e.enqueue(Target{Type: TargetMember, ID: "m-2"}, "admin")
	if n := e.count("erasure_parts"); n != 2 {
		t.Fatalf("%d parts after the purge, want two cores", n)
	}
	want := fmt.Sprintf("erasure.part member/%s part=beitraege result=removed", member.ID)
	if !slices.Contains(e.entries(), want) {
		t.Fatalf("entries %q miss %q", e.entries(), want)
	}
	e.noSecrets()
}

// A module reinstalled in the second its purge finished keeps its row: since
// has whole seconds, so it cannot tell whether the manifest came after.
func TestMemberModulePurgedSameSecond(t *testing.T) {
	e := newEnv(t)
	e.addModuleWith("beitraege", withRegister, erased("beitraege"))
	var since string
	if err := e.st.DB().QueryRow(`SELECT since FROM erasure_member_modules WHERE module_id = 'beitraege'`).Scan(&since); err != nil {
		t.Fatal(err)
	}
	at, err := time.Parse(time.RFC3339, since)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	for _, c := range []struct {
		name     string
		finished time.Time
		want     int
	}{
		{"same second", at.Add(999 * time.Millisecond), 1},
		{"second before", at.Add(-time.Second), 1},
		{"next second", at.Add(time.Second), 0},
	} {
		if err := e.svc.ModulePurged(ctx, "beitraege", c.finished); err != nil {
			t.Fatal(err)
		}
		if n := e.count("erasure_member_modules"); n != c.want {
			t.Fatalf("%s: %d member modules, want %d", c.name, n, c.want)
		}
	}
}
