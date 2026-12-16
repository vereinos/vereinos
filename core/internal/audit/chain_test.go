package audit

import (
	"bytes"
	"context"
	"database/sql"
	"fmt"
	"reflect"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/vereinos/vereinos/core/internal/store"
	"github.com/vereinos/vereinos/core/internal/store/storetest"
)

func verify(t *testing.T, s *store.Store, key []byte) Report {
	t.Helper()
	rep, err := Verify(context.Background(), s.DB(), key)
	if err != nil {
		t.Fatalf("Verify: %v", err)
	}
	return rep
}

func wantIntact(t *testing.T, s *store.Store, checked, legacy int64) Report {
	t.Helper()
	rep := verify(t, s, testKey)
	if rep.Break != nil || rep.Checked != checked || rep.Legacy != legacy {
		t.Fatalf("Verify = %+v (break %+v), want intact with %d checked and %d legacy", rep, rep.Break, checked, legacy)
	}
	return rep
}

func wantBreak(t *testing.T, s *store.Store, seq int64, reason string) {
	t.Helper()
	rep := verify(t, s, testKey)
	if rep.Break == nil || *rep.Break != (Break{Seq: seq, Reason: reason}) {
		t.Fatalf("Verify = %+v (break %+v), want break at %d: %s", rep, rep.Break, seq, reason)
	}
}

// dropTriggers removes the guards of the table, as someone with write
// access to the file could.
func dropTriggers(t *testing.T, s *store.Store) {
	t.Helper()
	for _, name := range []string{"audit_log_no_update", "audit_log_no_early_delete", "audit_log_seq_in_order", "audit_log_mac_required"} {
		if _, err := s.DB().Exec(`DROP TRIGGER ` + name); err != nil {
			t.Fatalf("drop %s: %v", name, err)
		}
	}
}

func exec(t *testing.T, s *store.Store, query string, args ...any) {
	t.Helper()
	if _, err := s.DB().Exec(query, args...); err != nil {
		t.Fatalf("%s: %v", query, err)
	}
}

func purgeDetails(t *testing.T, l *Log) map[string]string {
	t.Helper()
	recs, err := l.List(context.Background(), Filter{Action: actionPurge, Limit: 1})
	if err != nil || len(recs) != 1 {
		t.Fatalf("purge entry: %+v, %v", recs, err)
	}
	return recs[0].Details
}

func macOf(t *testing.T, s *store.Store, seq int64) string {
	t.Helper()
	var mac string
	if err := s.DB().QueryRow(`SELECT mac FROM audit_log WHERE seq = ?`, seq).Scan(&mac); err != nil {
		t.Fatalf("mac of %d: %v", seq, err)
	}
	return mac
}

func TestNewKey(t *testing.T) {
	s := storetest.New(t)
	for _, key := range [][]byte{nil, {}, make([]byte, KeySize-1), make([]byte, KeySize+1)} {
		if _, err := New(s, Options{Key: key}); err == nil {
			t.Errorf("New with a %d byte key succeeded", len(key))
		}
	}
	if _, err := New(s, Options{Key: make([]byte, KeySize)}); err != nil {
		t.Fatalf("New with %d byte key: %v", KeySize, err)
	}
	if _, err := Verify(context.Background(), s.DB(), make([]byte, 16)); err == nil {
		t.Fatal("Verify with a short key succeeded")
	}
}

func TestMigration0012(t *testing.T) {
	s := storetest.New(t)
	var n int
	if err := s.DB().QueryRow(`SELECT count(*) FROM sqlite_schema WHERE type = 'index' AND name = 'audit_log_target_id'`).Scan(&n); err != nil || n != 1 {
		t.Fatalf("index audit_log_target_id: %d, %v", n, err)
	}
	insert := func(mac string) error {
		_, err := s.DB().Exec(`INSERT INTO audit_log (at, actor_type, actor_id, action, mac) VALUES ('2026-01-01T00:00:00Z', 'system', 'x', 'a.b', ?)`, mac)
		return err
	}
	// Before the chain begins, entries without MAC are allowed (old cores).
	if err := insert(""); err != nil {
		t.Fatalf("insert without mac before the chain: %v", err)
	}
	for _, bad := range []string{"abc", strings.Repeat("A", 64), strings.Repeat("g", 64), strings.Repeat("0", 65)} {
		if err := insert(bad); err == nil || !strings.Contains(err.Error(), "CHECK constraint failed") {
			t.Errorf("insert with mac %q: %v, want CHECK failure", bad, err)
		}
	}
	if err := insert(zeroMAC); err != nil {
		t.Fatalf("insert with mac: %v", err)
	}
	if err := insert(""); err == nil || !strings.Contains(err.Error(), "audit_log entries need a mac") {
		t.Fatalf("insert without mac after the chain began: %v", err)
	}
}

