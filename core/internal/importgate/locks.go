package importgate

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"time"

	"vereinos.org/vereinos/core/internal/store"
)

// LockFor is how long a save locks its module when its result stays
// unclear: a module gives up after 30 seconds, the core after 35
// (modcall.ImportTimeout).
const LockFor = 40 * time.Second

// ErrBusy means another save into the module has not ended.
var ErrBusy = errors.New("importgate: a save into the module is running")

// Locks are the modules a save is running into. The core has one, shared by
// clubimport and erasure. What counts is the deadline in memory, on the
// monotonic clock: setting the clock of the server neither ends a lock early
// nor makes it last longer. The row in module_import_saves is only for the
// next start of the core.
type Locks struct {
	st    *store.Store
	mu    sync.Mutex
	held  map[string]*Lock
	ended func()
}

// Lock is the lock of one save (LockTx). It ends with Release, at the
// latest at Until.
type Lock struct {
	// Until carries the monotonic clock.
	Until  time.Time
	module string
	row    int64
	timer  *time.Timer
}

// NewLocks takes over the locks a core before this one left in st: each for
// what is left of it at now, at most LockFor from here on, also if the clock
// went back meanwhile.
func NewLocks(ctx context.Context, st *store.Store, now time.Time) (*Locks, error) {
	l := &Locks{st: st, held: map[string]*Lock{}}
	rows, err := st.DB().QueryContext(ctx, `SELECT module_id, locked_until FROM module_import_saves WHERE locked_until > ?`, now.UnixMilli())
	if err != nil {
		return nil, fmt.Errorf("importgate: read locks: %w", err)
	}
	defer rows.Close()
	l.mu.Lock()
	defer l.mu.Unlock()
	for rows.Next() {
		var module string
		var until int64
		if err := rows.Scan(&module, &until); err != nil {
			return nil, fmt.Errorf("importgate: read locks: %w", err)
		}
		l.hold(module, until, min(time.UnixMilli(until).Sub(now), LockFor))
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("importgate: read locks: %w", err)
	}
	return l, nil
}

// hold locks module for d; the caller holds l.mu.
func (l *Locks) hold(module string, row int64, d time.Duration) *Lock {
	k := &Lock{Until: time.Now().Add(d), module: module, row: row}
	k.timer = time.AfterFunc(d, func() { l.Release(k) })
	l.held[module] = k
	return k
}

// OnEnd sets what runs whenever a lock ended, by Release or at its deadline:
// the erasures waiting for it go on. It must not block.
func (l *Locks) OnEnd(f func()) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.ended = f
}

// LockTx locks module for LockFor, with its row in tx; ErrBusy while it is
// locked. The lock holds from here on, before tx commits. If tx does not
// commit, the caller must Release it.
func (l *Locks) LockTx(ctx context.Context, tx *sql.Tx, module string, now time.Time) (*Lock, error) {
	l.mu.Lock()
	if l.held[module] != nil {
		l.mu.Unlock()
		return nil, ErrBusy
	}
	k := l.hold(module, now.Add(LockFor).UnixMilli(), LockFor)
	l.mu.Unlock()
	if _, err := tx.ExecContext(ctx, `INSERT INTO module_import_saves (module_id, locked_until) VALUES (?, ?)
		ON CONFLICT (module_id) DO UPDATE SET locked_until = excluded.locked_until`, module, k.row); err != nil {
		l.Release(k)
		return nil, fmt.Errorf("importgate: lock: %w", err)
	}
	return k, nil
}

// UnlockTx deletes the row of k in tx, not the one of a later lock. After
// the commit the caller ends the lock with Release.
func UnlockTx(ctx context.Context, tx *sql.Tx, k *Lock) error {
	if _, err := tx.ExecContext(ctx, `DELETE FROM module_import_saves WHERE module_id = ? AND locked_until = ?`, k.module, k.row); err != nil {
		return fmt.Errorf("importgate: unlock: %w", err)
	}
	return nil
}

// Release ends k, not a later lock of the module. nil, or a lock that ended
// already, changes nothing.
func (l *Locks) Release(k *Lock) {
	if k == nil {
		return
	}
	l.mu.Lock()
	if l.held[k.module] != k {
		l.mu.Unlock()
		return
	}
	delete(l.held, k.module)
	k.timer.Stop()
	ended := l.ended
	l.mu.Unlock()
	if ended != nil {
		ended()
	}
}

// Locked reports whether a save into module may be running.
func (l *Locks) Locked(module string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.held[module] != nil
}

// Purge deletes the rows of locks that ended without UnlockTx. In a write
// transaction, so every row it sees belongs to a lock already in memory.
func (l *Locks) Purge(ctx context.Context) error {
	err := l.st.Tx(ctx, func(tx *sql.Tx) error {
		held := []string{}
		l.mu.Lock()
		for module := range l.held {
			held = append(held, module)
		}
		l.mu.Unlock()
		ids, err := json.Marshal(held)
		if err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, `DELETE FROM module_import_saves WHERE module_id NOT IN (SELECT value FROM json_each(?))`, string(ids))
		return err
	})
	if err != nil {
		return fmt.Errorf("importgate: purge locks: %w", err)
	}
	return nil
}
