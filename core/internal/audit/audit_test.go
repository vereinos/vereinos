package audit

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	"codeberg.org/oerm/vereinos/core/internal/store"
	"codeberg.org/oerm/vereinos/core/internal/store/storetest"
)

const day = 24 * time.Hour

// testClock is the package clock in tests. It starts at the real current
// time (whole seconds) because the delete trigger compares with SQLite's
// own 'now'.
type testClock struct{ t time.Time }

func (c *testClock) now() time.Time { return c.t }

func newTestLog(t *testing.T, retention time.Duration) (*Log, *store.Store, *testClock) {
	t.Helper()
	s := storetest.New(t)
	l, err := New(s, Options{Retention: retention})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	// A non-UTC zone proves that the package stores and returns UTC.
	c := &testClock{t: time.Now().Truncate(time.Second).In(time.FixedZone("CEST", 2*60*60))}
	l.now = c.now
	return l, s, c
}

func entry(actor, action, targetType, targetID string) Entry {
	return Entry{
		Actor:  Actor{Type: ActorUser, ID: actor},
		Action: action,
		Target: Target{Type: targetType, ID: targetID},
	}
}

func mustAppend(t *testing.T, l *Log, e Entry) int64 {
	t.Helper()
	seq, err := l.Append(context.Background(), e)
	if err != nil {
		t.Fatalf("Append(%+v): %v", e, err)
	}
	return seq
}

func countEntries(t *testing.T, s *store.Store) int {
	t.Helper()
	var n int
	if err := s.DB().QueryRow(`SELECT COUNT(*) FROM audit_log`).Scan(&n); err != nil {
		t.Fatalf("count: %v", err)
	}
	return n
}

func seqs(recs []Record) []int64 {
	out := make([]int64, 0, len(recs))
	for _, r := range recs {
		out = append(out, r.Seq)
	}
	return out
}

func TestNewRetention(t *testing.T) {
	cases := []struct {
		name      string
		retention time.Duration
		ok        bool
	}{
		{"zero means default", 0, true},
		{"minimum", MinRetention, true},
		{"maximum", MaxRetention, true},
		{"30 days", 30 * day, false},
		{"4 years", 4 * 365 * day, false},
		{"negative", -day, false},
	}
	s := storetest.New(t)
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			l, err := New(s, Options{Retention: tc.retention})
			if (err == nil) != tc.ok {
				t.Fatalf("New(%s) error = %v, want ok=%v", tc.retention, err, tc.ok)
			}
			if tc.retention == 0 && l.retention != DefaultRetention {
				t.Fatalf("retention = %s, want %s", l.retention, DefaultRetention)
			}
		})
	}
	if _, err := New(nil, Options{}); err == nil {
		t.Fatal("New(nil) succeeded")
	}
}

func TestAppendAndList(t *testing.T) {
	l, _, c := newTestLog(t, 0)
	ctx := context.Background()

	want := []Entry{
		entry("u1", "member.create", "member", "m1"),
		{Actor: Actor{Type: ActorModule, ID: "imkerei"}, Action: "module.install"},
		{
			Actor:   Actor{Type: ActorSystem, ID: "backup"},
			Action:  "backup.run",
			Details: map[string]string{"count": "3", "fields": "email,phone"},
		},
	}
	var times []time.Time
	var prev int64
	for _, e := range want {
		seq := mustAppend(t, l, e)
		if seq <= prev {
			t.Fatalf("seq %d not greater than %d", seq, prev)
		}
		prev = seq
		times = append(times, c.t)
		c.t = c.t.Add(time.Minute)
	}

	got, err := l.List(ctx, Filter{})
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(got) != len(want) {
		t.Fatalf("List returned %d records, want %d", len(got), len(want))
	}
	for i, r := range got {
		j := len(want) - 1 - i // newest first
		if !reflect.DeepEqual(r.Entry, want[j]) {
			t.Errorf("record %d = %+v, want %+v", i, r.Entry, want[j])
		}
		if r.At.Location() != time.UTC || !r.At.Equal(times[j]) {
			t.Errorf("record %d At = %v, want %v in UTC", i, r.At, times[j])
		}
		if i > 0 && r.Seq >= got[i-1].Seq {
			t.Errorf("records not newest first: %v", seqs(got))
		}
	}
}

