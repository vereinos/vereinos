package main

import (
	"context"
	"net/http"
	"slices"
	"testing"

	"github.com/vereinos/vereinos/core/internal/audit"
	"github.com/vereinos/vereinos/core/internal/departments"
	"github.com/vereinos/vereinos/core/internal/members"
	"github.com/vereinos/vereinos/core/internal/store/storetest"
)

// Departments through the real core: the routes below the member API
// reach the departments handler, the member list filters by department
// with sub-departments (criterion 6), erasing a member on request takes
// its memberships along (criterion 7), and the daily purge has its own
// job for ended memberships.
func TestDepartmentsWiring(t *testing.T) {
	ctx := context.Background()
	c, h, code := newWiredCore(t, storetest.New(t))
	b := newBrowser(t, h)
	b.want(b.do("GET", departments.Prefix, nil), http.StatusUnauthorized)
	b.want(b.do("GET", members.Prefix+"/"+"00000000-0000-4000-8000-000000000001/departments", nil), http.StatusUnauthorized)
	b.setup(code)

	newMember := func(given, joined string) string {
		r := b.want(b.do("POST", members.Prefix, map[string]string{"given_name": given, "family_name": "Beispiel", "joined_on": joined}), http.StatusCreated)
		return r.str("id")
	}
	foot := b.want(b.do("POST", departments.Prefix, map[string]string{"name": "Fußball"}), http.StatusCreated).str("id")
	youth := b.want(b.do("POST", departments.Prefix, map[string]string{"name": "Jugend", "parent_id": foot}), http.StatusCreated).str("id")
	tennis := b.want(b.do("POST", departments.Prefix, map[string]string{"name": "Tennis"}), http.StatusCreated).str("id")
	anna, bert, carla, dora := newMember("Anna", "2020-01-01"), newMember("Bert", "2020-01-01"), newMember("Carla", "2020-01-01"), newMember("Dora", "2020-01-01")
	join := func(member, dept, start string) string {
		return b.want(b.do("POST", members.Prefix+"/"+member+"/departments", map[string]string{"department_id": dept, "started_on": start}), http.StatusCreated).str("id")
	}
	join(anna, youth, "2021-01-01")
	join(bert, foot, "2021-01-01")
	ended := join(carla, youth, "2021-01-01")
	b.want(b.do("PATCH", members.Prefix+"/"+carla+"/departments/"+ended, map[string]string{"ended_on": "2022-12-31"}), http.StatusOK)
	join(dora, tennis, "2021-01-01")

	list := func(query string) []string {
		t.Helper()
		r := b.want(b.do("GET", members.Prefix+query, nil), http.StatusOK)
		var ids []string
		for _, m := range r.body["members"].([]any) {
			ids = append(ids, m.(map[string]any)["id"].(string))
		}
		slices.Sort(ids)
		return ids
	}
	want := []string{anna, bert}
	slices.Sort(want)
	if got := list("?department=" + foot + "&subtree=1"); !slices.Equal(got, want) {
		t.Fatalf("subtree = %v, want %v", got, want)
	}
	if got := list("?department=" + foot); !slices.Equal(got, []string{bert}) {
		t.Fatalf("without subtree = %v", got)
	}
	if got := list("?department=" + youth + "&status=all"); !slices.Equal(got, []string{anna}) {
		t.Fatalf("youth = %v", got)
	}
	if r := b.want(b.do("GET", members.Prefix+"?department=xyz", nil), http.StatusBadRequest); r.body["fields"].(map[string]any)["department"] != "invalid" {
		t.Fatalf("malformed = %v", r.body)
	}
	if r := b.want(b.do("GET", members.Prefix+"?department=00000000-0000-4000-8000-0000000000ff&subtree=1", nil), http.StatusBadRequest); r.body["fields"].(map[string]any)["department"] != "unknown" {
		t.Fatalf("unknown = %v", r.body)
	}
	if r := b.want(b.do("PATCH", members.Prefix+"/"+anna, map[string]string{"joined_on": "2021-06-01"}), http.StatusBadRequest); r.body["fields"].(map[string]any)["joined_on"] != "after_department_start" {
		t.Fatalf("joined_on = %v", r.body)
	}

	// Erasing a member removes its memberships with it.
	if _, err := c.members.EraseNow(ctx, audit.Actor{Type: audit.ActorUser, ID: "test"}, dora, members.EraseReasonRequest); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := c.st.DB().QueryRow(`SELECT count(*) FROM department_memberships WHERE member_id = ?`, dora).Scan(&n); err != nil || n != 0 {
		t.Fatalf("memberships of the erased member = %d, %v", n, err)
	}
	b.want(b.do("DELETE", departments.Prefix+"/"+tennis, nil), http.StatusNoContent)

	// The purge job is the service's own run.
	job := departmentsPurgeJob(c.departments)
	if job.name != "department memberships" || job.run(ctx) != nil {
		t.Fatalf("purge job %q", job.name)
	}
}
