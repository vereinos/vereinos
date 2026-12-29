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
	// ReasonOriginChanged: same publisher, but the installed module no
	// longer comes from where it came from when the person agreed.
	ReasonOriginChanged = "origin_changed"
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

// Source is where an installed module comes from: its publisher and one of
// the origins of a module (package modules, "origin" of its answer). The
// publisher alone does not tell a module installed by hand from the one of
// the catalog of the project. Empty means unknown.
type Source struct{ Publisher, Origin string }

// Origins of a module from a catalog whose image was checked.
const (
	originProject   = "project"
	originPublisher = "publisher"
)

// Consent is a row of module_import_consents. Publisher and Origin are the
// Source it was given for.
type Consent struct {
	Module, Kind, Publisher, Origin, ShownSHA256 string
	GrantedAt, GrantedBy                         string
}

// LostTo returns why the consent does not count for a module that now comes
// from s, "" if it does. One given for another origin counts only if the
// module comes from a checked catalog now: that is no worse than what the
// person agreed to. Everything that shows or uses a consent asks this.
func (c Consent) LostTo(s Source) string {
	switch {
	case s.Publisher == "" || c.Publisher != s.Publisher:
		return ReasonPublisherChanged
	case c.Origin != s.Origin && s.Origin != originProject && s.Origin != originPublisher:
		return ReasonOriginChanged
	}
	return ""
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
	rows, err := q.QueryContext(ctx, `SELECT module_id, kind, publisher, origin, shown_sha256, granted_at, granted_by
		FROM module_import_consents `+where+` ORDER BY module_id, kind`, args...)
	if err != nil {
		return nil, fmt.Errorf("importgate: read consents: %w", err)
	}
	defer rows.Close()
	var out []Consent
	for rows.Next() {
		var c Consent
		if err := rows.Scan(&c.Module, &c.Kind, &c.Publisher, &c.Origin, &c.ShownSHA256, &c.GrantedAt, &c.GrantedBy); err != nil {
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
// from is where the installed module comes from now, as the supervisor says.
// A consent that is lost to it (LostTo) is none, and so is every consent
// while from is unknown: the row alone does not tell that the module was
// replaced on the server or core.db restored next to another one.
//
// While an update or rollback is not settled, the new code may run already
// though the core still has the old manifest: then the consent counts only
// if it covers the new version as well. The publisher of a rollback is not
// known, so none counts until it is settled.
func Read(ctx context.Context, q Querier, module string, k manifest.ImportKind, from Source) (string, *Consent, error) {
	list, err := consents(ctx, q, `WHERE module_id = ? AND kind = ?`, module, k.Kind)
	if err != nil {
		return StateMissing, nil, err
	}
	if len(list) == 0 || list[0].LostTo(from) != "" {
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
// written, tx must abort. The same consent again changes nothing. One that
// does not count for the publisher and origin of c is revoked first.
func AllowTx(ctx context.Context, tx *sql.Tx, log Auditor, by audit.Actor, c Consent) error {
	old, err := consents(ctx, tx, `WHERE module_id = ? AND kind = ?`, c.Module, c.Kind)
	if err != nil {
		return err
	}
	for _, o := range old {
		if reason := o.LostTo(Source{c.Publisher, c.Origin}); reason != "" {
			if err := RevokeTx(ctx, tx, log, by, reason, `module_id = ? AND kind = ?`, c.Module, c.Kind); err != nil {
				return err
			}
		}
	}
	res, err := tx.ExecContext(ctx, `INSERT INTO module_import_consents (module_id, kind, publisher, origin, shown_sha256, granted_at, granted_by)
		VALUES (?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (module_id, kind) DO UPDATE SET origin = excluded.origin, shown_sha256 = excluded.shown_sha256, granted_at = excluded.granted_at, granted_by = excluded.granted_by
		WHERE module_import_consents.shown_sha256 <> excluded.shown_sha256`,
		c.Module, c.Kind, c.Publisher, c.Origin, c.ShownSHA256, c.GrantedAt, c.GrantedBy)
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
