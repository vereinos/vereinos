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

// TestAuditLogMigration pins the table to migration 3, after 0002_members.
// The store refuses gaps, so versions 1..3 are present.
func TestAuditLogMigration(t *testing.T) {
	ctx := context.Background()
	s := storetest.New(t)
	// Later migrations may follow, so only a lower bound here.
	if v, err := s.SchemaVersion(ctx); err != nil || v < 3 {
		t.Fatalf("SchemaVersion = %d, %v; want >= 3", v, err)
	}
	var name string
	if err := s.DB().QueryRowContext(ctx, `SELECT name FROM schema_migrations WHERE version = 3`).Scan(&name); err != nil || name != "audit_log" {
		t.Fatalf("migration 3 = %q, %v; want audit_log", name, err)
	}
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
	const (
		appendOnly = "audit_log is append-only"
		tooYoung   = "younger than 90 days cannot be deleted"
		badSeq     = "CHECK constraint failed: seq > 0"
		// A backdated row at the entry's seq, as an attacker would write it.
		cols    = `(seq, at, actor_type, actor_id, action) VALUES (?, '2020-01-01T00:00:00Z', 'system', 'x', 'noop.noop')`
		replace = `INSERT OR REPLACE INTO audit_log ` + cols
	)
	// insert writes a row with the given seq expression; ? is the entry's seq.
	insert := func(seq string) string {
		return `INSERT INTO audit_log ` + strings.Replace(cols, "?", seq, 1)
	}
	cases := []struct {
		name     string
		age      time.Duration
		stmt     string // ? is the entry's seq
		wantErr  string // empty: statement succeeds
		wantRows int
	}{
		{"update", 0, `UPDATE audit_log SET action = 'x' WHERE seq = ?`, appendOnly, 1},
		{"update old entry", 100 * day, `UPDATE audit_log SET action = 'x' WHERE seq = ?`, appendOnly, 1},
		{"update seq", 0, `UPDATE audit_log SET seq = seq + 100 WHERE seq = ?`, appendOnly, 1},
		{"update or replace", 0, `UPDATE OR REPLACE audit_log SET at = '2020-01-01T00:00:00Z' WHERE seq = ?`, appendOnly, 1},
		{"delete 10 days old", 10 * day, `DELETE FROM audit_log WHERE seq = ?`, tooYoung, 1},
		{"delete 89 days old", 89 * day, `DELETE FROM audit_log WHERE seq = ?`, tooYoung, 1},
		{"delete 100 days old", 100 * day, `DELETE FROM audit_log WHERE seq = ?`, "", 0},
		{"delete all", 10 * day, `DELETE FROM audit_log`, tooYoung, 1},
		{"insert or replace", 0, replace, appendOnly, 1},
		{"insert or replace old entry", 100 * day, replace, appendOnly, 1},
		{"replace", 0, `REPLACE INTO audit_log ` + cols, appendOnly, 1},
		{"insert with existing seq", 0, `INSERT INTO audit_log ` + cols, appendOnly, 1},
		{"insert or ignore", 0, `INSERT OR IGNORE INTO audit_log ` + cols, appendOnly, 1},
		{"upsert do update", 0, `INSERT INTO audit_log ` + cols + ` ON CONFLICT (seq) DO UPDATE SET at = excluded.at`, appendOnly, 1},
		{"upsert do nothing", 0, `INSERT INTO audit_log ` + cols + ` ON CONFLICT DO NOTHING`, appendOnly, 1},
		{"insert with existing seq as text", 0, insert("CAST(? AS TEXT)"), appendOnly, 1},
		{"insert with existing seq as real", 0, insert("? + 0.0"), appendOnly, 1},
		{"insert with seq -1", 0, insert("-1"), badSeq, 1},
		{"insert with seq 0", 0, insert("0"), badSeq, 1},
		{"insert skipping a seq", 0, insert("? + 2"), appendOnly, 1},
		{"insert with max seq", 0, insert("9223372036854775807"), appendOnly, 1},
		{"insert or replace with max seq", 0, strings.Replace(replace, "?", "9223372036854775807", 1), appendOnly, 1},
		{"insert with next seq", 0, insert("? + 1"), "", 2},
		{"insert with null seq", 0, insert("NULL"), "", 2},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			l, s, c := newTestLog(t, 0)
			c.t = c.t.Add(-tc.age)
			seq := mustAppend(t, l, entry("u1", "member.create", "member", "m1"))
			var args []any
			if strings.Contains(tc.stmt, "?") {
				args = append(args, seq)
			}
			_, err := s.DB().Exec(tc.stmt, args...)
			switch {
			case tc.wantErr == "" && err != nil:
				t.Fatalf("Exec error = %v, want success", err)
			case tc.wantErr != "" && (err == nil || !strings.Contains(err.Error(), tc.wantErr)):
				t.Fatalf("Exec error = %v, want %q", err, tc.wantErr)
			}
			if n := countEntries(t, s); n != tc.wantRows {
				t.Fatalf("%d entries, want %d", n, tc.wantRows)
			}
			if tc.wantErr != "" {
				recs, err := l.List(context.Background(), Filter{})
				if err != nil {
					t.Fatalf("List: %v", err)
				}
				want := entry("u1", "member.create", "member", "m1")
				if len(recs) != 1 || recs[0].Seq != seq || !recs[0].At.Equal(c.t) || !reflect.DeepEqual(recs[0].Entry, want) {
					t.Fatalf("entry changed to %+v, want seq %d at %v: %+v", recs, seq, c.t, want)
				}
			}
			// The statement must not block the log for later entries.
			if next, err := l.Append(context.Background(), entry("u1", "member.update", "member", "m1")); err != nil || next <= seq {
				t.Fatalf("Append afterwards = %d, %v; want a seq above %d", next, err, seq)
			}
		})
	}
}

