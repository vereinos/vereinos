// Package importgate holds the two marks in the database that decide about
// an import into a list of a module (docs/import.md): the consent of the
// administration that the list gets pseudonyms of members, and the lock of
// a save the core may still be waiting for. Package modules writes the
// consent, clubimport reads it and takes the lock, erasure waits for it.
package importgate

import (
	"cmp"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"time"

	"vereinos.org/vereinos/core/internal/audit"
	"vereinos.org/vereinos/core/internal/manifest"
)

// Audit actions, target module/<id>; details kind, publisher and, when it
// went, reason.
const (
	ActionAllowed = "module.import_members_allowed"
	ActionRevoked = "module.import_members_revoked"
)

// Reasons a consent went (detail reason of ActionRevoked).
const (
	ReasonWithdrawn        = "withdrawn"
	ReasonPublisherChanged = "publisher_changed"
	// ReasonRemoved: the module was removed.
	ReasonRemoved = "removed"
)

// States of the consent for a list.
const (
	StateMissing = "missing"
	StateGiven   = "given"
	// StateChanged: a person agreed, but to something else than the list
	// is now or becomes with the update that is running.
	StateChanged = "changed"
)

// Querier is *sql.DB or *sql.Tx.
type Querier interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

// Auditor is *audit.Log.
type Auditor interface {
	AppendTx(ctx context.Context, tx *sql.Tx, e audit.Entry) (int64, error)
}

// Consent is a row of module_import_consents.
type Consent struct {
	Module, Kind, Publisher, ShownSHA256 string
	GrantedAt, GrantedBy                 string
}

