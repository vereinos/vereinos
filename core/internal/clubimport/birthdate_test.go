package clubimport

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"vereinos.org/vereinos/core/internal/access"
	"vereinos.org/vereinos/core/internal/members"
)

// An update that moves the joining date before the date of birth used to
// fail on the CHECK of migration 0045 with 500 internal; it is an error of
// the row that does not tell the date of birth. Without
// core.members.birthdate every earlier joining date gets the same answer,
// so trying dates does not find it (acceptance 14).
func TestImportJoinedBeforeBirth(t *testing.T) {
	ctx := context.Background()
	for _, tt := range []struct {
		name   string
		sees   bool
		joined string
		code   string
	}{
		{"before the birth", true, "2005-01-01", members.CodeBeforeBirth},
		{"earlier, after the birth", true, "2015-01-01", ""},
		{"hidden, before the birth", false, "2005-01-01", members.CodeBirthDateHidden},
		{"hidden, after the birth", false, "2015-01-01", members.CodeBirthDateHidden},
		{"hidden, later", false, "2021-01-01", ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			e := newEnv(t)
			if tt.sees {
				e.auth.rights[admin] = append(e.auth.rights[admin], access.MembersBirthdate)
			}
			if _, err := e.members.SetFields(ctx, by, []string{members.FieldBirthDate}, false, true); err != nil {
				t.Fatal(err)
			}
			m, err := e.members.Create(ctx, by, members.NewMember{GivenName: "Erika", FamilyName: "Muster", JoinedOn: "2020-01-01",
				Optional: map[string]string{members.FieldBirthDate: "2010-05-06"}})
			if err != nil {
				t.Fatal(err)
			}
			file := "id;Vorname;Nachname;Eintritt\n" + m.ID + ";Erika;Muster;" + tt.joined + "\n"
			p := e.preview(form{file: file})
			rec := e.post(importPath, form{file: file, digest: p.Digest})
			if tt.code == "" {
				if p.Updated != 1 || rec.Code != 200 {
					t.Fatalf("preview %+v, import %d %s", p, rec.Code, rec.Body)
				}
				return
			}
			if rec.Code != http.StatusUnprocessableEntity || errorCode(t, rec) != "invalid_rows" {
				t.Fatalf("import: %d %s", rec.Code, rec.Body)
			}
			if p.Invalid != 1 || len(p.Errors) != 1 || p.Errors[0].Field != FieldJoinedOn || p.Errors[0].Code != tt.code {
				t.Fatalf("preview: %+v", p)
			}
			if strings.Contains(e.post(previewPath, form{file: file}).Body.String()+rec.Body.String(), "2010") {
				t.Fatal("an answer tells the date of birth")
			}
		})
	}
}