func TestAppendInvalid(t *testing.T) {
	manyKeys := map[string]string{}
	for i := range 17 {
		manyKeys[fmt.Sprintf("k%d", i)] = "1"
	}
	bigDetails := map[string]string{}
	for i := range 10 {
		bigDetails[fmt.Sprintf("k%d", i)] = strings.Repeat("x", 120)
	}
	valid := entry("u1", "member.create", "member", "m1")
	with := func(f func(*Entry)) Entry {
		e := valid
		f(&e)
		return e
	}

	cases := []struct {
		name string
		e    Entry
	}{
		{"wrong actor type", with(func(e *Entry) { e.Actor.Type = "admin" })},
		{"empty actor type", with(func(e *Entry) { e.Actor.Type = "" })},
		{"empty actor id", with(func(e *Entry) { e.Actor.ID = "" })},
		{"actor id too long", with(func(e *Entry) { e.Actor.ID = strings.Repeat("a", 65) })},
		{"actor id invalid UTF-8", with(func(e *Entry) { e.Actor.ID = "\xff" })},
		{"action with capitals", with(func(e *Entry) { e.Action = "Member.Create" })},
		{"action without dot", with(func(e *Entry) { e.Action = "create" })},
		{"action with trailing dot", with(func(e *Entry) { e.Action = "member." })},
		{"action too long", with(func(e *Entry) { e.Action = "member." + strings.Repeat("a", 58) })},
		{"target type only", with(func(e *Entry) { e.Target = Target{Type: "member"} })},
		{"target id only", with(func(e *Entry) { e.Target = Target{ID: "m1"} })},
		{"target id too long", with(func(e *Entry) { e.Target.ID = strings.Repeat("a", 65) })},
		{"17 detail keys", with(func(e *Entry) { e.Details = manyKeys })},
		{"detail value 129 characters", with(func(e *Entry) { e.Details = map[string]string{"k": strings.Repeat("ä", 129)} })},
		{"detail value invalid UTF-8", with(func(e *Entry) { e.Details = map[string]string{"k": "\xff"} })},
		{"detail key with capitals", with(func(e *Entry) { e.Details = map[string]string{"Name": "1"} })},
		{"detail key too long", with(func(e *Entry) { e.Details = map[string]string{"k" + strings.Repeat("a", 32): "1"} })},
		{"details over 1 KiB", with(func(e *Entry) { e.Details = bigDetails })},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			l, s, _ := newTestLog(t, 0)
			_, err := l.Append(context.Background(), tc.e)
			if !errors.Is(err, ErrInvalidEntry) {
				t.Fatalf("Append error = %v, want ErrInvalidEntry", err)
			}
			err = s.Tx(context.Background(), func(tx *sql.Tx) error {
				_, err := l.AppendTx(context.Background(), tx, tc.e)
				return err
			})
			if !errors.Is(err, ErrInvalidEntry) {
				t.Fatalf("AppendTx error = %v, want ErrInvalidEntry", err)
			}
			if n := countEntries(t, s); n != 0 {
				t.Fatalf("%d entries written, want 0", n)
			}
		})
	}
}

func TestAppendLimitsInclusive(t *testing.T) {
	sixteen := map[string]string{}
	for i := range 16 {
		sixteen[fmt.Sprintf("k%d", i)] = "1"
	}
	cases := []struct {
		name string
		e    Entry
	}{
		{"16 detail keys", Entry{Actor: Actor{ActorUser, "u1"}, Action: "a.b", Details: sixteen}},
		{"value 128 characters", Entry{Actor: Actor{ActorUser, "u1"}, Action: "a.b", Details: map[string]string{"k": strings.Repeat("ä", 128)}}},
		{"key 32 characters", Entry{Actor: Actor{ActorUser, "u1"}, Action: "a.b", Details: map[string]string{"k" + strings.Repeat("a", 31): "1"}}},
		{"ids 64 characters", Entry{Actor: Actor{ActorUser, strings.Repeat("a", 64)}, Action: "a.b", Target: Target{strings.Repeat("t", 64), strings.Repeat("i", 64)}}},
		{"action 64 characters", Entry{Actor: Actor{ActorUser, "u1"}, Action: "member." + strings.Repeat("a", 57)}},
		{"action with three parts", Entry{Actor: Actor{ActorModule, "imkerei"}, Action: "imkerei.volk_2.update"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			l, _, _ := newTestLog(t, 0)
			mustAppend(t, l, tc.e)
		})
	}
}

