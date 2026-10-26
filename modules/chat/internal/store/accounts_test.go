package store

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestDeleteSession(t *testing.T) {
	ctx := context.Background()
	s, _ := openTest(t)
	if err := s.SignIn(ctx, "a", HashToken("one"), t0, t0.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if err := s.SignIn(ctx, "a", HashToken("two"), t0, t0.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteSession(ctx, HashToken("one")); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SessionSubject(ctx, HashToken("one"), t0); !errors.Is(err, ErrNotFound) {
		t.Fatalf("deleted session: %v", err)
	}
	// Only that session ends; the other browser stays signed in.
	if sub, err := s.SessionSubject(ctx, HashToken("two"), t0); err != nil || sub != "a" {
		t.Fatalf("other session: %q %v", sub, err)
	}
	if err := s.DeleteSession(ctx, HashToken("unknown")); err != nil {
		t.Fatalf("unknown session: %v", err)
	}
}

// TestAccountsMode checks both rules for adding someone without account
// row: refused (part 1, no directory) or created (checked in the
// directory), for direct conversations, groups and new members.
func TestAccountsMode(t *testing.T) {
	ctx := context.Background()
	s, _ := openTest(t)
	signIn(t, s, "lead", t0)
	accounts := func() int {
		var n int
		if err := s.r.QueryRowContext(ctx, `SELECT COUNT(*) FROM accounts`).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}

	if _, _, _, err := s.CreateDirect(ctx, "lead", "new-1", t0, KnownOnly); !errors.Is(err, ErrUnknownSubject) {
		t.Fatalf("direct, known only: %v", err)
	}
	if _, err := s.CreateGroup(ctx, "lead", "g", "", []string{"new-1"}, t0, KnownOnly); !errors.Is(err, ErrUnknownSubject) {
		t.Fatalf("group, known only: %v", err)
	}
	if n := accounts(); n != 1 {
		t.Fatalf("%d accounts after refusals", n)
	}

	d, created, _, err := s.CreateDirect(ctx, "lead", "new-1", t0, CreateMissing)
	if err != nil || !created || len(d.Members) != 2 {
		t.Fatalf("direct, create: %+v %v %v", d, created, err)
	}
	g, err := s.CreateGroup(ctx, "lead", "g", "", []string{"new-2", "new-1"}, t0, CreateMissing)
	if err != nil || len(g.Members) != 3 {
		t.Fatalf("group, create: %+v %v", g, err)
	}
	if _, _, err := s.AddMember(ctx, "lead", g.ID, "new-3", t0, KnownOnly); !errors.Is(err, ErrUnknownSubject) {
		t.Fatalf("member, known only: %v", err)
	}
	if _, added, err := s.AddMember(ctx, "lead", g.ID, "new-3", t0, CreateMissing); err != nil || !added {
		t.Fatalf("member, create: %v %v", added, err)
	}
	if n := accounts(); n != 4 {
		t.Fatalf("%d accounts, want 4", n)
	}
	var first, last string
	if err := s.r.QueryRowContext(ctx, `SELECT first_seen, last_seen FROM accounts WHERE subject = 'new-3'`).Scan(&first, &last); err != nil {
		t.Fatal(err)
	}
	if first != FormatTime(t0) || last != first {
		t.Fatalf("new account seen %s / %s", first, last)
	}
	// An existing row keeps its times.
	if _, _, _, err := s.CreateDirect(ctx, "new-1", "lead", t0.Add(time.Hour), CreateMissing); err != nil {
		t.Fatal(err)
	}
	if err := s.r.QueryRowContext(ctx, `SELECT last_seen FROM accounts WHERE subject = 'lead'`).Scan(&last); err != nil || last != FormatTime(t0) {
		t.Fatalf("lead last seen %s %v", last, err)
	}
}

// TestEraseCheckpointFails: the commit happened, so the erasure comes back
// with the error and the caller can still tell the others.
func TestEraseCheckpointFails(t *testing.T) {
	ctx := context.Background()
	s, _ := openTest(t)
	signIn(t, s, "a", t0)
	signIn(t, s, "b", t0)
	g, err := s.CreateGroup(ctx, "a", "g", "", []string{"b"}, t0, KnownOnly)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.PostMessage(ctx, "a", g.ID, "text", 0, t0); err != nil {
		t.Fatal(err)
	}
	s.checkpointErr = errors.New("disk full")
	er, err := s.Erase(ctx, "a", t0)
	if err == nil || len(er.Messages) != 1 || len(er.Updated) != 1 || len(er.Recipients[g.ID]) != 1 {
		t.Fatalf("erasure %+v, %v", er, err)
	}
	if ok, err := accountExists(ctx, s.r, "a"); err != nil || ok {
		t.Fatalf("account after erase: %v %v", ok, err)
	}
}
