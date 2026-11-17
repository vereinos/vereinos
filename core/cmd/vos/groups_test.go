package main

import (
	"encoding/json"
	"net/http"
	"reflect"
	"strings"
	"testing"
)

const (
	groupTrainers = "11111111-0000-4000-8000-000000000001"
	groupFootball = "11111111-0000-4000-8000-000000000002"
)

func groupsCore(t *testing.T, list http.HandlerFunc) *fakeCore {
	t.Helper()
	return newFakeCore(t, map[string]http.HandlerFunc{
		"GET /api/v1/groups": list,
		"GET /api/v1/groups/" + groupTrainers + "/members": reply(http.StatusOK, map[string]any{"on": "2026-11-17", "members": []map[string]any{
			{"id": "m1", "given_name": "Anna", "family_name": "Abel", "source": "manual"},
			{"id": "m2", "given_name": "Bert", "family_name": "Becker", "source": "manual"},
		}}),
	})
}

var groupList = reply(http.StatusOK, map[string]any{"groups": []map[string]any{
	{"id": groupFootball, "key": "fussballer", "name": "Fußballer", "kind": "rule", "rule": []any{}, "count": 12},
	{"id": groupTrainers, "key": "uebungsleiter", "name": "Übungsleiter", "kind": "manual", "rule": nil, "count": 2},
}})

// Acceptance 6: the tables of vos groups list and vos groups members.
func TestGroupsCommands(t *testing.T) {
	configDir(t)
	f := groupsCore(t, groupList)
	env := signIn(t, f)

	r := runCLI(t, env, "", "groups", "list")
	want := "KEY            NAME          KIND    MEMBERS\nfussballer     Fußballer     rule    12\nuebungsleiter  Übungsleiter  manual  2\n"
	if r.code != 0 || r.stdout != want {
		t.Fatalf("groups list = %+v, want stdout %q", r, want)
	}
	r = runCLI(t, env, "", "groups", "list", "--json")
	var list []map[string]any
	if err := json.Unmarshal([]byte(r.stdout), &list); r.code != 0 || err != nil || len(list) != 2 {
		t.Fatalf("groups list --json = %+v", r)
	}

	want = "FAMILY NAME  GIVEN NAME  SOURCE\nAbel         Anna        manual\nBecker       Bert        manual\n"
	for _, arg := range []string{"uebungsleiter", groupTrainers} {
		r = runCLI(t, env, "", "groups", "members", arg)
		if r.code != 0 || r.stdout != want {
			t.Fatalf("groups members %s = %+v, want stdout %q", arg, r, want)
		}
	}
	r = runCLI(t, env, "", "groups", "members", "--json", "uebungsleiter")
	if err := json.Unmarshal([]byte(r.stdout), &list); r.code != 0 || err != nil || len(list) != 2 {
		t.Fatalf("groups members --json = %+v", r)
	}
	calls := f.callList()
	if calls[len(calls)-1] != "GET /api/v1/groups/"+groupTrainers+"/members" {
		t.Fatalf("calls = %v", calls)
	}
}

// An unknown key is wrong usage and is not repeated; a missing right is
// exit 1 with the right named.
func TestGroupsErrors(t *testing.T) {
	configDir(t)
	f := groupsCore(t, groupList)
	env := signIn(t, f)
	r := runCLI(t, env, "", "groups", "members", "geheimgruppe")
	if r.code != 2 || !strings.Contains(r.stderr, "no group has this key or id") || strings.Contains(r.stderr, "geheimgruppe") || r.stdout != "" {
		t.Fatalf("unknown key = %+v", r)
	}
	if got := f.callList(); !reflect.DeepEqual(got, []string{"GET /api/v1/groups"}) {
		t.Fatalf("calls = %v", got)
	}

	for _, args := range [][]string{{"groups"}, {"groups", "delete"}, {"groups", "members"}, {"groups", "members", "a", "b"}} {
		if r := runCLI(t, env, "", args...); r.code != 2 {
			t.Errorf("%v = %+v, want exit 2", args, r)
		}
	}

	forbidden := groupsCore(t, reply(http.StatusForbidden, map[string]any{"error": "forbidden", "rights": []string{"core.groups.read"}}))
	env = signIn(t, forbidden)
	for _, args := range [][]string{{"groups", "list"}, {"groups", "members", "uebungsleiter"}} {
		r := runCLI(t, env, "", args...)
		if r.code != 1 || !strings.Contains(r.stderr, "not allowed: this needs the right core.groups.read") || r.stdout != "" {
			t.Errorf("%v = %+v", args, r)
		}
	}
}