// Access requests use the indexes on actor_id and target_id.
func TestListBySubjectUsesIndexes(t *testing.T) {
	s := storetest.New(t)
	rows, err := s.DB().Query(`EXPLAIN QUERY PLAN `+listBySubjectQuery, "m1", "m1", 10, 10)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var plan []string
	for rows.Next() {
		var id, parent, notused int
		var detail string
		if err := rows.Scan(&id, &parent, &notused, &detail); err != nil {
			t.Fatal(err)
		}
		plan = append(plan, detail)
	}
	text := strings.Join(plan, "\n")
	if strings.Contains(text, "SCAN audit_log") || !strings.Contains(text, "audit_log_target_id") || !strings.Contains(text, "audit_log_actor") {
		t.Fatalf("query plan:\n%s\nwant both indexes and no SCAN audit_log", text)
	}
}

func TestChainCoversAllWrites(t *testing.T) {
	l, s, c := newTestLog(t, MinRetention)
	ctx := context.Background()
	now := c.t
	c.t = now.Add(-100 * day)
	mustAppend(t, l, entry("u1", "member.create", "member", "m1"))
	c.t = now
	mustAppend(t, l, Entry{Actor: Actor{ActorSystem, "x"}, Action: "a.b", Details: map[string]string{"count": "3", "fields": "email"}})
	if err := s.Tx(ctx, func(tx *sql.Tx) error {
		_, err := l.AppendTx(ctx, tx, entry("u2", "member.update", "member", "m2"))
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if n, err := l.Purge(ctx); err != nil || n != 1 {
		t.Fatalf("Purge = %d, %v", n, err)
	}
	rows, err := s.DB().Query(`SELECT seq, mac FROM audit_log ORDER BY seq`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		var seq int64
		var mac string
		if err := rows.Scan(&seq, &mac); err != nil {
			t.Fatal(err)
		}
		if !macPattern.MatchString(mac) {
			t.Errorf("entry %d has mac %q", seq, mac)
		}
	}
	rep := wantIntact(t, s, 3, 0)
	if rep.FirstSeq != 2 || rep.LastSeq != 4 {
		t.Fatalf("report %+v, want seq 2 to 4", rep)
	}
}

// 50 concurrent writers still produce one chain (run with -race).
func TestAppendConcurrent(t *testing.T) {
	l, s, _ := newTestLog(t, 0)
	ctx := context.Background()
	const n = 50
	var wg sync.WaitGroup
	errs := make(chan error, n)
	for i := range n {
		wg.Go(func() {
			if _, err := l.Append(ctx, entry("u"+strconv.Itoa(i), "member.update", "member", "m1")); err != nil {
				errs <- err
			}
		})
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Fatalf("Append: %v", err)
	}
	rep := wantIntact(t, s, n, 0)
	if rep.FirstSeq != 1 || rep.LastSeq != n {
		t.Fatalf("report %+v, want seq 1 to %d", rep, n)
	}
}

// Changing any covered field breaks the chain exactly at that entry.
func TestVerifyDetectsChanges(t *testing.T) {
	cases := []struct {
		name string
		seq  int64 // entry to change
		stmt string
		at   int64 // where the chain breaks
	}{
		{"at", 3, `UPDATE audit_log SET at = '2020-01-01T00:00:00Z' WHERE seq = ?`, 3},
		{"actor type", 3, `UPDATE audit_log SET actor_type = 'module' WHERE seq = ?`, 3},
		{"actor id", 3, `UPDATE audit_log SET actor_id = 'u9' WHERE seq = ?`, 3},
		{"action", 3, `UPDATE audit_log SET action = 'member.erase' WHERE seq = ?`, 3},
		{"target type", 3, `UPDATE audit_log SET target_type = 'role' WHERE seq = ?`, 3},
		{"target id", 3, `UPDATE audit_log SET target_id = 'm9' WHERE seq = ?`, 3},
		{"details", 3, `UPDATE audit_log SET details = '{"fields":"iban"}' WHERE seq = ?`, 3},
		{"details whitespace", 3, `UPDATE audit_log SET details = '{"fields": "email"}' WHERE seq = ?`, 3},
		{"mac", 3, `UPDATE audit_log SET mac = '` + zeroMAC + `' WHERE seq = ?`, 3},
		{"first entry", 1, `UPDATE audit_log SET actor_id = 'u9' WHERE seq = ?`, 1},
		{"last entry", 5, `UPDATE audit_log SET target_id = 'm9' WHERE seq = ?`, 5},
		{"seq of the last entry", 5, `UPDATE audit_log SET seq = 15 WHERE seq = ?`, 15},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			l, s, _ := newTestLog(t, 0)
			for i := range 5 {
				mustAppend(t, l, Entry{Actor: Actor{ActorUser, "u1"}, Action: "member.update", Target: Target{"member", fmt.Sprint("m", i)}, Details: map[string]string{"fields": "email"}})
			}
			wantIntact(t, s, 5, 0)
			dropTriggers(t, s)
			exec(t, s, tc.stmt, tc.seq)
			wantBreak(t, s, tc.at, ReasonMACMismatch)
		})
	}
}

