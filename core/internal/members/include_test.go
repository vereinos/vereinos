package members

import (
	"context"
	"encoding/json"
	"net/http"
	"reflect"
	"slices"
	"strings"
	"testing"

	"vereinos.org/vereinos/core/internal/access"
)

// scopeAuth is fakeAuth that answers reading with a scope.
type scopeAuth struct {
	*fakeAuth
	scope access.Scope
}

func (s scopeAuth) AuthorizeScope(r *http.Request, right access.Right) (access.Principal, access.Scope, error) {
	p, err := s.Authorize(r, right)
	return p, s.scope, err
}

// GET /members?include=departments gives every member of the page the
// departments it is in today, in one lookup per page; a scope sees only
// the departments within it; without include nothing changes (W1d, AC 11).
func TestListIncludeDepartments(t *testing.T) {
	ctx := context.Background()
	svc, _, _ := newService(t, 3, "2026-05-01")
	ids := map[string]string{}
	for _, n := range []string{"Anna", "Bert", "Cora"} {
		m, err := svc.Create(ctx, testActor, NewMember{GivenName: n, FamilyName: "X", JoinedOn: "2020-01-01"})
		if err != nil {
			t.Fatal(err)
		}
		ids[n] = m.ID
	}
	var asked [][]string
	svc.SetDepartmentsOf(func(_ context.Context, memberIDs []string) (map[string][]string, error) {
		asked = append(asked, slices.Sorted(slices.Values(memberIDs)))
		return map[string][]string{ids["Anna"]: {"fb", "jugend", "tennis"}, ids["Bert"]: {"tennis"}}, nil
	})
	svc.SetScopeFilter(func(context.Context, Querier, []string, string) ([]string, error) { return []string{ids["Anna"]}, nil })

	type row struct {
		ID          string    `json:"id"`
		Departments *[]string `json:"departments"`
	}
	list := func(sc access.Scope, query string) (int, map[string]*[]string, string) {
		h, err := NewHandler(svc, scopeAuth{&fakeAuth{principal: access.Principal{ID: "p1"}}, sc})
		if err != nil {
			t.Fatal(err)
		}
		a := &apiTest{t: t, svc: svc, h: h}
		rec := a.do("GET", Prefix+query, "")
		var body struct{ Members []row }
		_ = json.Unmarshal(rec.Body.Bytes(), &body)
		out := map[string]*[]string{}
		for _, m := range body.Members {
			out[m.ID] = m.Departments
		}
		return rec.Code, out, rec.Body.String()
	}
	all := access.Scope{All: true}
	fb := access.Scope{Departments: []string{"fb", "jugend"}}
	ptr := func(s ...string) *[]string {
		if s == nil {
			s = []string{}
		}
		return &s
	}
	tests := []struct {
		name   string
		scope  access.Scope
		query  string
		status int
		want   map[string]*[]string
		asks   int
	}{
		{"without include", all, "", 200, map[string]*[]string{ids["Anna"]: nil, ids["Bert"]: nil, ids["Cora"]: nil}, 0},
		{"club-wide", all, "?include=departments", 200,
			map[string]*[]string{ids["Anna"]: ptr("fb", "jugend", "tennis"), ids["Bert"]: ptr("tennis"), ids["Cora"]: ptr()}, 1},
		{"scope: only its departments", fb, "?include=departments", 200, map[string]*[]string{ids["Anna"]: ptr("fb", "jugend")}, 1},
		{"unknown include", all, "?include=groups", 400, map[string]*[]string{}, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			asked = nil
			status, got, body := list(tt.scope, tt.query)
			if status != tt.status || !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("GET %s = %d %s", tt.query, status, body)
			}
			if len(asked) != tt.asks {
				t.Fatalf("lookups = %v, want %d", asked, tt.asks)
			}
			if tt.asks > 0 && len(asked[0]) != len(tt.want) {
				t.Fatalf("asked for %v, want the members of the page", asked[0])
			}
			if tt.status == 400 && !strings.Contains(body, `"include":"invalid"`) {
				t.Fatalf("body = %s", body)
			}
		})
	}
}
