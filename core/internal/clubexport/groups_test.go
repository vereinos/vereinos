package clubexport

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/vereinos/vereinos/core/internal/access"
	"github.com/vereinos/vereinos/core/internal/groups"
	"github.com/vereinos/vereinos/core/internal/members"
)

const (
	groupsPath       = Prefix + "/groups"
	groupMembersPath = Prefix + "/group-members"
	// grouper holds core.groups.read only.
	grouper = "aaaaaaaa-0000-4000-8000-000000000005"
)

// countingGroups counts the calls of GroupNamesOf.
type countingGroups struct {
	*groups.Service
	mu    sync.Mutex
	names int
}

func (c *countingGroups) GroupNamesOf(ctx context.Context, ids []string, day string) (map[string][]string, error) {
	c.mu.Lock()
	c.names++
	c.mu.Unlock()
	return c.Service.GroupNamesOf(ctx, ids, day)
}

// clubGroups builds on tree the rule group "Fußballer" (Fußball with
// sub-departments, or Fußball with fee type Kinder) and the manual group
// "Übungsleiter" with Anna Abel and Carla Clement.
func (e *env) clubGroups() (rule, manual groups.Group, carla string) {
	e.t.Helper()
	ctx := context.Background()
	football, _ := e.tree()
	nodes, err := e.depts.Structure(ctx)
	if err != nil {
		e.t.Fatal(err)
	}
	kids := ""
	for _, n := range nodes {
		for _, f := range n.FeeTypes {
			if f.Name == "Kinder" {
				kids = f.ID
			}
		}
	}
	if rule, err = e.groups.Create(ctx, by, groups.NewGroup{Name: "Fußballer", Kind: groups.KindRule,
		Rule: []groups.RuleLine{{DepartmentID: football, Subtree: true}, {DepartmentID: football, FeeTypeID: kids}}}); err != nil {
		e.t.Fatal(err)
	}
	if manual, err = e.groups.Create(ctx, by, groups.NewGroup{Name: "Übungsleiter", Kind: groups.KindManual}); err != nil {
		e.t.Fatal(err)
	}
	carla = e.add("Carla", "Clement", "2022-02-02", "").ID
	ms, err := e.members.List(ctx, members.ListOptions{Status: members.StatusAll, Limit: members.MaxLimit})
	if err != nil {
		e.t.Fatal(err)
	}
	for _, m := range ms {
		if m.GivenName == "Anna" || m.ID == carla {
			if err := e.groups.AddMember(ctx, by, manual.ID, m.ID); err != nil {
				e.t.Fatal(err)
			}
		}
	}
	return rule, manual, carla
}