func TestAppendTx(t *testing.T) {
	cases := []struct {
		name    string
		failTx  bool
		wantRow int
	}{
		{"commit keeps entry", false, 1},
		{"rollback drops entry", true, 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			l, s, _ := newTestLog(t, 0)
			ctx := context.Background()
			errChange := errors.New("change failed")
			err := s.Tx(ctx, func(tx *sql.Tx) error {
				if _, err := l.AppendTx(ctx, tx, entry("u1", "member.update", "member", "m1")); err != nil {
					return err
				}
				if tc.failTx {
					return errChange
				}
				return nil
			})
			if tc.failTx != errors.Is(err, errChange) {
				t.Fatalf("Tx error = %v", err)
			}
			if n := countEntries(t, s); n != tc.wantRow {
				t.Fatalf("%d entries, want %d", n, tc.wantRow)
			}
		})
	}
	l, _, _ := newTestLog(t, 0)
	if _, err := l.AppendTx(context.Background(), nil, entry("u1", "a.b", "", "")); err == nil {
		t.Fatal("AppendTx(nil tx) succeeded")
	}
}

func TestTriggers(t *testing.T) {
	cases := []struct {
		name    string
		age     time.Duration
		stmt    string
		wantErr bool
	}{
		{"update", 0, `UPDATE audit_log SET action = 'x' WHERE seq = ?`, true},
		{"update old entry", 100 * day, `UPDATE audit_log SET action = 'x' WHERE seq = ?`, true},
		{"delete 10 days old", 10 * day, `DELETE FROM audit_log WHERE seq = ?`, true},
		{"delete 89 days old", 89 * day, `DELETE FROM audit_log WHERE seq = ?`, true},
		{"delete 100 days old", 100 * day, `DELETE FROM audit_log WHERE seq = ?`, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			l, s, c := newTestLog(t, 0)
			c.t = c.t.Add(-tc.age)
			seq := mustAppend(t, l, entry("u1", "member.create", "member", "m1"))
			_, err := s.DB().Exec(tc.stmt, seq)
			if (err != nil) != tc.wantErr {
				t.Fatalf("Exec error = %v, wantErr %v", err, tc.wantErr)
			}
			want := 1
			if !tc.wantErr && strings.HasPrefix(tc.stmt, "DELETE") {
				want = 0
			}
			if n := countEntries(t, s); n != want {
				t.Fatalf("%d entries, want %d", n, want)
			}
		})
	}
}

