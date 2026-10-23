package members

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"strings"
	"testing"
)

// The before-erase hook runs per erased member inside the purge
// transaction, while the row still exists; its error keeps every member.
func TestPurgeBeforeEraseHook(t *testing.T) {
	ctx := context.Background()
	svc, c, _ := newService(t, 0, "2026-01-01")
	a := mustCreate(t, svc, "Erika", "Mustermann", "2000-01-01")
	b := mustCreate(t, svc, "Max", "Mustermann", "2000-01-01")
	kept := mustCreate(t, svc, "Kai", "Mustermann", "2000-01-01")
	mustLeave(t, svc, a.ID, "2026-03-01")
	mustLeave(t, svc, b.ID, "2026-04-01")
	c.set(t, "2027-01-02")

	fail := errors.New("hook fails")
	var seen []string
	svc.SetBeforeErase(func(ctx context.Context, tx *sql.Tx, id string) error {
		var n int
		if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM members WHERE id = ?`, id).Scan(&n); err != nil {
			return err
		}
		if n != 1 {
			t.Errorf("hook for %s ran after the delete", id)
		}
		seen = append(seen, id)
		if id == b.ID && fail != nil {
			return fail
		}
		return nil
	})
	if n, err := svc.PurgeExpired(ctx); !errors.Is(err, fail) || n != 0 {
		t.Fatalf("PurgeExpired with failing hook = %d, %v", n, err)
	}
	for _, id := range []string{a.ID, b.ID} {
		if _, err := svc.Get(ctx, id); err != nil {
			t.Fatalf("member %s after the rolled back purge: %v", id, err)
		}
	}
	for _, r := range records(t, svc) {
		if strings.Contains(r, ActionErase) {
			t.Fatalf("erase entry after rollback: %s", r)
		}
	}

	fail, seen = nil, nil
	if n, err := svc.PurgeExpired(ctx); err != nil || n != 2 {
		t.Fatalf("PurgeExpired = %d, %v; want 2", n, err)
	}
	want := []string{a.ID, b.ID}
	slices.Sort(want)
	if !slices.Equal(seen, want) {
		t.Fatalf("hook ran for %v, want %v", seen, want)
	}
	if _, err := svc.Get(ctx, kept.ID); err != nil {
		t.Fatalf("active member: %v", err)
	}
}