// Acceptance 1: groups with their rule as text and their count today.
func TestGroupsExport(t *testing.T) {
	e := newEnv(t, 1)
	rule, manual, _ := e.clubGroups()
	count := func(id string) int {
		ids, err := groups.MembersOf(context.Background(), e.st.DB(), id, e.groups.Today())
		if err != nil {
			t.Fatal(err)
		}
		return len(ids)
	}
	if count(rule.ID) != 1 || count(manual.ID) != 2 {
		t.Fatalf("counts %d %d", count(rule.ID), count(manual.ID))
	}

	cases := []struct {
		name, query, want string
	}{
		{"de", "columns=name,kind,rule,count",
			fmt.Sprintf("name,kind,rule,count\r\nFußballer,rule,Fußball (mit Unterabteilungen); Fußball › Kinder,%d\r\nÜbungsleiter,manual,,%d\r\n", count(rule.ID), count(manual.ID))},
		{"en", "columns=key,rule&lang=en",
			"key,rule\r\n" + rule.Key + ",Fußball (with sub-departments); Fußball › Kinder\r\n" + manual.Key + ",\r\n"},
		{"ids", "columns=id", "id\r\n" + rule.ID + "\r\n" + manual.ID + "\r\n"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			rec := e.do(admin, true, "GET", groupsPath+"?format=csv&"+c.query, "")
			if rec.Code != 200 {
				t.Fatalf("%d %s", rec.Code, rec.Body)
			}
			if got := strings.TrimPrefix(rec.Body.String(), "\ufeff"); got != c.want {
				t.Fatalf("got %q, want %q", got, c.want)
			}
		})
	}

	rec := e.do(admin, true, "GET", groupsPath+"?format=json&columns=name,kind,rule,count", "")
	var doc struct {
		Format string           `json:"format"`
		Groups []map[string]any `json:"groups"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &doc); err != nil || doc.Format != "vereinos.groups-export.v1" || len(doc.Groups) != 2 {
		t.Fatalf("json: %v %s", err, rec.Body)
	}
	if fmt.Sprint(doc.Groups[0]["rule"]) != "[Fußball (mit Unterabteilungen) Fußball › Kinder]" || doc.Groups[0]["count"] != float64(count(rule.ID)) ||
		doc.Groups[1]["rule"] != nil || doc.Groups[1]["count"] != float64(count(manual.ID)) || doc.Groups[1]["kind"] != "manual" {
		t.Errorf("json groups %v", doc.Groups)
	}
	if rec := e.do(admin, true, "GET", groupsPath+"?format=xlsx&columns=name", ""); rec.Code != 200 || !strings.HasPrefix(rec.Body.String(), "PK") {
		t.Errorf("xlsx: %d", rec.Code)
	}

	entries := e.entries(ActionGroups)
	if len(entries) != 5 {
		t.Fatalf("audit %+v", entries)
	}
	if d := entries[0].Details; d["columns"] != "name,kind,rule,count" || d["count"] != "2" || d["format"] != "csv" {
		t.Errorf("audit details %v", d)
	}
	for _, en := range entries {
		if s := fmt.Sprint(en.Details); strings.Contains(s, "Fußball") || strings.Contains(s, "Übungsleiter") {
			t.Errorf("audit names a group: %v", en.Details)
		}
	}
}

// Acceptance 2: one row per group and member today, as Members has them.
func TestGroupMembersExport(t *testing.T) {
	e := newEnv(t, 0)
	rule, manual, _ := e.clubGroups()
	ctx := context.Background()
	today := e.groups.Today()
	day, err := time.Parse(time.DateOnly, today)
	if err != nil {
		t.Fatal(err)
	}
	// Dora leaves today and is out; Emil leaves tomorrow and is still in.
	dora := e.add("Dora", "Dorn", "2020-01-01", "")
	emil := e.add("Emil", "Ernst", "2020-01-01", "")
	for _, m := range []string{dora.ID, emil.ID} {
		if err := e.groups.AddMember(ctx, by, manual.ID, m); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := e.members.Leave(ctx, by, dora.ID, today); err != nil {
		t.Fatal(err)
	}
	if _, err := e.members.Leave(ctx, by, emil.ID, day.AddDate(0, 0, 1).Format(time.DateOnly)); err != nil {
		t.Fatal(err)
	}

	var want strings.Builder
	want.WriteString("group,source,member_id,given_name,family_name\r\n")
	total := 0
	for _, g := range []groups.Group{rule, manual} {
		ms, err := e.groups.Members(ctx, g.ID, today)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range ms {
			fmt.Fprintf(&want, "%s,%s,%s,%s,%s\r\n", g.Name, m.Source, m.ID, m.GivenName, m.FamilyName)
			total++
		}
	}
	rec := e.do(admin, true, "GET", groupMembersPath+"?format=csv&columns=group,source,member_id,given_name,family_name", "")
	got := strings.TrimPrefix(rec.Body.String(), "\ufeff")
	if rec.Code != 200 || got != want.String() {
		t.Fatalf("%d got %q, want %q", rec.Code, got, want.String())
	}
	if total != 4 || strings.Contains(got, "Dora") || !strings.Contains(got, "Emil") {
		t.Errorf("rows %d: %q", total, got)
	}

	rec = e.do(admin, true, "GET", groupMembersPath+"?format=json&columns=group_key,source,added_at", "")
	var doc struct {
		Format  string           `json:"format"`
		Members []map[string]any `json:"members"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &doc); err != nil || doc.Format != "vereinos.group-members-export.v1" || len(doc.Members) != total {
		t.Fatalf("json: %v %s", err, rec.Body)
	}
	if doc.Members[0]["source"] != "rule" || doc.Members[0]["added_at"] != nil || doc.Members[1]["source"] != "manual" || doc.Members[1]["added_at"] == nil {
		t.Errorf("json members %v", doc.Members)
	}

	// No status filter: who has left is in no group.
	for _, q := range []string{"&status=active", "&status=all", "&status="} {
		if rec := e.do(admin, true, "GET", groupMembersPath+"?format=csv&columns=group"+q, ""); rec.Code != 400 || !strings.Contains(rec.Body.String(), `"status":"unknown"`) {
			t.Errorf("%s: %d %s", q, rec.Code, rec.Body)
		}
	}
	entries := e.entries(ActionGroupMembers)
	if len(entries) != 2 || entries[0].Details["count"] != fmt.Sprint(total) || entries[0].Details["status"] != "" {
		t.Errorf("audit %+v", entries)
	}
}

// Acceptance 3: both kinds need core.groups.read and core.members.read
// and a fresh session.
func TestGroupsExportRights(t *testing.T) {
	e := newEnv(t, 0)
	e.auth.rights[grouper] = []access.Right{access.GroupsRead}
	for _, path := range []string{groupsPath, groupMembersPath} {
		for _, c := range []struct {
			account, missing string
		}{
			{other, `"rights":["core.groups.read","core.members.read"]`},
			{reader, `"rights":["core.groups.read"]`},
			{grouper, `"rights":["core.members.read"]`},
		} {
			for _, suffix := range []string{"", "/check"} {
				rec := e.do(c.account, true, "GET", path+suffix+"?format=csv&columns=group", "")
				if rec.Code != 403 || !strings.Contains(rec.Body.String(), c.missing) {
					t.Errorf("%s%s as %s: %d %s", path, suffix, c.account, rec.Code, rec.Body)
				}
			}
		}
		rec := e.do(admin, false, "GET", path+"?format=csv&columns=id", "")
		if rec.Code != 403 || !strings.Contains(rec.Body.String(), "reauth_required") {
			t.Errorf("%s without fresh session: %d %s", path, rec.Code, rec.Body)
		}
		if rec := e.do("", true, "GET", path+"?format=csv&columns=id", ""); rec.Code != 401 {
			t.Errorf("%s without session: %d", path, rec.Code)
		}
	}
	for _, account := range []string{other, reader, grouper} {
		rec := e.do(account, false, "GET", Prefix+"/kinds", "")
		if strings.Contains(rec.Body.String(), `"key":"groups"`) || strings.Contains(rec.Body.String(), `"key":"group_members"`) {
			t.Errorf("kinds of %s: %s", account, rec.Body)
		}
	}
	if len(e.entries(ActionGroups))+len(e.entries(ActionGroupMembers)) != 0 {
		t.Error("a refused download was recorded")
	}
}