func TestListFilters(t *testing.T) {
	l, _, c := newTestLog(t, 0)
	base := c.t
	// seq 1..6, one minute apart, starting at base.
	for _, e := range []Entry{
		entry("u1", "member.create", "member", "m1"),
		entry("u1", "member.update", "member", "m2"),
		entry("u2", "member.update", "member", "m1"),
		entry("u2", "role.grant", "role", "m1"),
		entry("u3", "export.run", "", ""),
		entry("u1", "member.update", "member", "m1"),
	} {
		mustAppend(t, l, e)
		c.t = c.t.Add(time.Minute)
	}
	at := func(i int) time.Time { return base.Add(time.Duration(i-1) * time.Minute) } // time of seq i

	cases := []struct {
		name string
		f    Filter
		want []int64
	}{
		{"none", Filter{}, []int64{6, 5, 4, 3, 2, 1}},
		{"actor", Filter{ActorID: "u1"}, []int64{6, 2, 1}},
		{"target", Filter{TargetType: "member", TargetID: "m1"}, []int64{6, 3, 1}},
		{"target id only", Filter{TargetID: "m1"}, []int64{6, 4, 3, 1}},
		{"action", Filter{Action: "member.update"}, []int64{6, 3, 2}},
		{"actor and action", Filter{ActorID: "u1", Action: "member.update"}, []int64{6, 2}},
		{"since inclusive", Filter{Since: at(4)}, []int64{6, 5, 4}},
		{"since rounds up fractions", Filter{Since: at(4).Add(-500 * time.Millisecond)}, []int64{6, 5, 4}},
		{"since fraction excludes earlier second", Filter{Since: at(4).Add(500 * time.Millisecond)}, []int64{6, 5}},
		{"until exclusive", Filter{Until: at(3)}, []int64{2, 1}},
		{"since and until", Filter{Since: at(2), Until: at(5)}, []int64{4, 3, 2}},
		{"since in other zone", Filter{Since: at(5).UTC()}, []int64{6, 5}},
		{"before seq", Filter{BeforeSeq: 4}, []int64{3, 2, 1}},
		{"before seq and limit", Filter{BeforeSeq: 6, Limit: 2}, []int64{5, 4}},
		{"limit", Filter{Limit: 3}, []int64{6, 5, 4}},
		{"no match", Filter{ActorID: "nobody"}, []int64{}},
		{"value with SQL is a parameter", Filter{ActorID: "u1' OR '1'='1"}, []int64{}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := l.List(context.Background(), tc.f)
			if err != nil {
				t.Fatalf("List: %v", err)
			}
			if s := seqs(got); !reflect.DeepEqual(s, tc.want) {
				t.Fatalf("List(%+v) = %v, want %v", tc.f, s, tc.want)
			}
		})
	}
}

