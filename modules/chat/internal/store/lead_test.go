package store

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"
)

// leads returns the subjects with role lead in c.
func leads(c Conversation) []string {
	var out []string
	for _, m := range c.Members {
		if m.Role == RoleLead {
			out = append(out, m.Subject)
		}
	}
	return out
}

// TestTransferLead: the lead hands over to a member, in normal and role
// groups; every refusal leaves the roles as they were.
func TestTransferLead(t *testing.T) {
	ctx := context.Background()
	s, _ := openTest(t)
	for _, sub := range []string{"ada", "bob", "cid", "eve"} {
		signIn(t, s, sub, t0)
	}
	g, err := s.CreateGroup(ctx, "ada", "Vorstand", "", []string{"bob", "cid"}, t0, KnownOnly)
	if err != nil {
		t.Fatal(err)
	}
	d, _, _, err := s.CreateDirect(ctx, "ada", "bob", t0, KnownOnly)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, actor string
		id          int64
		to          string
		want        error
	}{
		{"not the lead", "bob", g.ID, "cid", ErrForbidden},
		{"not a member", "ada", g.ID, "eve", ErrNotMember},
		{"unknown subject", "ada", g.ID, "nobody", ErrNotMember},
		{"self", "ada", g.ID, "ada", ErrSelf},
		{"direct", "ada", d.ID, "bob", ErrNotGroup},
		{"unknown conversation", "ada", g.ID + 100, "bob", ErrNotFound},
		{"stranger", "eve", g.ID, "bob", ErrNotFound},
	} {
		if _, err := s.TransferLead(ctx, tc.actor, tc.id, tc.to); !errors.Is(err, tc.want) {
			t.Fatalf("%s: %v, want %v", tc.name, err, tc.want)
		}
		c, err := loadConversation(ctx, s.r, g.ID)
		if err != nil || !slices.Equal(leads(c), []string{"ada"}) {
			t.Fatalf("%s changed the lead: %v %v", tc.name, leads(c), err)
		}
	}

	c, err := s.TransferLead(ctx, "ada", g.ID, "bob")
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(leads(c), []string{"bob"}) || len(c.Members) != 3 || c.Members[0] != (Member{"ada", RoleMember}) {
		t.Fatalf("after transfer: %+v", c.Members)
	}
	if _, err := s.TransferLead(ctx, "ada", g.ID, "cid"); !errors.Is(err, ErrForbidden) {
		t.Fatalf("former lead: %v", err)
	}

	r, err := s.CreateRoleGroup(ctx, "ada", "Trainer", "", "trainer", []string{"ada", "bob"}, t0)
	if err != nil {
		t.Fatal(err)
	}
	if c, err = s.TransferLead(ctx, "ada", r.ID, "bob"); err != nil || !slices.Equal(leads(c), []string{"bob"}) {
		t.Fatalf("role group: %+v %v", c.Members, err)
	}
}

// TestSessionSubjects: only valid sessions count, each subject once;
// DeleteSessions ends all of one subject.
func TestSessionSubjects(t *testing.T) {
	ctx := context.Background()
	s, _ := openTest(t)
	for _, tc := range []struct {
		sub, token string
		expires    time.Time
	}{
		{"bob", "b1", t0.Add(time.Hour)}, {"ada", "a1", t0.Add(time.Hour)}, {"ada", "a2", t0.Add(2 * time.Hour)},
		{"old", "o1", t0},
	} {
		if err := s.SignIn(ctx, tc.sub, HashToken(tc.token), t0.Add(-time.Hour), tc.expires); err != nil {
			t.Fatal(err)
		}
	}
	got, err := s.SessionSubjects(ctx, t0)
	if err != nil || !slices.Equal(got, []string{"ada", "bob"}) {
		t.Fatalf("subjects %v %v", got, err)
	}
	if n, err := s.DeleteSessions(ctx, "ada"); err != nil || n != 2 {
		t.Fatalf("deleted %d %v", n, err)
	}
	if _, err := s.SessionSubject(ctx, HashToken("a2"), t0); !errors.Is(err, ErrNotFound) {
		t.Fatalf("session of ada: %v", err)
	}
	if sub, err := s.SessionSubject(ctx, HashToken("b1"), t0); err != nil || sub != "bob" {
		t.Fatalf("session of bob: %q %v", sub, err)
	}
	if n, err := s.DeleteSessions(ctx, "nobody"); err != nil || n != 0 {
		t.Fatalf("unknown: %d %v", n, err)
	}
}
