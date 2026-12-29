package importgate

import (
	"context"
	"database/sql"
	"errors"
	"testing"
	"testing/synctest"
	"time"
)

func (l *Locks) lockForTest(t *testing.T, module string, now time.Time) (*Lock, error) {
	t.Helper()
	var k *Lock
	err := l.st.Tx(t.Context(), func(tx *sql.Tx) (err error) {
		k, err = l.LockTx(t.Context(), tx, module, now)
		return err
	})
	return k, err
}

func rowsOf(t *testing.T, l *Locks) (n int) {
	t.Helper()
	if err := l.st.DB().QueryRow(`SELECT count(*) FROM module_import_saves`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// A lock holds for LockFor, whatever the clock of the server shows, and its
// end is told at once.
func TestLocks(t *testing.T) {
	st := newStore(t)
	synctest.Test(t, func(t *testing.T) {
		wall := time.Now()
		l, err := NewLocks(t.Context(), st, wall)
		if err != nil {
			t.Fatal(err)
		}
		ended := make(chan struct{}, 8)
		l.OnEnd(func() { ended <- struct{}{} })
		first, err := l.lockForTest(t, "hunde", wall)
		if err != nil {
			t.Fatal(err)
		}
		if until := time.Until(first.Until); until != LockFor {
			t.Fatalf("until %v", until)
		}
		time.Sleep(LockFor - time.Millisecond)
		// The clock of the server went far ahead or back: no difference.
		for _, d := range []time.Duration{0, time.Hour, -time.Hour} {
			if _, err := l.lockForTest(t, "hunde", wall.Add(d)); !errors.Is(err, ErrBusy) || !l.Locked("hunde") {
				t.Fatalf("clock %v: %v", d, err)
			}
		}
		if err := l.Purge(t.Context()); err != nil || rowsOf(t, l) != 1 {
			t.Fatalf("purge took the row of a running lock: %v", err)
		}
		if len(ended) != 0 {
			t.Fatal("ended early")
		}
		time.Sleep(time.Millisecond)
		synctest.Wait()
		if l.Locked("hunde") || len(ended) != 1 {
			t.Fatalf("locked %v, told %d times, at the deadline", l.Locked("hunde"), len(ended))
		}
		if err := l.Purge(t.Context()); err != nil || rowsOf(t, l) != 0 {
			t.Fatalf("purge left the row: %v", err)
		}

		second, err := l.lockForTest(t, "hunde", wall.Add(time.Minute))
		if err != nil {
			t.Fatal(err)
		}
		if err := st.Tx(t.Context(), func(tx *sql.Tx) error { return UnlockTx(t.Context(), tx, first) }); err != nil {
			t.Fatal(err)
		}
		l.Release(first)
		if !l.Locked("hunde") || rowsOf(t, l) != 1 {
			t.Fatal("an old save ended the lock of a newer one")
		}
		if err := st.Tx(t.Context(), func(tx *sql.Tx) error { return UnlockTx(t.Context(), tx, second) }); err != nil {
			t.Fatal(err)
		}
		l.Release(second)
		l.Release(nil)
		if l.Locked("hunde") || rowsOf(t, l) != 0 || len(ended) != 2 {
			t.Fatalf("after the end: locked %v, %d rows, told %d times", l.Locked("hunde"), rowsOf(t, l), len(ended))
		}
	})
}

// A restart takes over what is left of a lock, never more than LockFor.
func TestLocksAfterRestart(t *testing.T) {
	for _, tc := range []struct {
		name  string
		clock time.Duration // since the lock was taken
		left  time.Duration
	}{
		{"at once", 0, LockFor},
		{"later", 15 * time.Second, 25 * time.Second},
		{"clock a second back", -time.Second, LockFor},
		{"clock an hour back", -time.Hour, LockFor},
		{"ran out", LockFor, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			st := newStore(t)
			synctest.Test(t, func(t *testing.T) {
				before, err := NewLocks(t.Context(), st, time.Now())
				if err != nil {
					t.Fatal(err)
				}
				wall := time.Now()
				if _, err := before.lockForTest(t, "hunde", wall); err != nil {
					t.Fatal(err)
				}
				l, err := NewLocks(context.Background(), st, wall.Add(tc.clock))
				if err != nil {
					t.Fatal(err)
				}
				if tc.left > 0 {
					time.Sleep(tc.left - time.Millisecond)
					if !l.Locked("hunde") {
						t.Fatal("ended early")
					}
					time.Sleep(time.Millisecond)
				}
				synctest.Wait()
				if l.Locked("hunde") {
					t.Fatalf("still locked after %v", tc.left)
				}
			})
		})
	}
}