func TestListLimitDefaultsAndCap(t *testing.T) {
	l, s, _ := newTestLog(t, 0)
	ctx := context.Background()
	const total = MaxLimit + 5
	err := s.Tx(ctx, func(tx *sql.Tx) error {
		for range total {
			if _, err := l.AppendTx(ctx, tx, entry("u1", "member.update", "member", "m1")); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		t.Fatalf("fill: %v", err)
	}
	cases := []struct {
		limit int
		want  int
	}{
		{0, DefaultLimit},
		{-1, DefaultLimit},
		{7, 7},
		{MaxLimit, MaxLimit},
		{MaxLimit + 1, MaxLimit},
		{1 << 30, MaxLimit},
	}
	for _, tc := range cases {
		t.Run(fmt.Sprint(tc.limit), func(t *testing.T) {
			got, err := l.List(ctx, Filter{Limit: tc.limit})
			if err != nil {
				t.Fatalf("List: %v", err)
			}
			if len(got) != tc.want {
				t.Fatalf("List(Limit %d) returned %d, want %d", tc.limit, len(got), tc.want)
			}
			if got[0].Seq != total {
				t.Fatalf("first seq = %d, want newest %d", got[0].Seq, total)
			}
			bySubject, err := l.ListBySubject(ctx, "m1", tc.limit)
			if err != nil {
				t.Fatalf("ListBySubject: %v", err)
			}
			if len(bySubject) != tc.want {
				t.Fatalf("ListBySubject(limit %d) returned %d, want %d", tc.limit, len(bySubject), tc.want)
			}
		})
	}
}

func TestListBySubject(t *testing.T) {
	l, _, _ := newTestLog(t, 0)
	for _, e := range []Entry{
		entry("m1", "member.login", "", ""),           // 1: m1 acts
		entry("u1", "member.update", "member", "m1"),  // 2: m1 is target
		entry("u1", "member.update", "member", "m10"), // 3: other id with same prefix
		entry("m2", "member.login", "", ""),           // 4
		{Actor: Actor{ActorUser, "u1"}, Action: "export.run", Details: map[string]string{"member_id": "m1"}}, // 5: details are not searched
		entry("m1", "role.grant", "role", "m1"), // 6: actor and target
	} {
		mustAppend(t, l, e)
	}
	cases := []struct {
		id    string
		limit int
		want  []int64
	}{
		{"m1", 0, []int64{6, 2, 1}},
		{"m1", 2, []int64{6, 2}},
		{"m2", 0, []int64{4}},
		{"nobody", 0, []int64{}},
	}
	for _, tc := range cases {
		t.Run(fmt.Sprintf("%s/%d", tc.id, tc.limit), func(t *testing.T) {
			got, err := l.ListBySubject(context.Background(), tc.id, tc.limit)
			if err != nil {
				t.Fatalf("ListBySubject: %v", err)
			}
			if s := seqs(got); !reflect.DeepEqual(s, tc.want) {
				t.Fatalf("ListBySubject(%q) = %v, want %v", tc.id, s, tc.want)
			}
		})
	}
	if _, err := l.ListBySubject(context.Background(), "", 0); err == nil {
		t.Fatal("ListBySubject with empty id succeeded")
	}
}

func TestPurge(t *testing.T) {
	l, s, c := newTestLog(t, MinRetention)
	ctx := context.Background()
	now := c.t
	ages := []struct {
		age  time.Duration
		kept bool
	}{
		{10 * day, true},
		{100 * day, false},
		{89 * day, true},
		{MinRetention - time.Second, true},
		{MinRetention + time.Second, false},
		{400 * day, false}, // highest seq before purge, deleted
	}
	var maxSeq int64
	var wantKept []int64
	for _, a := range ages {
		c.t = now.Add(-a.age)
		seq := mustAppend(t, l, entry("u1", "member.update", "member", "m1"))
		maxSeq = max(maxSeq, seq)
		if a.kept {
			wantKept = append(wantKept, seq)
		}
	}
	c.t = now

	n, err := l.Purge(ctx)
	if err != nil {
		t.Fatalf("Purge: %v", err)
	}
	if n != 3 {
		t.Fatalf("Purge deleted %d, want 3", n)
	}
	recs, err := l.List(ctx, Filter{})
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	purge := recs[0]
	wantPurge := Entry{Actor: Actor{ActorSystem, "audit"}, Action: "audit.purge", Details: map[string]string{"count": "3"}}
	if !reflect.DeepEqual(purge.Entry, wantPurge) || !purge.At.Equal(now) {
		t.Fatalf("newest record = %+v at %v, want %+v at %v", purge.Entry, purge.At, wantPurge, now)
	}
	if purge.Seq <= maxSeq {
		t.Fatalf("purge entry seq %d reuses a number up to %d", purge.Seq, maxSeq)
	}
	var kept []int64
	for _, r := range recs[1:] {
		kept = append([]int64{r.Seq}, kept...)
	}
	if !reflect.DeepEqual(kept, wantKept) {
		t.Fatalf("kept %v, want %v", kept, wantKept)
	}

	n, err = l.Purge(ctx)
	if err != nil || n != 0 {
		t.Fatalf("second Purge = %d, %v; want 0, nil", n, err)
	}
	if got := countEntries(t, s); got != len(wantKept)+2 {
		t.Fatalf("%d entries after second purge, want %d", got, len(wantKept)+2)
	}
	if seq := mustAppend(t, l, entry("u1", "member.update", "member", "m1")); seq <= purge.Seq+1 {
		t.Fatalf("seq after purges = %d, want > %d", seq, purge.Seq+1)
	}
}

func TestPurgeDefaultRetentionKeepsYoungerThanAYear(t *testing.T) {
	l, _, c := newTestLog(t, 0)
	now := c.t
	c.t = now.Add(-200 * day)
	mustAppend(t, l, entry("u1", "member.update", "member", "m1"))
	c.t = now.Add(-366 * day)
	mustAppend(t, l, entry("u1", "member.update", "member", "m1"))
	c.t = now
	n, err := l.Purge(context.Background())
	if err != nil || n != 1 {
		t.Fatalf("Purge = %d, %v; want 1, nil", n, err)
	}
}
