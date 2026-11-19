package members

import (
	"context"
	"errors"
	"slices"
	"testing"
)

// A scope keeps only the members its filter names, fails closed without a
// filter or departments and passes an error on, never all members.
func TestListScoped(t *testing.T) {
	ctx := context.Background()
	svc, _, _ := newService(t, 3, "2026-10-22")
	var ids []string
	for _, n := range []string{"Anna", "Bert", "Cora"} {
		m, err := svc.Create(ctx, testActor, NewMember{GivenName: n, FamilyName: "X", JoinedOn: "2020-01-01"})
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, m.ID)
	}
	list := func(opt ListOptions) ([]string, error) {
		ms, err := svc.List(ctx, opt)
		out := []string{}
		for _, m := range ms {
			out = append(out, m.ID)
		}
		slices.Sort(out)
		return out, err
	}
	scoped := ListOptions{Scoped: true, ScopeDepartments: []string{"d1"}}
	if got, err := list(scoped); err != nil || len(got) != 0 {
		t.Fatalf("without a filter = %v, %v", got, err)
	}
	failure := errors.New("database down")
	var asked [][]string
	svc.SetScopeFilter(func(_ context.Context, depts []string) ([]string, error) {
		asked = append(asked, depts)
		if slices.Contains(depts, "down") {
			return nil, failure
		}
		return []string{ids[0], ids[2]}, nil
	})
	want := []string{ids[0], ids[2]}
	slices.Sort(want)
	if got, err := list(scoped); err != nil || !slices.Equal(got, want) {
		t.Fatalf("scoped = %v, %v", got, err)
	}
	if got, err := list(ListOptions{Scoped: true}); err != nil || len(got) != 0 {
		t.Fatalf("scope without departments = %v, %v", got, err)
	}
	if _, err := list(ListOptions{Scoped: true, ScopeDepartments: []string{"down"}}); !errors.Is(err, failure) {
		t.Fatalf("failing filter = %v", err)
	}
	if got, err := list(ListOptions{}); err != nil || len(got) != 3 {
		t.Fatalf("club-wide = %v, %v", got, err)
	}
	for _, c := range []struct {
		id   string
		want bool
	}{{ids[0], true}, {ids[1], false}} {
		if ok, err := svc.InScope(ctx, c.id, []string{"d1"}); err != nil || ok != c.want {
			t.Errorf("InScope(%s) = %v, %v", c.id, ok, err)
		}
	}
	if ok, err := svc.InScope(ctx, ids[0], []string{"down"}); ok || !errors.Is(err, failure) {
		t.Errorf("InScope with a failing filter = %v, %v", ok, err)
	}
	if len(asked) != 5 {
		t.Errorf("filter asked %d times: %v", len(asked), asked)
	}
}
