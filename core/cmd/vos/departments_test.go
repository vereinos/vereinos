package main

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/vereinos/vereinos/core/internal/access"
	"github.com/vereinos/vereinos/core/internal/audit"
	"github.com/vereinos/vereinos/core/internal/departments"
	"github.com/vereinos/vereinos/core/internal/store/storetest"
)

// scopeAuth holds core.members.read with the scope sc and no other right.
type scopeAuth struct{ sc access.Scope }

func (a scopeAuth) Authorize(*http.Request, access.Right) (access.Principal, error) {
	return access.Principal{}, access.Forbidden(access.DepartmentsWrite)
}

func (a scopeAuth) AuthorizeScope(_ *http.Request, right access.Right) (access.Principal, access.Scope, error) {
	if right != access.MembersRead {
		return access.Principal{}, access.Scope{}, access.Forbidden(right)
	}
	return access.Principal{ID: exportAdmin}, a.sc, nil
}

// vos departments list prints id and path of what the departments API of
// a test core lists: everything club-wide, only the scope with a scope
// (AC 10).
func TestDepartmentsList(t *testing.T) {
	ctx := context.Background()
	st := storetest.New(t)
	log, err := audit.New(st, audit.Options{Key: make([]byte, audit.KeySize)})
	if err != nil {
		t.Fatal(err)
	}
	svc, err := departments.New(st, log, 3)
	if err != nil {
		t.Fatal(err)
	}
	by := audit.Actor{Type: audit.ActorUser, ID: exportAdmin}
	create := func(name, parent string) string {
		d, err := svc.Create(ctx, by, departments.NewDepartment{Name: name, ParentID: parent})
		if err != nil {
			t.Fatal(err)
		}
		return d.ID
	}
	fb := create("Fußball", "")
	jugend := create("Jugend", fb)
	u11 := create("U11", jugend)
	tennis := create("Tennis", "")

	for _, c := range []struct {
		name string
		auth access.Authorizer
		want []string
	}{
		{"club-wide", allowAll{}, []string{fb + "  Fußball  ", jugend + "  Fußball / Jugend  ", u11 + "  Fußball / Jugend / U11  ", tennis + "  Tennis  "}},
		{"scope Jugend", scopeAuth{access.Scope{Departments: []string{jugend, u11}}}, []string{jugend + "  Jugend  ", u11 + "  Jugend / U11  "}},
	} {
		h, err := departments.NewHandler(svc, c.auth)
		if err != nil {
			t.Fatal(err)
		}
		configDir(t)
		f := newFakeCore(t, map[string]http.HandlerFunc{"GET /api/v1/departments": h.ServeHTTP})
		env := signIn(t, f)
		r := runCLI(t, env, "", "departments", "list")
		lines := strings.Split(strings.TrimRight(r.stdout, "\n"), "\n")
		if r.code != 0 || len(lines) != len(c.want)+1 || !strings.HasPrefix(lines[0], "ID") || !strings.Contains(lines[0], "PATH") {
			t.Fatalf("%s: %+v", c.name, r)
		}
		for _, w := range c.want {
			if !strings.Contains(r.stdout, w) {
				t.Errorf("%s: no line with %q in\n%s", c.name, w, r.stdout)
			}
		}
		r = runCLI(t, env, "", "departments", "list", "--json")
		var list []map[string]any
		if err := json.Unmarshal([]byte(r.stdout), &list); r.code != 0 || err != nil || len(list) != len(c.want) {
			t.Fatalf("%s --json = %+v", c.name, r)
		}
	}

	f := newFakeCore(t, map[string]http.HandlerFunc{"GET /api/v1/departments": reply(http.StatusOK, map[string]any{"departments": []map[string]any{
		{"id": "a", "parent_id": nil, "name": "A", "current_members": 3},
		{"id": "b", "parent_id": "c", "name": "B"},
		{"id": "c", "parent_id": "b", "name": "C"},
	}})})
	r := runCLI(t, signIn(t, f), "", "departments", "list")
	if r.code != 0 || !strings.Contains(r.stdout, "a   A      3") || !strings.Contains(r.stdout, "b   C / B  -") {
		t.Fatalf("counts and a broken tree = %+v", r)
	}
	for _, args := range [][]string{{"departments"}, {"departments", "delete"}, {"departments", "list", "x"}} {
		if r := runCLI(t, signIn(t, f), "", args...); r.code != 2 {
			t.Errorf("%v = %+v, want usage", args, r)
		}
	}
}
