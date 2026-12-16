package members

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"go/parser"
	"go/token"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/vereinos/vereinos/core/internal/access"
	"github.com/vereinos/vereinos/core/internal/store"
)

const (
	deptA       = "00000000-0000-4000-8000-00000000d001"
	deptUnknown = "00000000-0000-4000-8000-00000000d0ff"
)

// The department filter narrows List and CountMatching to the ids it
// returns, together with the status filter; without a department it is
// not asked.
func TestDepartmentFilter(t *testing.T) {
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

	// Without a filter set, a department is unknown, never a 500.
	if _, err := svc.List(ctx, ListOptions{Department: deptA}); !hasField(err, "department", "unknown") {
		t.Fatalf("no filter: %v", err)
	}

	type call struct {
		id      string
		subtree bool
	}
	var calls []call
	failure := errors.New("database down")
	svc.SetDepartmentFilter(func(_ context.Context, id string, subtree bool) ([]string, error) {
		calls = append(calls, call{id, subtree})
		switch id {
		case deptUnknown:
			return nil, fmt.Errorf("wrapped: %w", ErrUnknownDepartment)
		case deptA:
			return []string{ids[0], ids[2]}, nil
		}
		return nil, failure
	})
	for _, c := range []struct {
		name string
		opt  ListOptions
		want []string
	}{
		{"active in A", ListOptions{Department: deptA, Subtree: true}, []string{ids[0]}},
		{"all in A", ListOptions{Department: deptA, Status: StatusAll}, []string{ids[0], ids[2]}},
		{"left in A", ListOptions{Department: deptA, Status: StatusLeft}, []string{ids[2]}},
		{"no department", ListOptions{Status: StatusAll}, ids},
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
	if len(calls) != 6 || calls[0] != (call{deptA, true}) || calls[2] != (call{deptA, false}) {
		t.Fatalf("filter calls %v", calls)
	}
	if _, err := svc.List(ctx, ListOptions{Department: "xyz"}); !hasField(err, "department", "invalid") {
		t.Fatalf("malformed: %v", err)
	}
	if _, err := svc.List(ctx, ListOptions{Department: deptUnknown}); !hasField(err, "department", "unknown") {
		t.Fatalf("unknown: %v", err)
	}
	if _, err := svc.List(ctx, ListOptions{Department: "00000000-0000-4000-8000-00000000d002"}); !errors.Is(err, failure) {
		t.Fatalf("failure: %v", err)
	}
	if n, err := svc.Count(ctx, StatusActive); err != nil || n != 2 {
		t.Fatalf("Count = %d, %v", n, err)
	}
}

func hasField(err error, field, code string) bool {
	var v *ValidationError
	return errors.As(err, &v) && v.Fields[field] == code
}

// GET ?department=: 400 invalid for a malformed id before the service is
// asked, 400 unknown for an unknown department, never 500.
func TestAPIDepartmentFilter(t *testing.T) {
	a := newAPI(t)
	m, err := a.svc.Create(context.Background(), testActor, NewMember{GivenName: "Anna", FamilyName: "Beispiel", JoinedOn: "2020-01-01"})
	if err != nil {
		t.Fatal(err)
	}
	a.svc.SetDepartmentFilter(func(_ context.Context, id string, subtree bool) ([]string, error) {
		if id != deptA {
			return nil, ErrUnknownDepartment
		}
		if subtree {
			return []string{m.ID}, nil
		}
		return nil, nil
	})
	for _, c := range []struct {
		query string
		code  int
		want  string
	}{
		{"?department=" + deptA + "&subtree=1", http.StatusOK, m.ID},
		{"?department=" + deptA, http.StatusOK, `"members":[]`},
		{"?department=" + deptA + "&subtree=true&status=all", http.StatusOK, m.ID},
		{"?department=xyz", http.StatusBadRequest, `"department":"invalid"`},
		{"?department=" + deptUnknown, http.StatusBadRequest, `"department":"unknown"`},
		{"?department=" + deptA + "&subtree=yes", http.StatusBadRequest, `"subtree":"invalid"`},
	} {
		rec := a.do("GET", Prefix+c.query, "")
		if rec.Code != c.code || !strings.Contains(rec.Body.String(), c.want) {
			t.Errorf("%s: %d %s", c.query, rec.Code, rec.Body.String())
		}
	}
	// The right comes first: without it 403, also for a malformed id.
	a.auth.err = access.Forbidden(access.MembersRead)
	if rec := a.do("GET", Prefix+"?department=xyz", ""); rec.Code != http.StatusForbidden {
		t.Fatalf("without the right: %d", rec.Code)
	}
}

// The joining date does not move behind the start of a department
// membership: the trigger of migration 0040 answers joined_on =
// after_department_start, nothing is stored or recorded.
func TestUpdateJoinedAfterDepartmentStart(t *testing.T) {
	ctx := context.Background()
	a := newAPI(t)
	svc, st := a.svc, a.svc.st
	m, err := svc.Create(ctx, testActor, NewMember{GivenName: "Anna", FamilyName: "Beispiel", JoinedOn: "2020-01-01"})
	if err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{
		`INSERT INTO departments (id, key, name, created_at, updated_at) VALUES ('` + deptA + `', 'a', 'A', '2026-01-01T00:00:00Z', '2026-01-01T00:00:00Z')`,
		`INSERT INTO department_memberships (id, member_id, department_id, started_on, created_at, updated_at)
			VALUES ('00000000-0000-4000-8000-00000000e001', '` + m.ID + `', '` + deptA + `', '2021-01-01', '2026-01-01T00:00:00Z', '2026-01-01T00:00:00Z')`,
	} {
		if _, err := st.DB().Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	before := len(records(t, svc))
	later := "2021-01-02"
	if _, err := svc.Update(ctx, testActor, m.ID, Changes{JoinedOn: &later}); !hasField(err, "joined_on", CodeAfterDepartmentStart) {
		t.Fatalf("err = %v", err)
	}
	if got, _ := svc.Get(ctx, m.ID); got.JoinedOn != "2020-01-01" || len(records(t, svc)) != before {
		t.Fatalf("stored %+v, %d entries", got, len(records(t, svc))-before)
	}
	same := "2021-01-01"
	if _, err := svc.Update(ctx, testActor, m.ID, Changes{JoinedOn: &same}); err != nil {
		t.Fatalf("joined on the start: %v", err)
	}
	if rec := a.do("PATCH", Prefix+"/"+m.ID, `{"joined_on":"2021-06-01"}`); rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), `"joined_on":"after_department_start"`) {
		t.Fatalf("API: %d %s", rec.Code, rec.Body.String())
	}
}