func TestVerifyDetectsMissingAndInserted(t *testing.T) {
	t.Run("entry deleted in the middle", func(t *testing.T) {
		l, s, _ := newTestLog(t, 0)
		for range 5 {
			mustAppend(t, l, entry("u1", "member.update", "member", "m1"))
		}
		dropTriggers(t, s)
		exec(t, s, `DELETE FROM audit_log WHERE seq = 3`)
		wantBreak(t, s, 4, ReasonMACMismatch)
	})
	t.Run("entry without mac after the chain began", func(t *testing.T) {
		l, s, _ := newTestLog(t, 0)
		for range 3 {
			mustAppend(t, l, entry("u1", "member.update", "member", "m1"))
		}
		dropTriggers(t, s)
		exec(t, s, `INSERT INTO audit_log (seq, at, actor_type, actor_id, action) VALUES (10, '2026-01-01T00:00:00Z', 'system', 'x', 'a.b')`)
		wantBreak(t, s, 10, ReasonLegacyAfterChain)
	})
	t.Run("entry without mac in the middle", func(t *testing.T) {
		l, s, _ := newTestLog(t, 0)
		for range 3 {
			mustAppend(t, l, entry("u1", "member.update", "member", "m1"))
		}
		dropTriggers(t, s)
		exec(t, s, `DELETE FROM audit_log WHERE seq = 2`)
		exec(t, s, `INSERT INTO audit_log (seq, at, actor_type, actor_id, action) VALUES (2, '2026-01-01T00:00:00Z', 'system', 'x', 'a.b')`)
		wantBreak(t, s, 2, ReasonLegacyAfterChain)
	})
	t.Run("first entries deleted without purge", func(t *testing.T) {
		l, s, _ := newTestLog(t, 0)
		for range 3 {
			mustAppend(t, l, entry("u1", "member.update", "member", "m1"))
		}
		dropTriggers(t, s)
		exec(t, s, `DELETE FROM audit_log WHERE seq = 1`)
		wantBreak(t, s, 2, ReasonHeadNotAnchored)
	})
}

