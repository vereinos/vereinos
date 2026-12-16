package dataexport

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/vereinos/vereinos/core/internal/modcall"
)

// AC 7: a member is asked for at every installed module that may know
// members without an account, under its pseudonym with
// subject_kind=member; with an account, both parts go into the ZIP apart.
func TestMemberParts(t *testing.T) {
	bert := Person{MemberID: "mem-bert", DisplayName: "Bert Beispiel"}
	for _, tc := range []struct {
		name       string
		person     Person
		ignoreKind bool
		// wantParts are part and status in the manifest after core.
		wantParts []string
		// wantAlpha are the raw targets alpha gets.
		wantAlpha []string
	}{
		{"member without account", bert, false,
			[]string{"modules/alpha/member ok"},
			[]string{memberTarget("alpha", bert.MemberID), modcall.RecordsPath, memberFileTarget("alpha", bert.MemberID)}},
		{"member with account", anna, false,
			[]string{"modules/alpha ok", "modules/alpha/member ok", "modules/beta ok"},
			[]string{modcall.ExportTarget(subjects{}.Subject("alpha", anna.AccountID), modcall.SubjectAccount), modcall.RecordsPath,
				modcall.ExportFileTarget("f1", subjects{}.Subject("alpha", anna.AccountID), modcall.SubjectAccount),
				memberTarget("alpha", anna.MemberID), modcall.RecordsPath, memberFileTarget("alpha", anna.MemberID)}},
		{"module ignores subject_kind", bert, true,
			[]string{"modules/alpha/member error"},
			[]string{memberTarget("alpha", bert.MemberID), modcall.RecordsPath}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := newSigner(t)
			alpha, beta := newFakeModule(t, s, "alpha"), newFakeModule(t, s, "beta")
			alpha.files = []fakeFile{{ID: "f1", Name: "Beleg", Body: []byte("one")}}
			alpha.ignoreKind = tc.ignoreKind
			e := newEnv(t, s, beta.module(), alpha.module())
			// gone may know members but is not installed: nobody to ask.
			e.memberMods = []string{"alpha", "gone"}
			e.dirx.add(tc.person, CoreData{Member: &Member{ID: tc.person.MemberID, GivenName: "B", FamilyName: "B"}})

			st, entries := e.run(t, "acc-admin", tc.person)
			if got := alpha.calls(); !slices.Equal(got, tc.wantAlpha) {
				t.Fatalf("alpha targets:\n%q\nwant\n%q", got, tc.wantAlpha)
			}
			if tc.person.AccountID == "" && len(beta.calls()) != 0 {
				t.Fatalf("beta was asked: %q", beta.calls())
			}
			for _, target := range alpha.calls() {
				if strings.Contains(target, "subject_kind=member") && (strings.Contains(target, tc.person.MemberID) || strings.Contains(target, anna.AccountID)) {
					t.Fatalf("target with an ID: %s", target)
				}
			}
			var man struct {
				Parts []manifestPart `json:"parts"`
			}
			if err := json.Unmarshal(entries["manifest.json"], &man); err != nil {
				t.Fatal(err)
			}
			var parts []string
			for _, p := range man.Parts {
				if strings.HasPrefix(p.Part, "modules/") {
					parts = append(parts, p.Part+" "+p.Status)
				}
			}
			if !slices.Equal(parts, tc.wantParts) {
				t.Fatalf("manifest parts %q, want %q", parts, tc.wantParts)
			}
			var member *Part
			for i, p := range st.Parts {
				if p.SubjectKind == modcall.SubjectMember {
					member = &st.Parts[i]
				}
			}
			if member == nil || member.Module != "alpha" {
				t.Fatalf("status parts %+v", st.Parts)
			}
			if tc.ignoreKind {
				if member.Status != PartError || member.Error != ErrSubjectKind || entries["modules/alpha/member/export.json"] != nil {
					t.Fatalf("part %+v, export %q", member, entries["modules/alpha/member/export.json"])
				}
				return
			}
			if string(entries["modules/alpha/member/files/f1"]) != "one" || entries["modules/alpha/member/records.json"] == nil ||
				!strings.Contains(string(entries["modules/alpha/member/export.json"]), `"subject_kind":"member"`) {
				t.Fatalf("member entries missing: %v", slices.Sorted(mapKeys(entries)))
			}
			if tc.person.AccountID != "" && (entries["modules/alpha/export.json"] == nil || strings.Contains(string(entries["modules/alpha/export.json"]), "subject_kind")) {
				t.Fatal("account part missing or mixed with the member part")
			}
			if !strings.Contains(string(entries["bericht.html"]), "Daten zum Mitglied") || !strings.Contains(string(entries["report.html"]), "Data about the member") {
				t.Fatal("report does not name the member part")
			}
			logs := e.logs.String()
			for _, secret := range []string{"pseudo", tc.person.MemberID, "subject="} {
				if strings.Contains(logs, secret) {
					t.Fatalf("log holds %q:\n%s", secret, logs)
				}
			}
		})
	}
}

func memberTarget(module, member string) string {
	return modcall.ExportTarget(subjects{}.MemberPseudonym(module, member), modcall.SubjectMember)
}

func memberFileTarget(module, member string) string {
	return modcall.ExportFileTarget("f1", subjects{}.MemberPseudonym(module, member), modcall.SubjectMember)
}

func mapKeys(m map[string][]byte) func(func(string) bool) {
	return func(yield func(string) bool) {
		for k := range m {
			if !yield(k) {
				return
			}
		}
	}
}