// ShownSHA256 is the hash of what the text of the consent names of the list
// k: its key, name and right and key, name and type of every field. The
// order of the fields does not count.
func ShownSHA256(k manifest.ImportKind) string {
	type field struct {
		Key  string            `json:"key"`
		Name map[string]string `json:"name"`
		Type string            `json:"type"`
	}
	shown := struct {
		Kind   string            `json:"kind"`
		Name   map[string]string `json:"name"`
		Right  string            `json:"right"`
		Fields []field           `json:"fields"`
	}{Kind: k.Kind, Name: k.Name, Right: k.Right}
	for _, f := range k.Fields {
		shown.Fields = append(shown.Fields, field{f.Key, f.Name, f.Type})
	}
	slices.SortFunc(shown.Fields, func(a, b field) int { return cmp.Compare(a.Key, b.Key) })
	b, err := json.Marshal(shown)
	if err != nil {
		panic(err) // strings and maps of strings only
	}
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

// Consents returns every stored consent, by module and kind.
func Consents(ctx context.Context, q Querier) ([]Consent, error) {
	return consents(ctx, q, "")
}

func consents(ctx context.Context, q Querier, where string, args ...any) ([]Consent, error) {
	rows, err := q.QueryContext(ctx, `SELECT module_id, kind, publisher, shown_sha256, granted_at, granted_by
		FROM module_import_consents `+where+` ORDER BY module_id, kind`, args...)
	if err != nil {
		return nil, fmt.Errorf("importgate: read consents: %w", err)
	}
	defer rows.Close()
	var out []Consent
	for rows.Next() {
		var c Consent
		if err := rows.Scan(&c.Module, &c.Kind, &c.Publisher, &c.ShownSHA256, &c.GrantedAt, &c.GrantedBy); err != nil {
			return nil, fmt.Errorf("importgate: read consents: %w", err)
		}
		out = append(out, c)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("importgate: read consents: %w", err)
	}
	return out, nil
}

// Read returns the state of the consent for the list k of module, read in
// q, and the consent if there is one. Only StateGiven with a nil error
// allows pseudonyms.
//
// publisher is the one the supervisor binds the installed module to now. A
// consent for another one is none, and so is every consent while publisher
// is unknown (""): the row alone does not tell that the module was replaced
// on the server or core.db restored next to another one.
//
// While an update or rollback is not settled, the new code may run already
// though the core still has the old manifest: then the consent counts only
// if it covers the new version as well. The publisher of a rollback is not
// known, so none counts until it is settled.
func Read(ctx context.Context, q Querier, module string, k manifest.ImportKind, publisher string) (string, *Consent, error) {
	list, err := consents(ctx, q, `WHERE module_id = ? AND kind = ?`, module, k.Kind)
	if err != nil {
		return StateMissing, nil, err
	}
	if len(list) == 0 || publisher == "" || list[0].Publisher != publisher {
		return StateMissing, nil, nil
	}
	c := &list[0]
	if c.ShownSHA256 != ShownSHA256(k) {
		return StateChanged, c, nil
	}
	var next string
	var raw []byte
	err = q.QueryRowContext(ctx, `SELECT publisher, manifest FROM module_update_consents WHERE module_id = ?`, module).Scan(&next, &raw)
	if errors.Is(err, sql.ErrNoRows) {
		return StateGiven, c, nil
	}
	if err != nil {
		return StateMissing, nil, fmt.Errorf("importgate: read pending update: %w", err)
	}
	m, _, err := manifest.ParseInstalled(raw)
	if err != nil || next != c.Publisher {
		return StateChanged, c, nil
	}
	if nk, ok := m.ImportKind(k.Kind); !ok || ShownSHA256(nk) != c.ShownSHA256 {
		return StateChanged, c, nil
	}
	return StateGiven, c, nil
}

// AllowTx stores c in tx and records ActionAllowed; if the entry cannot be
// written, tx must abort. The same consent again changes nothing. One for
// another publisher is revoked first.
func AllowTx(ctx context.Context, tx *sql.Tx, log Auditor, by audit.Actor, c Consent) error {
	if err := RevokeTx(ctx, tx, log, by, ReasonPublisherChanged, `module_id = ? AND kind = ? AND publisher <> ?`, c.Module, c.Kind, c.Publisher); err != nil {
		return err
	}
	res, err := tx.ExecContext(ctx, `INSERT INTO module_import_consents (module_id, kind, publisher, shown_sha256, granted_at, granted_by)
		VALUES (?, ?, ?, ?, ?, ?)
		ON CONFLICT (module_id, kind) DO UPDATE SET shown_sha256 = excluded.shown_sha256, granted_at = excluded.granted_at, granted_by = excluded.granted_by
		WHERE module_import_consents.shown_sha256 <> excluded.shown_sha256`,
		c.Module, c.Kind, c.Publisher, c.ShownSHA256, c.GrantedAt, c.GrantedBy)
	if err != nil {
		return fmt.Errorf("importgate: store consent: %w", err)
	}
	if n, err := res.RowsAffected(); err != nil || n == 0 {
		return err
	}
	return record(ctx, tx, log, by, ActionAllowed, c.Module, map[string]string{"kind": c.Kind, "publisher": c.Publisher})
}

// RevokeTx deletes in tx the consents that match where (a SQL condition on
// the row, with args) and records ActionRevoked with reason for each.
func RevokeTx(ctx context.Context, tx *sql.Tx, log Auditor, by audit.Actor, reason, where string, args ...any) error {
	gone, err := consents(ctx, tx, `WHERE `+where, args...)
	if err != nil {
		return err
	}
	for _, c := range gone {
		if _, err := tx.ExecContext(ctx, `DELETE FROM module_import_consents WHERE module_id = ? AND kind = ?`, c.Module, c.Kind); err != nil {
			return fmt.Errorf("importgate: delete consent: %w", err)
		}
		if err := record(ctx, tx, log, by, ActionRevoked, c.Module, map[string]string{"kind": c.Kind, "publisher": c.Publisher, "reason": reason}); err != nil {
			return err
		}
	}
	return nil
}

func record(ctx context.Context, tx *sql.Tx, log Auditor, by audit.Actor, action, module string, details map[string]string) error {
	if _, err := log.AppendTx(ctx, tx, audit.Entry{Actor: by, Action: action, Target: audit.Target{Type: "module", ID: module}, Details: details}); err != nil {
		return fmt.Errorf("importgate: record %s: %w", action, err)
	}
	return nil
}

// LockFor is how long a save locks its module when its result stays
// unclear: a module gives up after 30 seconds, the core after 35
// (modcall.ImportTimeout).
const LockFor = 40 * time.Second

// ErrBusy means another save into the module has not ended.
var ErrBusy = errors.New("importgate: a save into the module is running")

// LockTx locks module in tx from now on for LockFor and returns the lock
// for UnlockTx; ErrBusy while it is locked.
func LockTx(ctx context.Context, tx *sql.Tx, module string, now time.Time) (int64, error) {
	locked, err := Locked(ctx, tx, now)
	if err != nil {
		return 0, err
	}
	if locked[module] {
		return 0, ErrBusy
	}
	until := now.Add(LockFor).UnixMilli()
	if _, err := tx.ExecContext(ctx, `INSERT INTO module_import_saves (module_id, locked_until) VALUES (?, ?)
		ON CONFLICT (module_id) DO UPDATE SET locked_until = excluded.locked_until`, module, until); err != nil {
		return 0, fmt.Errorf("importgate: lock: %w", err)
	}
	return until, nil
}

// UnlockTx ends the lock LockTx returned, not a later one of the module.
func UnlockTx(ctx context.Context, tx *sql.Tx, module string, lock int64) error {
	if _, err := tx.ExecContext(ctx, `DELETE FROM module_import_saves WHERE module_id = ? AND locked_until = ?`, module, lock); err != nil {
		return fmt.Errorf("importgate: unlock: %w", err)
	}
	return nil
}

// Locked returns the modules locked at now. A lock set just before the clock
// went back still counts, so the limit is twice LockFor; one that would last
// longer does not, so it never holds up an erasure for long.
func Locked(ctx context.Context, q Querier, now time.Time) (map[string]bool, error) {
	rows, err := q.QueryContext(ctx, `SELECT module_id FROM module_import_saves WHERE locked_until > ? AND locked_until <= ?`,
		now.UnixMilli(), now.Add(2*LockFor).UnixMilli())
	if err != nil {
		return nil, fmt.Errorf("importgate: read locks: %w", err)
	}
	defer rows.Close()
	out := map[string]bool{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("importgate: read locks: %w", err)
		}
		out[id] = true
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("importgate: read locks: %w", err)
	}
	return out, nil
}

// PurgeLocks deletes the locks that ran out before now. It leaves those
// further ahead than Locked counts: a save may have set one after now was
// read, and the next LockTx overwrites a stale one.
func PurgeLocks(ctx context.Context, db *sql.DB, now time.Time) error {
	if _, err := db.ExecContext(ctx, `DELETE FROM module_import_saves WHERE locked_until <= ?`, now.UnixMilli()); err != nil {
		return fmt.Errorf("importgate: purge locks: %w", err)
	}
	return nil
}