// purgedLog has three entries older than the retention (seq 1–3), three
// younger ones (4–6) and the purge entry (7) with anchor first_seq 4.
func purgedLog(t *testing.T) (*Log, *store.Store) {
	t.Helper()
	l, s, c := newTestLog(t, MinRetention)
	now := c.t
	c.t = now.Add(-100 * day)
	for range 3 {
		mustAppend(t, l, entry("u1", "member.update", "member", "m1"))
	}
	c.t = now.Add(-10 * day)
	for range 3 {
		mustAppend(t, l, entry("u1", "member.update", "member", "m1"))
	}
	c.t = now
	lastDeleted := macOf(t, s, 3)
	if n, err := l.Purge(context.Background()); err != nil || n != 3 {
		t.Fatalf("Purge = %d, %v; want 3", n, err)
	}
	want := map[string]string{"count": "3", "first_seq": "4", "prev": lastDeleted}
	if d := purgeDetails(t, l); !reflect.DeepEqual(d, want) {
		t.Fatalf("purge details = %v, want %v", d, want)
	}
	return l, s
}

func TestVerifyAfterPurge(t *testing.T) {
	t.Run("intact", func(t *testing.T) {
		_, s := purgedLog(t)
		rep := wantIntact(t, s, 4, 0)
		if rep.FirstSeq != 4 || rep.LastSeq != 7 {
			t.Fatalf("report %+v, want seq 4 to 7", rep)
		}
	})
	t.Run("oldest entry deleted", func(t *testing.T) {
		_, s := purgedLog(t)
		dropTriggers(t, s)
		exec(t, s, `DELETE FROM audit_log WHERE seq = 4`)
		wantBreak(t, s, 5, ReasonHeadNotAnchored)
	})
	t.Run("everything up to the purge entry deleted", func(t *testing.T) {
		l, s := purgedLog(t)
		mustAppend(t, l, entry("u1", "member.update", "member", "m1"))
		dropTriggers(t, s)
		exec(t, s, `DELETE FROM audit_log WHERE seq <= 7`)
		wantBreak(t, s, 8, ReasonHeadNotAnchored)
	})
	t.Run("anchor forged", func(t *testing.T) {
		// Entry 4 removed and the anchor moved behind it: the head passes,
		// the purge entry does not.
		_, s := purgedLog(t)
		mac4 := macOf(t, s, 4)
		dropTriggers(t, s)
		exec(t, s, `DELETE FROM audit_log WHERE seq = 4`)
		exec(t, s, `UPDATE audit_log SET details = json_set(details, '$.first_seq', '5', '$.prev', ?) WHERE seq = 7`, mac4)
		wantBreak(t, s, 7, ReasonMACMismatch)
	})
	t.Run("anchor replaced by malformed JSON", func(t *testing.T) {
		// Someone rebuilding the table can bypass the json_valid CHECK.
		// Verify must report a break (exit code 3), not fail with an error.
		_, s := purgedLog(t)
		dropTriggers(t, s)
		ctx := context.Background()
		conn, err := s.DB().Conn(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer conn.Close()
		for _, q := range []string{
			`PRAGMA ignore_check_constraints = ON`,
			`UPDATE audit_log SET details = '{"first_seq": "4", ' WHERE seq = 7`,
			`PRAGMA ignore_check_constraints = OFF`,
		} {
			if _, err := conn.ExecContext(ctx, q); err != nil {
				t.Fatalf("%s: %v", q, err)
			}
		}
		if err := conn.Close(); err != nil {
			t.Fatal(err)
		}
		wantBreak(t, s, 4, ReasonHeadNotAnchored)
	})
	t.Run("older anchor behind a purge that deleted nothing", func(t *testing.T) {
		l, s := purgedLog(t)
		if n, err := l.Purge(context.Background()); err != nil || n != 0 {
			t.Fatalf("second Purge = %d, %v; want 0", n, err)
		}
		wantIntact(t, s, 5, 0)
	})
	t.Run("other key", func(t *testing.T) {
		_, s := purgedLog(t)
		rep := verify(t, s, bytes.Repeat([]byte{0x01}, KeySize))
		if rep.Break == nil || rep.Break.Seq != 4 {
			t.Fatalf("Verify with another key = %+v, want break at the first entry (4)", rep.Break)
		}
	})
}

// A different core.key breaks the chain at its first entry.
func TestVerifyOtherKey(t *testing.T) {
	l, s, _ := newTestLog(t, 0)
	for range 3 {
		mustAppend(t, l, entry("u1", "member.update", "member", "m1"))
	}
	rep := verify(t, s, bytes.Repeat([]byte{0x01}, KeySize))
	if rep.Break == nil || rep.Break.Seq != 1 {
		t.Fatalf("Verify with another key = %+v, want break at 1", rep.Break)
	}
}

func TestPurge(t *testing.T) {
	l, s, c := newTestLog(t, MinRetention)
	ctx := context.Background()
	now := c.t
	// Ascending in time; the oldest three go.
	ages := []time.Duration{400 * day, 100 * day, MinRetention + time.Second, MinRetention - time.Second, 89 * day, 10 * day}
	var seqList []int64
	for _, a := range ages {
		c.t = now.Add(-a)
		seqList = append(seqList, mustAppend(t, l, entry("u1", "member.update", "member", "m1")))
	}
	c.t = now
	lastDeleted := macOf(t, s, seqList[2])

	n, err := l.Purge(ctx)
	if err != nil || n != 3 {
		t.Fatalf("Purge = %d, %v; want 3", n, err)
	}
	recs, err := l.List(ctx, Filter{})
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	purge := recs[0]
	wantPurge := Entry{Actor: Actor{ActorSystem, "audit"}, Action: "audit.purge", Details: map[string]string{
		"count": "3", "first_seq": strconv.FormatInt(seqList[3], 10), "prev": lastDeleted,
	}}
	if !reflect.DeepEqual(purge.Entry, wantPurge) || !purge.At.Equal(now) {
		t.Fatalf("newest record = %+v at %v, want %+v at %v", purge.Entry, purge.At, wantPurge, now)
	}
	if purge.Seq != seqList[5]+1 {
		t.Fatalf("purge entry seq %d, want %d", purge.Seq, seqList[5]+1)
	}
	if got := seqs(recs[1:]); !reflect.DeepEqual(got, []int64{seqList[5], seqList[4], seqList[3]}) {
		t.Fatalf("kept %v, want %v", got, seqList[3:])
	}
	wantIntact(t, s, 4, 0)

	// A second purge right after deletes nothing and records no anchor.
	n, err = l.Purge(ctx)
	if err != nil || n != 0 {
		t.Fatalf("second Purge = %d, %v; want 0, nil", n, err)
	}
	if d := purgeDetails(t, l); !reflect.DeepEqual(d, map[string]string{"count": "0"}) {
		t.Fatalf("second purge details = %v", d)
	}
	if got := countEntries(t, s); got != 5 {
		t.Fatalf("%d entries after second purge, want 5", got)
	}
	wantIntact(t, s, 5, 0)
	if seq := mustAppend(t, l, entry("u1", "member.update", "member", "m1")); seq != purge.Seq+2 {
		t.Fatalf("seq after purges = %d, want %d", seq, purge.Seq+2)
	}
	wantIntact(t, s, 6, 0)
}

func TestPurgeEverything(t *testing.T) {
	l, s, c := newTestLog(t, MinRetention)
	now := c.t
	c.t = now.Add(-100 * day)
	for range 3 {
		mustAppend(t, l, entry("u1", "member.update", "member", "m1"))
	}
	lastDeleted := macOf(t, s, 3)
	c.t = now
	if n, err := l.Purge(context.Background()); err != nil || n != 3 {
		t.Fatalf("Purge = %d, %v; want 3", n, err)
	}
	if d := purgeDetails(t, l); !reflect.DeepEqual(d, map[string]string{"count": "3", "first_seq": "4", "prev": lastDeleted}) {
		t.Fatalf("purge details = %v", d)
	}
	rep := wantIntact(t, s, 1, 0)
	if rep.FirstSeq != 4 || rep.LastSeq != 4 {
		t.Fatalf("report %+v, want only the purge entry 4", rep)
	}
	// Later the purge entry itself goes, and the next anchor takes over.
	c.t = now.Add(100 * day)
	exec(t, s, `DROP TRIGGER audit_log_no_early_delete`) // SQLite's clock does not move
	mustAppend(t, l, entry("u1", "member.update", "member", "m1"))
	c.t = now.Add(200 * day)
	if n, err := l.Purge(context.Background()); err != nil || n != 2 {
		t.Fatalf("Purge later = %d, %v; want 2", n, err)
	}
	wantIntact(t, s, 1, 0)
	if n, err := l.Purge(context.Background()); err != nil || n != 0 {
		t.Fatalf("Purge again = %d, %v; want 0", n, err)
	}
	wantIntact(t, s, 2, 0)
}

// After the clock went back, an old entry behind a young one stays.
func TestPurgeClockWentBack(t *testing.T) {
	l, s, c := newTestLog(t, MinRetention)
	now := c.t
	for _, age := range []time.Duration{100 * day, 10 * day, 100 * day, 10 * day} {
		c.t = now.Add(-age)
		mustAppend(t, l, entry("u1", "member.update", "member", "m1"))
	}
	c.t = now
	if n, err := l.Purge(context.Background()); err != nil || n != 1 {
		t.Fatalf("Purge = %d, %v; want only the first entry", n, err)
	}
	if d := purgeDetails(t, l); d["first_seq"] != "2" {
		t.Fatalf("purge details = %v, want first_seq 2", d)
	}
	var old int
	if err := s.DB().QueryRow(`SELECT count(*) FROM audit_log WHERE seq = 3`).Scan(&old); err != nil || old != 1 {
		t.Fatalf("old entry 3 behind a young one: %d, %v; want kept", old, err)
	}
	wantIntact(t, s, 4, 0)
}

func TestPurgeDefaultRetentionKeepsYoungerThanAYear(t *testing.T) {
	l, _, c := newTestLog(t, 0)
	now := c.t
	c.t = now.Add(-366 * day)
	mustAppend(t, l, entry("u1", "member.update", "member", "m1"))
	c.t = now.Add(-200 * day)
	mustAppend(t, l, entry("u1", "member.update", "member", "m1"))
	c.t = now
	n, err := l.Purge(context.Background())
	if err != nil || n != 1 {
		t.Fatalf("Purge = %d, %v; want 1, nil", n, err)
	}
}

// Entries from before migration 0012 have no MAC; new entries chain from
// genesis behind them, and they leave with the retention.
func TestLegacyEntries(t *testing.T) {
	l, s, c := newTestLog(t, MinRetention)
	now := c.t
	legacy := func(age time.Duration) {
		exec(t, s, `INSERT INTO audit_log (at, actor_type, actor_id, action) VALUES (?, 'user', 'u1', 'member.update')`, formatTime(now.Add(-age)))
	}
	legacy(200 * day)
	legacy(150 * day)
	legacy(10 * day)
	wantIntact(t, s, 0, 3)
	for range 2 {
		mustAppend(t, l, entry("u1", "member.update", "member", "m1"))
	}
	rep := wantIntact(t, s, 2, 3)
	if rep.FirstSeq != 4 || rep.LastSeq != 5 {
		t.Fatalf("report %+v, want seq 4 to 5", rep)
	}

	// The two old legacy entries go; the young one stays in front.
	if n, err := l.Purge(context.Background()); err != nil || n != 2 {
		t.Fatalf("Purge = %d, %v; want 2", n, err)
	}
	if d := purgeDetails(t, l); d["first_seq"] != "3" || d["prev"] != genesis {
		t.Fatalf("purge details = %v, want first_seq 3 and genesis", d)
	}
	wantIntact(t, s, 3, 1)

	// Then the last legacy entry goes as well, the chain stays.
	c.t = now.Add(85 * day)
	exec(t, s, `DROP TRIGGER audit_log_no_early_delete`) // SQLite's clock does not move
	if n, err := l.Purge(context.Background()); err != nil || n != 1 {
		t.Fatalf("second Purge = %d, %v; want 1", n, err)
	}
	if d := purgeDetails(t, l); d["first_seq"] != "4" || d["prev"] != genesis {
		t.Fatalf("purge details = %v, want first_seq 4 and genesis", d)
	}
	wantIntact(t, s, 4, 0)
}
