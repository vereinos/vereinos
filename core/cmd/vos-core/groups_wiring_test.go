package main

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/vereinos/vereinos/core/internal/audit"
	"github.com/vereinos/vereinos/core/internal/departments"
	"github.com/vereinos/vereinos/core/internal/groups"
	"github.com/vereinos/vereinos/core/internal/members"
	"github.com/vereinos/vereinos/core/internal/ropa"
	"github.com/vereinos/vereinos/core/internal/store/storetest"
)

// Groups through the real core: the routes, also the one below the member
// API, reach the groups handler; a rule group follows a membership; the
// record of processing activities names group_members; and erasing a
// member, on request or after its retention, takes its entries along
// (criterion 10).
func TestGroupsWiring(t *testing.T) {
	ctx := context.Background()
	c, h, code := newWiredCore(t, storetest.New(t))
	b := newBrowser(t, h)
	b.want(b.do("GET", groups.Prefix, nil), http.StatusUnauthorized)
	b.want(b.do("GET", members.Prefix+"/00000000-0000-4000-8000-000000000001/groups", nil), http.StatusUnauthorized)
	b.setup(code)

	newMember := func(given string) string {
		return b.want(b.do("POST", members.Prefix, map[string]string{"given_name": given, "family_name": "Beispiel", "joined_on": "2020-01-01"}), http.StatusCreated).str("id")
	}
	anna, bert := newMember("Anna"), newMember("Bert")
	trainers := b.want(b.do("POST", groups.Prefix, map[string]string{"name": "Übungsleiter", "kind": "manual"}), http.StatusCreated).str("id")
	for _, m := range []string{anna, bert} {
		b.want(b.do("POST", groups.Prefix+"/"+trainers+"/members", map[string]string{"member_id": m}), http.StatusNoContent)
	}
	foot := b.want(b.do("POST", departments.Prefix, map[string]string{"name": "Fußball"}), http.StatusCreated).str("id")
	players := b.want(b.do("POST", groups.Prefix, map[string]any{"name": "Spieler", "kind": "rule", "rule": []map[string]any{{"department_id": foot}}}), http.StatusCreated).str("id")
	ms := b.want(b.do("POST", members.Prefix+"/"+anna+"/departments", map[string]string{"department_id": foot, "started_on": "2021-01-01"}), http.StatusCreated).str("id")
	r := b.want(b.do("GET", members.Prefix+"/"+anna+"/groups", nil), http.StatusOK)
	if list, _ := r.body["groups"].([]any); len(list) != 2 {
		t.Fatalf("groups of anna = %v", r.body)
	}
	// The member list filters by a group, as MembersOf gives it; the
	// preview counts a rule; both through the real wiring.
	ids := func(r reply) []string {
		var out []string
		for _, m := range r.body["members"].([]any) {
			out = append(out, m.(map[string]any)["id"].(string))
		}
		slices.Sort(out)
		return out
	}
	want := []string{anna, bert}
	slices.Sort(want)
	if got := ids(b.want(b.do("GET", members.Prefix+"?group="+trainers, nil), http.StatusOK)); !slices.Equal(got, want) {
		t.Fatalf("members of the manual group = %v", got)
	}
	if got := ids(b.want(b.do("GET", members.Prefix+"?group="+players, nil), http.StatusOK)); !slices.Equal(got, []string{anna}) {
		t.Fatalf("members of the rule group = %v", got)
	}
	for q, code := range map[string]string{
		"?group=" + departments.NewID(): "unknown",
		"?group=x":                      "invalid",
		"?group=" + trainers + "&department=" + foot: "conflict",
	} {
		if r := b.want(b.do("GET", members.Prefix+q, nil), http.StatusBadRequest); fmt.Sprint(r.body["fields"]) != "map[group:"+code+"]" {
			t.Errorf("%s: %v", q, r.body)
		}
	}
	if r := b.want(b.do("POST", groups.Prefix+"/preview", map[string]any{"rule": []map[string]any{{"department_id": foot}}}), http.StatusOK); r.body["count"] != float64(1) {
		t.Fatalf("preview = %v", r.body)
	}

	// Anna's membership is in the way first; without it the rule.
	b.want(b.do("DELETE", members.Prefix+"/"+anna+"/departments/"+ms, nil), http.StatusNoContent)
	if r := b.want(b.do("DELETE", departments.Prefix+"/"+foot, nil), http.StatusConflict); r.str("error") != "in_use" || r.str("reason") != departments.InUseGroupRules {
		t.Fatalf("delete department = %v", r.body)
	}

	// The record of processing activities names the entries.
	if r := b.want(b.do("GET", ropa.Prefix+"?lang=de", nil), http.StatusOK); !strings.Contains(fmt.Sprint(r.body), "group_members") {
		t.Fatal("records without group_members")
	}

	entries := func(member string) int {
		t.Helper()
		var n int
		if err := c.st.DB().QueryRow(`SELECT count(*) FROM group_members WHERE member_id = ?`, member).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	by := audit.Actor{Type: audit.ActorUser, ID: "test"}
	if _, err := c.members.EraseNow(ctx, by, anna, members.EraseReasonRequest); err != nil {
		t.Fatal(err)
	}
	if n := entries(anna); n != 0 {
		t.Fatalf("entries of the member erased on request = %d", n)
	}
	// Left long ago: the purge erases the member and its entry.
	if _, err := c.st.DB().Exec(`UPDATE members SET joined_on = '2000-01-01' WHERE id = ?`, bert); err != nil {
		t.Fatal(err)
	}
	if _, err := c.members.Leave(ctx, audit.Actor{Type: audit.ActorSystem, ID: "test"}, bert, "2001-06-30"); err != nil {
		t.Fatal(err)
	}
	if entries(bert) != 1 {
		t.Fatal("leaving removed the entry")
	}
	if n, err := c.members.PurgeExpired(ctx); err != nil || n != 1 {
		t.Fatalf("members purge = %d, %v", n, err)
	}
	if n := entries(bert); n != 0 {
		t.Fatalf("entries of the member erased after its retention = %d", n)
	}
	if got := b.want(b.do("GET", groups.Prefix+"/"+trainers+"/members", nil), http.StatusOK).body["members"].([]any); len(got) != 0 {
		t.Fatalf("members left = %v", got)
	}
	b.want(b.do("GET", groups.Prefix+"/"+players+"/members", nil), http.StatusOK)
}