// Acceptance 4: the column groups of members, with its own right, one
// read per page.
func TestMembersGroupsColumn(t *testing.T) {
	e := newEnv(t, 2)
	e.clubGroups()
	counted := &countingGroups{Service: e.groups}
	s, err := New(Options{Store: e.st, Members: e.counted, Roles: e.roleSrc, Calendar: e.cal, Departments: e.depts, Groups: counted, Audit: e.log, PageSize: 2})
	if err != nil {
		t.Fatal(err)
	}
	if e.h, err = NewHandler(s, e.auth, e.auth); err != nil {
		t.Fatal(err)
	}

	// Three members on pages of two: two reads of the groups.
	rec := e.do(admin, true, "GET", membersPath+"?format=csv&columns=family_name,groups&status=all", "")
	want := "\ufefffamily_name,groups\r\nAbel,Fußballer; Übungsleiter\r\nBecker,\r\nClement,Übungsleiter\r\n"
	if rec.Code != 200 || rec.Body.String() != want {
		t.Fatalf("%d %q", rec.Code, rec.Body)
	}
	if counted.names != 2 {
		t.Errorf("GroupNamesOf called %d times, want 2", counted.names)
	}
	// Without the column no read of the groups.
	e.do(admin, true, "GET", membersPath+"?format=csv&columns=family_name&status=all", "")
	if counted.names != 2 {
		t.Errorf("GroupNamesOf called %d times without the column", counted.names)
	}
	rec = e.do(admin, true, "GET", membersPath+"?format=json&columns=groups&status=all", "")
	if !strings.Contains(rec.Body.String(), `{"groups":["Fußballer","Übungsleiter"]}`) || !strings.Contains(rec.Body.String(), `{"groups":[]}`) {
		t.Errorf("json %s", rec.Body)
	}

	// reader holds core.members.read only: the column is not listed and
	// choosing it is 403, naming the right.
	rec = e.do(reader, false, "GET", Prefix+"/kinds", "")
	if !strings.Contains(rec.Body.String(), `"departments","id"`) || strings.Contains(rec.Body.String(), `"groups"`) {
		t.Errorf("kinds of reader: %s", rec.Body)
	}
	if rec := e.do(admin, false, "GET", Prefix+"/kinds", ""); !strings.Contains(rec.Body.String(), `"departments","groups","id"`) {
		t.Errorf("kinds of admin: %s", rec.Body)
	}
	for _, suffix := range []string{"", "/check"} {
		rec := e.do(reader, true, "GET", membersPath+suffix+"?format=csv&columns=family_name,groups", "")
		if rec.Code != 403 || !strings.Contains(rec.Body.String(), `"rights":["core.groups.read"]`) {
			t.Errorf("reader%s: %d %s", suffix, rec.Code, rec.Body)
		}
	}
	if rec := e.do(reader, true, "GET", membersPath+"?format=csv&columns=family_name,departments", ""); rec.Code != 200 {
		t.Errorf("reader without the column: %d", rec.Code)
	}
}

// Without a source of the groups their kinds are not offered and the
// column groups stays empty.
func TestGroupsWithoutSource(t *testing.T) {
	e := newEnv(t, 0)
	e.clubGroups()
	s, err := New(Options{Store: e.st, Members: e.counted, Roles: e.roleSrc, Calendar: e.cal, Departments: e.depts, Audit: e.log})
	if err != nil {
		t.Fatal(err)
	}
	if e.h, err = NewHandler(s, e.auth, e.auth); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{groupsPath, groupMembersPath} {
		if rec := e.do(admin, true, "GET", path+"?format=csv&columns=id", ""); rec.Code != 404 {
			t.Errorf("%s: %d", path, rec.Code)
		}
	}
	if rec := e.do(admin, false, "GET", Prefix+"/kinds", ""); strings.Contains(rec.Body.String(), `"key":"group`) {
		t.Errorf("kinds %s", rec.Body)
	}
	rec := e.do(admin, true, "GET", membersPath+"?format=csv&columns=family_name,groups", "")
	if rec.Body.String() != "\ufefffamily_name,groups\r\nAbel,\r\nClement,\r\n" {
		t.Errorf("members: %q", rec.Body)
	}
}
