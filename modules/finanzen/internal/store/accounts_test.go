package store

import (
	"context"
	"database/sql"
	"testing"
)

// TestOpeningAuditDetail: the first opening balance of an account writes
// exactly one OPENING_SET/CREATED, a change UPDATED, the same amount
// again nothing; the same through the ungated way of a confirmed
// ACCOUNT_CHANGE, there with four eyes on.
func TestOpeningAuditDetail(t *testing.T) {
	ctx := context.Background()
	for _, tc := range []struct {
		name     string
		fourEyes bool
		set      func(f accountFixture, amount int64) error
	}{
		{"gated", false, func(f accountFixture, amount int64) error {
			_, err := f.s.SetOpening(ctx, f.bank, 2026, amount, "sub-kasse")
			return err
		}},
		{"ungated", true, func(f accountFixture, amount int64) error {
			return inTx(ctx, f.s.db, func(tx *sql.Tx) error {
				_, err := f.s.setOpening(ctx, tx, f.bank, 2026, amount, "sub-kasse", false)
				return err
			})
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newAccountFixture(t, tc.fourEyes)
			for _, step := range []struct {
				amount int64
				want   string
			}{
				{5_000, "CREATED"},
				{5_000, "CREATED"},
				{7_000, "CREATED,UPDATED"},
				{7_000, "CREATED,UPDATED"},
				{0, "CREATED,UPDATED,UPDATED"},
			} {
				if err := tc.set(f, step.amount); err != nil {
					t.Fatalf("%d: %v", step.amount, err)
				}
				if got := openingDetails(t, f); got != step.want {
					t.Fatalf("%d: %q, want %q", step.amount, got, step.want)
				}
			}
		})
	}

	// The confirmation of a requested first balance sets it ungated.
	f := newAccountFixture(t, true)
	a, err := f.s.RequestOpening(ctx, f.bank, 2026, 5_000, "sub-kasse")
	if err != nil {
		t.Fatal(err)
	}
	if got := openingDetails(t, f); got != "" {
		t.Fatalf("request: %q", got)
	}
	f.confirm(t, a)
	if got := openingDetails(t, f); got != "CREATED" {
		t.Fatalf("confirmed: %q", got)
	}
}

// openingDetails is the details of OPENING_SET on the bank account in
// 2026, oldest first.
func openingDetails(t *testing.T, f accountFixture) string {
	t.Helper()
	return f.str(t, `SELECT coalesce(group_concat(detail, ','), '') FROM (SELECT detail FROM audit_log
		WHERE action = 'OPENING_SET' AND object_id = ? ORDER BY at, rowid)`, f.bank+":2026")
}
