package members

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/vereinos/vereinos/core/internal/access"
)

const (
	groupA       = "00000000-0000-4000-8000-00000000a001"
	groupUnknown = "00000000-0000-4000-8000-00000000a0ff"
)

// The group filter narrows List and CountMatching to the ids it returns,
// together with the status filter; it is not combined with a department.
func TestGroupFilter(t *testing.T) {
	ctx := context.Background()
	svc, _, _ := newService(t, 3, "2026-05-01")
	var ids []string
	for _, name := range []string{"Anna", "Bert", "Carla"} {
		m, err := svc.Create(ctx, testActor, NewMember{GivenName: name, FamilyName: "Beispiel", JoinedOn: "2020-01-01"})
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, m.ID)
	}
	if _, err := svc.Leave(ctx, testActor, ids[2], "2026-01-01"); err != nil {
		t.Fatal(err)
	}

	// Without a filter set, a group is unknown, never a 500.
	if _, err := svc.List(ctx, ListOptions{Group: groupA}); !hasField(err, "group", "unknown") {
		t.Fatalf("no filter: %v", err)
	}

	var calls []string
	failure := errors.New("database down")
	svc.SetGroupFilter(func(_ context.Context, id string) ([]string, error) {
		calls = append(calls, id)
		switch id {
		case groupUnknown:
			return nil, fmt.Errorf("wrapped: %w", ErrUnknownGroup)
		case groupA:
			return []string{ids[0], ids[2]}, nil
		}
		return nil, failure
	})
	for _, c := range []struct {
		name string
		opt  ListOptions
		want []string
	}{
		{"active in A", ListOptions{Group: groupA}, []string{ids[0]}},
		{"all in A", ListOptions{Group: groupA, Status: StatusAll}, []string{ids[0], ids[2]}},
		{"left in A", ListOptions{Group: groupA, Status: StatusLeft}, []string{ids[2]}},
	} {
		ms, err := svc.List(ctx, c.opt)
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		var got []string
		for _, m := range ms {
			got = append(got, m.ID)
		}
		if !slices.Equal(got, c.want) {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
		if n, err := svc.CountMatching(ctx, c.opt); err != nil || n != len(c.want) {
			t.Errorf("%s: count %d, %v", c.name, n, err)
		}
	}
	for _, c := range []struct {
		name string
		opt  ListOptions
		code string
	}{
		{"malformed", ListOptions{Group: "xyz"}, "invalid"},
		{"unknown", ListOptions{Group: groupUnknown}, "unknown"},
		{"with a department", ListOptions{Group: groupA, Department: deptA}, "conflict"},
	} {
		if _, err := svc.List(ctx, c.opt); !hasField(err, "group", c.code) {
			t.Errorf("%s: %v", c.name, err)
		}
	}
	if _, err := svc.List(ctx, ListOptions{Group: "00000000-0000-4000-8000-00000000a002"}); !errors.Is(err, failure) {
		t.Fatalf("failure: %v", err)
	}
	if slices.Contains(calls, "xyz") {
		t.Fatal("the filter was asked for a malformed id")
	}
}

// GET ?group=: 403 with the right named without groups.read, 400 invalid,
// unknown or conflict, never 500.
func TestAPIGroupFilter(t *testing.T) {
	a := newAPI(t)
	m, err := a.svc.Create(context.Background(), testActor, NewMember{GivenName: "Anna", FamilyName: "Beispiel", JoinedOn: "2020-01-01"})
	if err != nil {
		t.Fatal(err)
	}
	a.svc.SetGroupFilter(func(_ context.Context, id string) ([]string, error) {
		if id != groupA {
			return nil, ErrUnknownGroup
		}
		return []string{m.ID}, nil
	})
	a.svc.SetDepartmentFilter(func(context.Context, string, bool) ([]string, error) { return nil, nil })
	for _, c := range []struct {
		query string
		code  int
		want  string
	}{
		{"?group=" + groupA, http.StatusOK, m.ID},
		{"?group=" + groupA + "&status=left", http.StatusOK, `"members":[]`},
		{"?group=xyz", http.StatusBadRequest, `"group":"invalid"`},
		{"?group=" + groupUnknown, http.StatusBadRequest, `"group":"unknown"`},
		{"?group=" + groupA + "&department=" + deptA, http.StatusBadRequest, `"group":"conflict"`},
		{"?department=" + deptA + "&group=xyz", http.StatusBadRequest, `"group":"invalid"`},
	} {
		rec := a.do("GET", Prefix+c.query, "")
		if rec.Code != c.code || !strings.Contains(rec.Body.String(), c.want) {
			t.Errorf("%s: %d %s", c.query, rec.Code, rec.Body.String())
		}
	}
	if !slices.Contains(a.auth.rights, access.GroupsRead) {
		t.Fatal("groups.read was not asked")
	}

	// Without groups.read: 403 naming it, also for a malformed id; the list
	// without a group stays open.
	a.auth.lacking = access.GroupsRead
	for _, q := range []string{"?group=" + groupA, "?group=xyz"} {
		rec := a.do("GET", Prefix+q, "")
		if rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), `"rights"`) || !strings.Contains(rec.Body.String(), string(access.GroupsRead)) {
			t.Errorf("%s without groups.read: %d %s", q, rec.Code, rec.Body.String())
		}
	}
	if rec := a.do("GET", Prefix, ""); rec.Code != http.StatusOK {
		t.Fatalf("list without a group: %d", rec.Code)
	}
}