// Sequence numbers stay unique after a purge, also for an explicit seq.
func TestTriggerSeqNotReused(t *testing.T) {
	l, s, c := newTestLog(t, MinRetention)
	now := c.t
	c.t = now.Add(-100 * day)
	old := mustAppend(t, l, entry("u1", "member.create", "member", "m1"))
	c.t = now
	if n, err := l.Purge(context.Background()); err != nil || n != 1 {
		t.Fatalf("Purge = %d, %v; want 1, nil", n, err)
	}
	_, err := s.DB().Exec(`INSERT INTO audit_log (seq, at, actor_type, actor_id, action) VALUES (?, '2020-01-01T00:00:00Z', 'system', 'x', 'noop.noop')`, old)
	if err == nil || !strings.Contains(err.Error(), "audit_log is append-only") {
		t.Fatalf("insert with purged seq %d: error = %v, want append-only", old, err)
	}
	if n := countEntries(t, s); n != 1 {
		t.Fatalf("%d entries, want only the purge entry", n)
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
			bySubject, err := l.ListBySubject(ctx, "m1", 0, tc.limit)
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
		id        string
		beforeSeq int64
		limit     int
		want      []int64
	}{
		{"m1", 0, 0, []int64{6, 2, 1}},
		{"m1", 0, 2, []int64{6, 2}},
		{"m1", 2, 2, []int64{1}}, // next page
		{"m1", 6, 0, []int64{2, 1}},
		{"m1", 1, 0, []int64{}},
		{"m1", -1, 0, []int64{6, 2, 1}},
		{"m2", 0, 0, []int64{4}},
		{"nobody", 0, 0, []int64{}},
	}
	for _, tc := range cases {
		t.Run(fmt.Sprintf("%s/%d/%d", tc.id, tc.beforeSeq, tc.limit), func(t *testing.T) {
			got, err := l.ListBySubject(context.Background(), tc.id, tc.beforeSeq, tc.limit)
			if err != nil {
				t.Fatalf("ListBySubject: %v", err)
			}
			if s := seqs(got); !reflect.DeepEqual(s, tc.want) {
				t.Fatalf("ListBySubject(%q, %d, %d) = %v, want %v", tc.id, tc.beforeSeq, tc.limit, s, tc.want)
			}
		})
	}
	if _, err := l.ListBySubject(context.Background(), "", 0, 0); err == nil {
		t.Fatal("ListBySubject with empty id succeeded")
	}
}

// An access request pages through more than MaxLimit entries completely.
func TestListBySubjectPagesPastMaxLimit(t *testing.T) {
	l, s, _ := newTestLog(t, 0)
	ctx := context.Background()
	const total = 2*MaxLimit + 3
	err := s.Tx(ctx, func(tx *sql.Tx) error {
		for i := range total {
			e := entry("u1", "member.update", "member", "m1")
			if i%2 == 1 {
				e = entry("m1", "member.login", "", "")
			}
			if _, err := l.AppendTx(ctx, tx, e); err != nil {
				return err
			}
			if _, err := l.AppendTx(ctx, tx, entry("u1", "member.update", "member", "m2")); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		t.Fatalf("fill: %v", err)
	}
	var got []int64
	var before int64
	pages := 0
	for {
		page, err := l.ListBySubject(ctx, "m1", before, MaxLimit)
		if err != nil {
			t.Fatalf("ListBySubject: %v", err)
		}
		pages++
		got = append(got, seqs(page)...)
		if len(page) < MaxLimit {
			break
		}
		before = page[len(page)-1].Seq
	}
	if len(got) != total || pages != 3 {
		t.Fatalf("got %d records in %d pages, want %d in 3", len(got), pages, total)
	}
	for i, seq := range got {
		if want := int64(2*(total-i) - 1); seq != want { // m1 entries are the odd seqs
			t.Fatalf("record %d has seq %d, want %d", i, seq, want)
		}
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
