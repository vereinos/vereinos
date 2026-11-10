package store

import (
	"context"
	"errors"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
	"time"
)

// Acceptance 4: 0005 runs on a database with data from 0001 to 0004; a
// second group for the same role fails, and so does a role on a direct
// conversation.
func TestMigrationRoleGroups(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), FileName)
	before := fstest.MapFS{}
	for _, n := range []string{"0001_init.sql", "0002_files.sql", "0003_notify.sql", "0004_search.sql"} {
		data, err := migrationFiles.ReadFile("migrations/" + n)
		if err != nil {
			t.Fatal(err)
		}
		before[n] = &fstest.MapFile{Data: data}
	}
	old, err := open(ctx, path, before)
	if err != nil {
		t.Fatal(err)
	}
	signIn(t, old, "ada", t0)
	signIn(t, old, "bob", t0)
	g := Conversation{ID: rawConversation(t, old, KindGroup, "Vorstand", "ada", "bob")}
	d := Conversation{ID: rawConversation(t, old, KindDirect, "", "ada", "bob")}
	if _, _, err := old.PostMessage(ctx, "ada", g.ID, "Hallo Vorstand", 0, t0); err != nil {
		t.Fatal(err)
	}
	_ = old.Close()

	s, err := Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	list, err := s.Conversations(ctx, "bob")
	if err != nil || len(list) != 2 || list[0].Role != nil || list[1].Role != nil {
		t.Fatalf("after 0005: %+v %v", list, err)
	}
	if hits, err := s.Search(ctx, "bob", "Vorstand", 0, 5); err != nil || len(hits) != 1 {
		t.Fatalf("search after 0005: %v %v", hits, err)
	}
	for _, tc := range []struct {
		name, query string
		args        []any
	}{
		{"role on a direct conversation", `UPDATE conversations SET role_id = 'trainer' WHERE id = ?`, []any{d.ID}},
		{"empty role", `UPDATE conversations SET role_id = '' WHERE id = ?`, []any{g.ID}},
		{"long role", `UPDATE conversations SET role_id = ? WHERE id = ?`, []any{strings.Repeat("a", 65), g.ID}},
	} {
		if _, err := s.w.ExecContext(ctx, tc.query, tc.args...); err == nil {
			t.Errorf("%s: no error", tc.name)
		}
	}
	if _, err := s.w.ExecContext(ctx, `UPDATE conversations SET role_id = 'trainer' WHERE id = ?`, g.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.w.ExecContext(ctx, `INSERT INTO conversations (kind, name, created_at, role_id) VALUES ('group', 'Zweite', ?, 'trainer')`, FormatTime(t0)); err == nil {
		t.Fatal("a second group for the same role")
	}
	if _, err := s.CreateRoleGroup(ctx, "ada", "Trainer", "", "trainer", nil, t0); !errors.As(err, new(*RoleTakenError)) {
		t.Fatalf("CreateRoleGroup on a taken role: %v", err)
	}
}

func TestCreateRoleGroup(t *testing.T) {
	ctx := context.Background()
	s, _ := openTest(t)
	signIn(t, s, "ada", t0)
	signIn(t, s, "cem", t0)
	// bob never signed in: his account is created.
	c, err := s.CreateRoleGroup(ctx, "ada", "Alle Trainer", "Absprachen", "trainer", []string{"ada", "bob"}, t0)
	if err != nil {
		t.Fatal(err)
	}
	if c.Role == nil || *c.Role != "trainer" || c.Kind != KindGroup || len(c.Members) != 2 ||
		c.Members[0] != (Member{"ada", RoleLead}) || c.Members[1] != (Member{"bob", RoleMember}) {
		t.Fatalf("group %+v", c)
	}
	var taken *RoleTakenError
	if _, err := s.CreateRoleGroup(ctx, "bob", "Noch eine", "", "trainer", []string{"bob"}, t0); !errors.As(err, &taken) || taken.ID != c.ID || !taken.Member {
		t.Fatalf("member asks again: %v", err)
	}
	if _, err := s.CreateRoleGroup(ctx, "cem", "Noch eine", "", "trainer", []string{"cem"}, t0); !errors.As(err, &taken) || taken.Member {
		t.Fatalf("non-member asks again: %v", err)
	}
	list, err := s.Conversations(ctx, "bob")
	if err != nil || len(list) != 1 || list[0].Role == nil || *list[0].Role != "trainer" {
		t.Fatalf("conversations of bob %+v %v", list, err)
	}
	groups, err := s.RoleGroups(ctx)
	if err != nil || len(groups) != 1 || groups[0].ID != c.ID || groups[0].Role != "trainer" || !slices.Equal(groups[0].Members, []string{"ada", "bob"}) {
		t.Fatalf("role groups %+v %v", groups, err)
	}
}

