package clubexport

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/vereinos/vereinos/core/internal/access"
	"github.com/vereinos/vereinos/core/internal/departments"
)

const (
	departmentsPath = Prefix + "/departments"
	membershipsPath = Prefix + "/department-memberships"
)

// tree builds Fußball (Erwachsene, Kinder) with Jugend, and Turnen; Anna
// Abel is in Fußball with Kinder and from 2099 in Turnen, Bert Becker,
// who left, was in Turnen.
func (e *env) tree() (football, youth string) {
	e.t.Helper()
	ctx := context.Background()
	dept := func(name, parent string) string {
		d, err := e.depts.Create(ctx, by, departments.NewDepartment{Name: name, ParentID: parent})
		if err != nil {
			e.t.Fatal(err)
		}
		return d.ID
	}
	football = dept("Fußball", "")
	youth = dept("Jugend", football)
	gym := dept("Turnen", "")
	kids := ""
	for _, name := range []string{"Kinder", "Erwachsene"} {
		f, err := e.depts.CreateFeeType(ctx, by, football, departments.NewFeeType{Name: name})
		if err != nil {
			e.t.Fatal(err)
		}
		if name == "Kinder" {
			kids = f.ID
		}
	}
	anna := e.add("Anna", "Abel", "2020-01-01", "")
	bert := e.add("Bert", "Becker", "2018-03-04", "2021-06-30")
	for _, in := range []struct {
		member string
		nm     departments.NewMembership
	}{
		{anna.ID, departments.NewMembership{DepartmentID: football, FeeTypeID: kids, StartedOn: "2020-01-01"}},
		{anna.ID, departments.NewMembership{DepartmentID: gym, StartedOn: "2099-01-01"}},
		{bert.ID, departments.NewMembership{DepartmentID: gym, StartedOn: "2018-03-04"}},
	} {
		if _, err := e.depts.Add(ctx, by, access.Scope{All: true}, in.member, in.nm); err != nil {
			e.t.Fatal(err)
		}
	}
	return football, youth
}

func TestDepartmentsExport(t *testing.T) {
	e := newEnv(t, 1)
	football, _ := e.tree()

	cases := []struct {
		name, path, query, want string
	}{
		{"departments", departmentsPath, "columns=path,fee_types,parent_id",
			"path,fee_types,parent_id\r\nFußball,Erwachsene; Kinder,\r\nFußball / Jugend,," + football + "\r\nTurnen,,\r\n"},
		{"effective memberships", membershipsPath, "columns=family_name,path,fee_type,started_on,ended_on,status",
			"family_name,path,fee_type,started_on,ended_on,status\r\nAbel,Fußball,Kinder,2020-01-01,,current\r\n"},
		{"past memberships", membershipsPath, "columns=family_name,path,status&status=left",
			"family_name,path,status\r\nBecker,Turnen,past\r\n"},
		{"all memberships", membershipsPath, "columns=given_name,department,status&status=all",
			"given_name,department,status\r\nAnna,Fußball,current\r\nAnna,Turnen,future\r\nBert,Turnen,past\r\n"},
		{"members with departments", membersPath, "columns=family_name,departments&status=all",
			"family_name,departments\r\nAbel,Fußball\r\nBecker,\r\n"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			// reader holds core.members.read only.
			rec := e.do(reader, true, "GET", c.path+"?format=csv&"+c.query, "")
			if rec.Code != 200 {
				t.Fatalf("%d %s", rec.Code, rec.Body)
			}
			if got := strings.TrimPrefix(rec.Body.String(), "\ufeff"); got != c.want {
				t.Fatalf("got %q, want %q", got, c.want)
			}
		})
	}

	rec := e.do(reader, true, "GET", departmentsPath+"?format=json&columns=name,parent_id,fee_types", "")
	var doc struct {
		Format      string           `json:"format"`
		Departments []map[string]any `json:"departments"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &doc); err != nil || doc.Format != "vereinos.departments-export.v1" || len(doc.Departments) != 3 {
		t.Fatalf("json: %v %s", err, rec.Body)
	}
	if doc.Departments[0]["parent_id"] != nil || len(doc.Departments[0]["fee_types"].([]any)) != 2 || doc.Departments[1]["parent_id"] != football {
		t.Errorf("json departments %v", doc.Departments)
	}
	rec = e.do(reader, true, "GET", membershipsPath+"?format=json&columns=path,fee_type,ended_on&status=all", "")
	var ms struct {
		Memberships []map[string]any `json:"memberships"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &ms); err != nil || len(ms.Memberships) != 3 || ms.Memberships[1]["fee_type"] != nil || ms.Memberships[0]["ended_on"] != nil {
		t.Fatalf("json memberships: %v %s", err, rec.Body)
	}
	rec = e.do(reader, true, "GET", membersPath+"?format=json&columns=departments&status=all", "")
	if !strings.Contains(rec.Body.String(), `{"departments":["Fußball"]},`) || !strings.Contains(rec.Body.String(), `{"departments":[]}`) {
		t.Errorf("json members %s", rec.Body)
	}
	for _, path := range []string{departmentsPath, membershipsPath} {
		rec := e.do(reader, true, "GET", path+"?format=xlsx&columns=path", "")
		if rec.Code != 200 || !strings.HasPrefix(rec.Body.String(), "PK") {
			t.Errorf("%s xlsx: %d", path, rec.Code)
		}
		// Without core.members.read: no structure, no memberships.
		if rec := e.do(roler, true, "GET", path+"?format=csv&columns=path", ""); rec.Code != 403 {
			t.Errorf("%s as roler: %d", path, rec.Code)
		}
	}

	entries := e.entries(ActionMemberships)
	if len(entries) != 5 || entries[0].Details["status"] != "active" || entries[0].Details["count"] != "1" || entries[2].Details["count"] != "3" {
		t.Errorf("audit %+v", entries)
	}
	if d := e.entries(ActionDepartments); len(d) != 3 || d[0].Details["count"] != "3" {
		t.Errorf("audit departments %+v", d)
	}
}

// Without a source of the structure its kinds are not offered.
func TestDepartmentsWithoutSource(t *testing.T) {
	e := newEnv(t, 0)
	s, err := New(Options{Store: e.st, Members: e.counted, Roles: e.roleSrc, Calendar: e.cal, Audit: e.log})
	if err != nil {
		t.Fatal(err)
	}
	if e.h, err = NewHandler(s, e.auth, e.auth); err != nil {
		t.Fatal(err)
	}
	if rec := e.do(reader, true, "GET", departmentsPath+"?format=csv&columns=path", ""); rec.Code != 404 {
		t.Errorf("download: %d", rec.Code)
	}
	if rec := e.do(reader, false, "GET", Prefix+"/kinds", ""); strings.Contains(rec.Body.String(), `"key":"departments"`) {
		t.Errorf("kinds %s", rec.Body)
	}
	e.add("Anna", "Abel", "2020-01-01", "")
	if rec := e.do(reader, true, "GET", membersPath+"?format=csv&columns=family_name,departments", ""); rec.Body.String() != "\ufefffamily_name,departments\r\nAbel,\r\n" {
		t.Errorf("members: %q", rec.Body)
	}
}
