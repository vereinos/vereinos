package store

import (
	"context"
	"fmt"
	"reflect"
	"testing"
	"time"
)

// Acceptance 8: the sum follows the unread rule of the list over the
// conversations the subject has not muted; own and deleted messages do
// not count; a subject without membership has 0.
func TestUnreadTotals(t *testing.T) {
	ctx := context.Background()
	s, _ := openTest(t)
	for _, sub := range []string{"ada", "bob", "eve"} {
		signIn(t, s, sub, t0)
	}
	d, _, _, err := s.CreateDirect(ctx, "ada", "bob", t0, KnownOnly)
	if err != nil {
		t.Fatal(err)
	}
	g, err := s.CreateGroup(ctx, "ada", "Vorstand", "", []string{"bob"}, t0, KnownOnly)
	if err != nil {
		t.Fatal(err)
	}
	post := func(author string, id int64, n int) (last int64) {
		t.Helper()
		for i := range n {
			m, _, err := s.PostMessage(ctx, author, id, fmt.Sprint("m", i), 0, t0.Add(time.Duration(i)*time.Second))
			if err != nil {
				t.Fatal(err)
			}
			last = m.ID
		}
		return last
	}
	totals := func(subjects ...string) map[string]int {
		t.Helper()
		out, err := s.UnreadTotals(ctx, subjects)
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	post("ada", d.ID, 2)
	last := post("ada", g.ID, 3)
	if got := totals("bob", "ada", "eve", "nobody"); !reflect.DeepEqual(got, map[string]int{"bob": 5, "ada": 0, "eve": 0, "nobody": 0}) {
		t.Fatalf("totals = %v", got)
	}
	// Muting the group leaves the direct conversation.
	if err := s.SetMuted(ctx, "bob", g.ID, true); err != nil {
		t.Fatal(err)
	}
	if got := totals("bob"); got["bob"] != 2 {
		t.Fatalf("after muting: %v", got)
	}
	if err := s.SetMuted(ctx, "bob", g.ID, false); err != nil {
		t.Fatal(err)
	}
	// A deleted message and bob's own answer do not count; reading moves
	// the sum down.
	if _, _, _, err := s.DeleteMessage(ctx, "ada", last, t0.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	post("bob", g.ID, 1)
	if got := totals("bob", "ada"); got["bob"] != 4 || got["ada"] != 1 {
		t.Fatalf("after delete and answer: %v", got)
	}
	if _, _, err := s.MarkRead(ctx, "bob", g.ID, last); err != nil {
		t.Fatal(err)
	}
	if got := totals("bob"); got["bob"] != 2 {
		t.Fatalf("after reading the group: %v", got)
	}
	// Without subjects: an empty map, no query.
	if got := totals(); len(got) != 0 {
		t.Fatalf("totals of nobody = %v", got)
	}
	// Subjects come in batches; every one asked for is in the answer.
	many := []string{}
	for i := range TotalsBatch*2 + 1 {
		many = append(many, fmt.Sprint("s", i))
	}
	many = append(many, "bob")
	got := totals(many...)
	if len(got) != len(many) || got["bob"] != 2 || got["s0"] != 0 {
		t.Fatalf("batched totals: %d subjects, bob %d", len(got), got["bob"])
	}
}

func TestUnreadTotalsCap(t *testing.T) {
	ctx := context.Background()
	s, _ := openTest(t)
	signIn(t, s, "ada", t0)
	signIn(t, s, "bob", t0)
	d, _, _, err := s.CreateDirect(ctx, "ada", "bob", t0, KnownOnly)
	if err != nil {
		t.Fatal(err)
	}
	for i := range 3 {
		if _, _, err := s.PostMessage(ctx, "ada", d.ID, "m", 0, t0.Add(time.Duration(i)*time.Second)); err != nil {
			t.Fatal(err)
		}
	}
	// The cap is applied in the query: with a lower cap the sum stops there.
	var n int
	if err := s.r.QueryRowContext(ctx, `SELECT MIN(?1, SUM((SELECT COUNT(*) FROM messages u WHERE u.conversation_id = me.conversation_id
			AND u.id > me.last_read_message_id AND u.deleted_at IS NULL AND u.author_subject IS NOT me.subject)))
		FROM members me WHERE me.muted = 0 AND me.subject = 'bob'`, 2).Scan(&n); err != nil || n != 2 {
		t.Fatalf("capped sum = %d, %v", n, err)
	}
	if MaxUnreadTotal != 1_000_000 {
		t.Fatalf("MaxUnreadTotal = %d", MaxUnreadTotal)
	}
}

func TestAccountSubjects(t *testing.T) {
	ctx := context.Background()
	s, _ := openTest(t)
	if got, err := s.AccountSubjects(ctx); err != nil || len(got) != 0 || got == nil {
		t.Fatalf("empty: %v, %v", got, err)
	}
	for _, sub := range []string{"bob", "ada"} {
		signIn(t, s, sub, t0)
	}
	if got, err := s.AccountSubjects(ctx); err != nil || !reflect.DeepEqual(got, []string{"ada", "bob"}) {
		t.Fatalf("subjects = %v, %v", got, err)
	}
}