// Adding, removing and leaving by hand are refused in a role group; a
// stranger still gets ErrNotFound, a non-lead ErrForbidden.
func TestRoleGroupRefusesHand(t *testing.T) {
	ctx := context.Background()
	s, _ := openTest(t)
	for _, sub := range []string{"ada", "bob", "cem"} {
		signIn(t, s, sub, t0)
	}
	c, err := s.CreateRoleGroup(ctx, "ada", "Alle Trainer", "", "trainer", []string{"ada", "bob"}, t0)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name string
		do   func() error
		want error
	}{
		{"lead adds", func() error { _, _, err := s.AddMember(ctx, "ada", c.ID, "cem", t0, KnownOnly); return err }, ErrRoleBound},
		{"member adds", func() error { _, _, err := s.AddMember(ctx, "bob", c.ID, "cem", t0, KnownOnly); return err }, ErrForbidden},
		{"lead removes", func() error { _, err := s.RemoveMember(ctx, "ada", c.ID, "bob"); return err }, ErrRoleBound},
		{"member leaves", func() error { _, err := s.RemoveMember(ctx, "bob", c.ID, "bob"); return err }, ErrRoleBound},
		{"lead leaves", func() error { _, err := s.RemoveMember(ctx, "ada", c.ID, "ada"); return err }, ErrRoleBound},
		{"stranger leaves", func() error { _, err := s.RemoveMember(ctx, "cem", c.ID, "cem"); return err }, ErrNotFound},
	} {
		if err := tc.do(); !errors.Is(err, tc.want) {
			t.Errorf("%s: %v, want %v", tc.name, err, tc.want)
		}
	}
	name := "Neu"
	if _, err := s.UpdateGroup(ctx, "ada", c.ID, &name, nil); err != nil {
		t.Errorf("lead renames: %v", err)
	}
	if _, err := s.UpdateGroup(ctx, "bob", c.ID, &name, nil); !errors.Is(err, ErrForbidden) {
		t.Errorf("member renames: %v", err)
	}
	if err := s.SetMuted(ctx, "bob", c.ID, true); err != nil {
		t.Errorf("member mutes: %v", err)
	}
}

func TestReconcileHelpers(t *testing.T) {
	ctx := context.Background()
	s, _ := openTest(t)
	for _, sub := range []string{"ada", "bob", "cem"} {
		signIn(t, s, sub, t0)
	}
	rg, err := s.CreateRoleGroup(ctx, "ada", "Alle Trainer", "", "trainer", []string{"ada"}, t0)
	if err != nil {
		t.Fatal(err)
	}
	g, err := s.CreateGroup(ctx, "bob", "Vorstand", "", []string{"ada"}, t0, KnownOnly)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, _, err := s.CreateDirect(ctx, "ada", "cem", t0, KnownOnly); err != nil {
		t.Fatal(err)
	}
	subs, err := s.GroupSubjects(ctx)
	if err != nil || !slices.Equal(subs["ada"], []int64{rg.ID, g.ID}) || !slices.Equal(subs["bob"], []int64{g.ID}) || subs["cem"] != nil {
		t.Fatalf("group subjects %v %v", subs, err)
	}

	// Joining: new subjects only, accounts created; a wrong role does nothing.
	c, added, err := s.JoinRoleGroup(ctx, rg.ID, "trainer", []string{"ada", "dora", "cem"}, t0.Add(time.Minute))
	if err != nil || !slices.Equal(added, []string{"cem", "dora"}) || len(c.Members) != 3 {
		t.Fatalf("join %+v %v %v", c, added, err)
	}
	if _, _, err := s.JoinRoleGroup(ctx, rg.ID, "kassenwart", []string{"bob"}, t0); !errors.Is(err, ErrNotFound) {
		t.Fatalf("join with another role: %v", err)
	}
	if _, _, err := s.JoinRoleGroup(ctx, g.ID, "trainer", []string{"cem"}, t0); !errors.Is(err, ErrNotFound) {
		t.Fatalf("join a normal group: %v", err)
	}

	// Leaving without rights: the lead goes to the member present longest.
	res, err := s.LeaveGroup(ctx, rg.ID, "ada")
	if err != nil || res.Deleted || !slices.Equal(res.Before, []string{"ada", "cem", "dora"}) ||
		res.Conversation.Members[0] != (Member{"dora", RoleLead}) && res.Conversation.Members[0] != (Member{"cem", RoleLead}) {
		t.Fatalf("leave %+v %v", res, err)
	}
	if _, err := s.LeaveGroup(ctx, rg.ID, "ada"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("leave twice: %v", err)
	}
	d, _, _, _ := s.CreateDirect(ctx, "ada", "cem", t0, KnownOnly)
	if _, err := s.LeaveGroup(ctx, d.ID, "ada"); !errors.Is(err, ErrNotGroup) {
		t.Fatalf("leave a direct conversation: %v", err)
	}
	// The last member: the group goes.
	if _, err := s.LeaveGroup(ctx, g.ID, "ada"); err != nil {
		t.Fatal(err)
	}
	if res, err := s.LeaveGroup(ctx, g.ID, "bob"); err != nil || !res.Deleted {
		t.Fatalf("last member %+v %v", res, err)
	}

	// Unbinding keeps members and messages.
	if _, _, err := s.PostMessage(ctx, "cem", rg.ID, "Training fällt aus", 0, t0); err != nil {
		t.Fatal(err)
	}
	if _, changed, err := s.UnbindRole(ctx, rg.ID, "kassenwart"); err != nil || changed {
		t.Fatalf("unbind another role: %v %v", changed, err)
	}
	c, changed, err := s.UnbindRole(ctx, rg.ID, "trainer")
	if err != nil || !changed || c.Role != nil || len(c.Members) != 2 {
		t.Fatalf("unbind %+v %v %v", c, changed, err)
	}
	if msgs, err := s.Messages(ctx, "dora", rg.ID, Page{Limit: 10}); err != nil || len(msgs) != 1 {
		t.Fatalf("messages after unbinding %v %v", msgs, err)
	}
	if groups, err := s.RoleGroups(ctx); err != nil || len(groups) != 0 {
		t.Fatalf("role groups %v %v", groups, err)
	}
	// Now a normal group: hand changes work again.
	if _, _, err := s.AddMember(ctx, c.Members[0].Subject, rg.ID, "bob", t0, KnownOnly); err != nil {
		t.Fatalf("add after unbinding: %v", err)
	}
}
