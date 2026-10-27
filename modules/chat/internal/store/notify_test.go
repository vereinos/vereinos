package store

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"
)

func TestSetMuted(t *testing.T) {
	ctx := context.Background()
	s, _ := openTest(t)
	for _, sub := range []string{"ada", "bob", "eve"} {
		signIn(t, s, sub, t0)
	}
	g, err := s.CreateGroup(ctx, "ada", "Vorstand", "", []string{"bob"}, t0, KnownOnly)
	if err != nil {
		t.Fatal(err)
	}
	muted := func(sub string) bool {
		t.Helper()
		list, err := s.Conversations(ctx, sub)
		if err != nil || len(list) != 1 {
			t.Fatalf("conversations of %s: %+v %v", sub, list, err)
		}
		return list[0].Muted
	}
	if muted("bob") {
		t.Fatal("muted from the start")
	}
	for _, want := range []bool{true, true, false} {
		if err := s.SetMuted(ctx, "bob", g.ID, want); err != nil {
			t.Fatal(err)
		}
		if muted("bob") != want || muted("ada") {
			t.Fatalf("muted bob %v, ada %v; want bob %v", muted("bob"), muted("ada"), want)
		}
	}
	for _, tc := range []struct {
		sub string
		id  int64
	}{{"eve", g.ID}, {"bob", g.ID + 1}} {
		if err := s.SetMuted(ctx, tc.sub, tc.id, true); !errors.Is(err, ErrNotFound) {
			t.Fatalf("%s in %d: %v", tc.sub, tc.id, err)
		}
	}
}

func TestClaimNotices(t *testing.T) {
	ctx := context.Background()
	s, _ := openTest(t)
	for _, sub := range []string{"ada", "bob", "cem", "dan"} {
		signIn(t, s, sub, t0)
	}
	g, err := s.CreateGroup(ctx, "ada", "Vorstand", "", []string{"bob", "cem", "dan"}, t0, KnownOnly)
	if err != nil {
		t.Fatal(err)
	}
	d, _, _, err := s.CreateDirect(ctx, "ada", "bob", t0, KnownOnly)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.SetMuted(ctx, "dan", g.ID, true); err != nil {
		t.Fatal(err)
	}
	notified := func(sub string, id int64) *time.Time {
		t.Helper()
		ex, err := s.Export(ctx, sub)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range ex.Memberships {
			if m.ConversationID == id {
				return m.NotifiedAt
			}
		}
		t.Fatalf("%s is no member of %d", sub, id)
		return nil
	}
	everyone := []string{"bob", "cem", "dan", "eve"} // eve is no member

	tests := []struct {
		name       string
		id         int64
		candidates []string
		at         time.Duration
		want       []string
	}{
		{"first time, muted and strangers left out", g.ID, everyone, 0, []string{"bob", "cem"}},
		{"9:59 later nobody", g.ID, everyone, 9*time.Minute + 59*time.Second, nil},
		{"only candidates", g.ID, []string{"cem"}, 10 * time.Minute, []string{"cem"}},
		{"10:00 after the first", g.ID, everyone, 10 * time.Minute, []string{"bob"}},
		{"no candidates", g.ID, nil, time.Hour, nil},
		{"direct conversation on its own", d.ID, []string{"bob"}, 0, []string{"bob"}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			n, err := s.ClaimNotices(ctx, tc.id, tc.candidates, t0.Add(tc.at), 10*time.Minute)
			if err != nil {
				t.Fatal(err)
			}
			slices.Sort(n.Subjects)
			if !slices.Equal(n.Subjects, tc.want) {
				t.Fatalf("subjects %v, want %v", n.Subjects, tc.want)
			}
			wantKind, wantName := KindGroup, "Vorstand"
			if tc.id == d.ID {
				wantKind, wantName = KindDirect, ""
			}
			if n.Kind != wantKind || n.Name != wantName {
				t.Fatalf("kind %q name %q", n.Kind, n.Name)
			}
		})
	}
	if at := notified("bob", g.ID); at == nil || !at.Equal(t0.Add(10*time.Minute)) {
		t.Fatalf("bob notified at %v", at)
	}
	if at := notified("dan", g.ID); at != nil {
		t.Fatalf("muted dan notified at %v", at)
	}
	if _, err := s.ClaimNotices(ctx, d.ID+100, []string{"bob"}, t0, 10*time.Minute); !errors.Is(err, ErrNotFound) {
		t.Fatalf("unknown conversation: %v", err)
	}
}
