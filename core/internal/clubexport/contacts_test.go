package clubexport

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"vereinos.org/vereinos/core/internal/members"
)

// The contact data is offered and exported only while its field is turned
// on, is never preselected and goes through defuse like every cell
// (acceptance 17).
func TestContactColumns(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t, 0)
	enable := func(on bool, fields ...string) {
		t.Helper()
		if on {
			cfg, err := e.members.Fields(ctx)
			if err != nil {
				t.Fatal(err)
			}
			fields = append(cfg.Enabled, fields...)
		}
		if _, err := e.members.SetFields(ctx, by, fields, false, true); err != nil {
			t.Fatal(err)
		}
	}
	columns := func() string {
		t.Helper()
		rec := e.do(reader, false, "GET", Prefix+"/kinds", "")
		var out struct {
			Kinds []kindJSON `json:"kinds"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			t.Fatal(err)
		}
		for _, f := range members.ImportOptional {
			if slices.Contains(out.Kinds[0].Preselected, f) {
				t.Fatalf("%s is preselected", f)
			}
		}
		return strings.Join(out.Kinds[0].Columns, ",")
	}

	enable(true, members.FieldPhone, members.FieldEmail, members.FieldBirthDate)
	if got := columns(); got != "given_name,family_name,joined_on,left_on,status,email,phone,departments,id" {
		t.Fatalf("columns: %s", got)
	}
	for _, m := range []members.NewMember{
		{GivenName: "Erika", FamilyName: "Muster", JoinedOn: "2020-01-01", Optional: map[string]string{members.FieldPhone: "+49 371 5550", members.FieldEmail: "erika@example.org", members.FieldBirthDate: "1990-02-03"}},
		{GivenName: "Max", FamilyName: "Muster", JoinedOn: "2020-01-01"},
	} {
		if _, err := e.members.Create(ctx, by, m); err != nil {
			t.Fatal(err)
		}
	}
	get := func(format string) string {
		t.Helper()
		rec := e.do(reader, true, "GET", membersPath+"?format="+format+"&columns=given_name,email,phone", "")
		if rec.Code != 200 {
			t.Fatalf("%s: %d %s", format, rec.Code, rec.Body)
		}
		return rec.Body.String()
	}
	if got := get("csv"); got != "\ufeffgiven_name,email,phone\r\nErika,erika@example.org,'+49 371 5550\r\nMax,,\r\n" {
		t.Fatalf("csv: %q", got)
	}
	if got := get("json"); !strings.Contains(got, `"phone":"+49 371 5550"`) || !strings.Contains(got, `"email":null`) || strings.Contains(got, "1990") {
		t.Fatalf("json: %s", got)
	}
	// vCard stays with the name.
	if got := get("vcard"); strings.Contains(got, "example.org") || strings.Contains(got, "5550") {
		t.Fatalf("vcard: %s", got)
	}
	recs := e.entries(ActionMembers)
	if d := recs[0].Details; d["columns"] != "given_name,email,phone" {
		t.Fatalf("audit: %v", d)
	}

	enable(false, members.FieldPhone)
	if got := columns(); strings.Contains(got, "email") || !strings.Contains(got, "phone") {
		t.Fatalf("columns: %s", got)
	}
	for _, path := range []string{membersPath, membersPath + "/check"} {
		if rec := e.do(admin, true, "GET", path+"?format=csv&columns=given_name,email", ""); rec.Code != 400 || !strings.Contains(rec.Body.String(), `"columns":"disabled"`) {
			t.Fatalf("%s: %d %s", path, rec.Code, rec.Body)
		}
	}
	if rec := e.do(other, true, "GET", membersPath+"?format=csv&columns=phone", ""); rec.Code != 403 {
		t.Fatalf("without core.members.read: %d", rec.Code)
	}
}
