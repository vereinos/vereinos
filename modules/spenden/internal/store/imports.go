package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"
)

// ErrAlreadyImported means a file with the same SHA-256 was imported
// before; errors.As gives the *AlreadyImportedError.
var ErrAlreadyImported = errors.New("store: already imported")

// ErrBusy means another writer held the database past busy_timeout, such
// as a long import of the same file at the same time; asking again later
// helps.
var ErrBusy = errors.New("store: busy")

// busy reports whether err is SQLITE_BUSY of the driver.
func busy(err error) bool { return err != nil && strings.Contains(err.Error(), "SQLITE_BUSY") }

// AlreadyImportedError names the import of the same file.
type AlreadyImportedError struct {
	ID        string
	CreatedAt string
}

func (e *AlreadyImportedError) Error() string { return ErrAlreadyImported.Error() }

func (e *AlreadyImportedError) Is(target error) bool { return target == ErrAlreadyImported }

// Import is the row of an import to write: the SHA-256 of the raw file in
// hex, nothing of its content.
type Import struct {
	FileSHA256 string
}

// ImportResult is what ImportDonations wrote.
type ImportResult struct {
	ID            string
	Donations     int
	DonorsCreated int
}

var sha256Pattern = regexp.MustCompile(`^[0-9a-f]{64}$`)

// FindImport returns the import of the file with the SHA-256 digest as
// *AlreadyImportedError, nil if there is none.
func (s *Store) FindImport(ctx context.Context, digest string) error {
	return findImport(ctx, s.db, digest)
}

func findImport(ctx context.Context, q querier, digest string) error {
	var e AlreadyImportedError
	err := q.QueryRowContext(ctx, `SELECT id, created_at FROM imports WHERE file_sha256 = ?`, digest).Scan(&e.ID, &e.CreatedAt)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return nil
	case err != nil:
		return fmt.Errorf("store: import: %w", err)
	}
	return &e
}

// ImportDonations writes the row of imp, the donations of in (as
// AddDonations, with source IMPORT and the ID of the import) and
// DONATIONS_IMPORTED in one transaction: all or nothing. The same file
// a second time fails with *AlreadyImportedError; the errors of rows are
// those of AddDonations.
func (s *Store) ImportDonations(ctx context.Context, imp Import, in []NewDonation, sub string) (ImportResult, error) {
	if !sha256Pattern.MatchString(imp.FileSHA256) {
		return ImportResult{}, invalid("file_sha256")
	}
	if len(in) == 0 || len(in) > MaxDonations {
		return ImportResult{}, invalid("rows")
	}
	out := ImportResult{ID: s.newID()}
	err := inTx(ctx, s.db, func(tx *sql.Tx) error {
		if err := findImport(ctx, tx, imp.FileSHA256); err != nil {
			return err
		}
		var before, after int
		if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM donors`).Scan(&before); err != nil {
			return fmt.Errorf("store: import: %w", err)
		}
		_, err := tx.ExecContext(ctx, `INSERT INTO imports (id, file_sha256, row_count, created_by_sub, created_at) VALUES (?, ?, ?, ?, ?)`,
			out.ID, imp.FileSHA256, len(in), nullable(sub), formatTime(s.now()))
		if err != nil {
			return fmt.Errorf("store: import: %w", err)
		}
		rows := make([]NewDonation, len(in))
		for i, d := range in {
			d.Source, d.ImportID = SourceImport, &out.ID
			rows[i] = d
		}
		added, err := s.addDonationsTx(ctx, tx, rows, sub)
		if err != nil {
			return err
		}
		if err := s.audit(ctx, tx, sub, AuditDonationsImported, out.ID, ""); err != nil {
			return err
		}
		if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM donors`).Scan(&after); err != nil {
			return fmt.Errorf("store: import: %w", err)
		}
		out.Donations, out.DonorsCreated = len(added), after-before
		return nil
	})
	if busy(err) {
		return ImportResult{}, fmt.Errorf("%w: %w", ErrBusy, err)
	}
	if err != nil {
		return ImportResult{}, err
	}
	return out, nil
}

// DonationKey is a donation as the duplicate hint of the import compares
// it: donor, day received and amount.
type DonationKey struct {
	DonorID     string
	ReceivedOn  string
	AmountCents int64
}

// ImportState is what the import needs to know of the donors and
// donations there are. It reads donors and donations only.
type ImportState struct {
	// MemberDonors maps a pseudonym to its donor.
	MemberDonors map[string]string
	// Blocked holds the donors that are blocked.
	Blocked map[string]bool
	// Donated holds the donations not cancelled received from the day
	// asked for on.
	Donated map[DonationKey]bool
}

// ImportState reads the member donors, the blocked donors and the
// donations not cancelled received on from or later.
func (s *Store) ImportState(ctx context.Context, from time.Time) (ImportState, error) {
	out := ImportState{MemberDonors: map[string]string{}, Blocked: map[string]bool{}, Donated: map[DonationKey]bool{}}
	err := func() error {
		// Plain reads: a transaction here would take the write lock
		// (_txlock=immediate) for nothing.
		rows, err := s.db.QueryContext(ctx, `SELECT id, member, blocked_at IS NOT NULL FROM donors WHERE member IS NOT NULL OR blocked_at IS NOT NULL`)
		if err != nil {
			return fmt.Errorf("store: import state: %w", err)
		}
		for rows.Next() {
			var id string
			var member *string
			var blocked bool
			if err := rows.Scan(&id, &member, &blocked); err != nil {
				rows.Close()
				return fmt.Errorf("store: import state: %w", err)
			}
			if member != nil {
				out.MemberDonors[*member] = id
			}
			if blocked {
				out.Blocked[id] = true
			}
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return fmt.Errorf("store: import state: %w", err)
		}
		rows, err = s.db.QueryContext(ctx, `SELECT donor_id, received_on, amount_cents FROM donations d
			WHERE cancels_id IS NULL AND received_on >= ? AND NOT EXISTS (SELECT 1 FROM donations c WHERE c.cancels_id = d.id)`,
			from.Format(time.DateOnly))
		if err != nil {
			return fmt.Errorf("store: import state: %w", err)
		}
		defer rows.Close()
		for rows.Next() {
			var k DonationKey
			if err := rows.Scan(&k.DonorID, &k.ReceivedOn, &k.AmountCents); err != nil {
				return fmt.Errorf("store: import state: %w", err)
			}
			out.Donated[k] = true
		}
		return rows.Err()
	}()
	if err != nil {
		return ImportState{}, err
	}
	return out, nil
}

// PurgeImports deletes the imports no donation names any longer.
func (s *Store) PurgeImports(ctx context.Context) (int, error) {
	n, err := rowsAffected(s.db.ExecContext(ctx, `DELETE FROM imports WHERE NOT EXISTS (SELECT 1 FROM donations WHERE import_id = imports.id)`))
	if err != nil {
		return 0, fmt.Errorf("store: purge imports: %w", err)
	}
	return n, nil
}