// Criterion 6: members depends neither on departments nor on groups, not
// even indirectly; vos-core wires the filters.
func TestMembersDoesNotImportDepartments(t *testing.T) {
	const module = "github.com/vereinos/vereinos/"
	root, err := filepath.Abs("../../..")
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	var visit func(pkg string)
	visit = func(pkg string) {
		if seen[pkg] {
			return
		}
		seen[pkg] = true
		if pkg == module+"core/internal/departments" || pkg == module+"core/internal/groups" {
			t.Fatalf("members depends on %s", pkg)
		}
		dir := filepath.Join(root, strings.TrimPrefix(pkg, module))
		entries, err := os.ReadDir(dir)
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range entries {
			name := e.Name()
			if e.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
				continue
			}
			f, err := parser.ParseFile(token.NewFileSet(), filepath.Join(dir, name), nil, parser.ImportsOnly)
			if err != nil {
				t.Fatal(err)
			}
			for _, imp := range f.Imports {
				p, _ := strconv.Unquote(imp.Path.Value)
				if strings.HasPrefix(p, module) {
					visit(p)
				}
			}
		}
	}
	visit(module + "core/internal/members")
	if !seen[module+"core/internal/store"] {
		t.Fatal("the walk did not follow the imports")
	}
}

// ImportWith hands its hook the member of every entry: the new one, or
// the one of the register with the same name and joining date. An error
// of the hook rolls back the import.
func TestImportWithAfter(t *testing.T) {
	ctx := context.Background()
	svc, _, st := newService(t, 3, "2026-05-01")
	known, err := svc.Create(ctx, testActor, NewMember{GivenName: "Anna", FamilyName: "Alt", JoinedOn: "2020-01-01"})
	if err != nil {
		t.Fatal(err)
	}
	ms := []ImportMember{
		{GivenName: "Bert", FamilyName: "Neu", JoinedOn: "2021-01-01"},
		{GivenName: "anna", FamilyName: "ALT", JoinedOn: "2020-01-01"},
	}
	var got []string
	res, err := svc.ImportWith(ctx, testActor, ms, nil, nil, func(_ context.Context, tx *sql.Tx, ids []string) error {
		got = ids
		// The new member is there in the transaction.
		var n int
		return tx.QueryRowContext(ctx, `SELECT count(*) FROM members WHERE id = ?`, ids[0]).Scan(&n)
	})
	if err != nil || res.Created != 1 || res.Skipped != 1 {
		t.Fatalf("import: %+v %v", res, err)
	}
	if len(got) != 2 || got[1] != known.ID || got[0] == "" || got[0] == known.ID {
		t.Fatalf("ids %v", got)
	}

	before := countMembers(t, st)
	failure := errors.New("refused")
	_, err = svc.ImportWith(ctx, testActor, []ImportMember{{GivenName: "Carla", FamilyName: "Neu", JoinedOn: "2022-01-01"}}, nil, nil,
		func(context.Context, *sql.Tx, []string) error { return failure })
	if !errors.Is(err, failure) || countMembers(t, st) != before {
		t.Fatalf("hook error: %v", err)
	}
}

// A key more than one member of the register has gives the hook no id:
// ImportWith does not guess which of them the entry means.
func TestImportWithAfterAmbiguous(t *testing.T) {
	ctx := context.Background()
	svc, _, _ := newService(t, 3, "2026-05-01")
	for range 2 {
		if _, err := svc.Create(ctx, testActor, NewMember{GivenName: "Max", FamilyName: "Müller", JoinedOn: "2020-01-01"}); err != nil {
			t.Fatal(err)
		}
	}
	var got []string
	res, err := svc.ImportWith(ctx, testActor, []ImportMember{{GivenName: "Max", FamilyName: "Müller", JoinedOn: "2020-01-01"}}, nil, nil,
		func(_ context.Context, _ *sql.Tx, ids []string) error {
			got = ids
			return nil
		})
	if err != nil || res.Created != 0 || res.Skipped != 1 {
		t.Fatalf("import: %+v %v", res, err)
	}
	if len(got) != 1 || got[0] != "" {
		t.Fatalf("ids %v", got)
	}
}

func countMembers(t *testing.T, st *store.Store) int {
	t.Helper()
	var n int
	if err := st.DB().QueryRow(`SELECT count(*) FROM members`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}
