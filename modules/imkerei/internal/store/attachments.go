package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
)

// Targets of receipts with routes so far.
const (
	TargetMovement = "movement"
	TargetLot      = "lot"
)

// MaxAttachmentsPerTarget bounds the receipts of one movement or lot.
const MaxAttachmentsPerTarget = 20

var (
	// ErrQuotaExceeded means a receipt would take the keeper or the
	// module over its quota.
	ErrQuotaExceeded = errors.New("store: attachment quota exceeded")
	// ErrAttachmentLimit means a target with MaxAttachmentsPerTarget
	// receipts already.
	ErrAttachmentLimit = errors.New("store: too many attachments at the target")
	// ErrAttachmentProtected means a protected receipt would be changed
	// or deleted while its entry of the medicine record lasts.
	ErrAttachmentProtected = errors.New("store: attachment is protected")
)

// Attachment is a receipt at a movement or lot: the metadata, the
// content is in the volume under its hash.
type Attachment struct {
	ID         string
	SHA256     string
	Name       string
	Type       string
	Size       int64
	TargetKind string
	TargetID   string
	// Protected: a receipt of the purchase or correction of a veterinary
	// medicine; it lives as long as the medicine record keeps the entry.
	Protected bool
	CreatedAt time.Time
	// Held: its movement was deleted and the medicine record holds it
	// (export only).
	Held bool
}

// AttachmentQuota bounds the sum of the sizes of the receipts per keeper
// and of the module.
type AttachmentQuota struct {
	Owner, Module int64
}

const attachmentColumns = `a.id, a.sha256, a.name, a.type, a.size, a.target_kind, a.target_id, a.protected, a.created_at`

func scanAttachment(row scanner) (Attachment, error) {
	var a Attachment
	var created string
	if err := row.Scan(&a.ID, &a.SHA256, &a.Name, &a.Type, &a.Size, &a.TargetKind, &a.TargetID, &a.Protected, &created); err != nil {
		return Attachment{}, err
	}
	var err error
	a.CreatedAt, err = parseTime(created)
	return a, err
}

func queryAttachments(ctx context.Context, q querier, query string, args ...any) ([]Attachment, error) {
	rows, err := q.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("store: attachments: %w", err)
	}
	defer rows.Close()
	list := []Attachment{}
	for rows.Next() {
		a, err := scanAttachment(rows)
		if err != nil {
			return nil, fmt.Errorf("store: attachments: %w", err)
		}
		list = append(list, a)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: attachments: %w", err)
	}
	return list, nil
}

// attachmentTarget checks that target id of kind belongs to actor and
// tells whether a receipt there is protected: a movement PURCHASE or
// ADJUSTMENT of a TREATMENT item, an entry of the medicine record (as
// recordEntries). Unknown and foreign targets are ErrNotFound alike.
func attachmentTarget(ctx context.Context, q querier, actor Actor, kind, id string) (protected bool, err error) {
	var query string
	switch kind {
	case TargetMovement:
		query = `SELECT i.category = 'TREATMENT' AND m.type IN ('PURCHASE', 'ADJUSTMENT') FROM stock_movements m
			JOIN stock_items i ON i.id = m.item_id WHERE m.id = ? AND i.owner_sub = ?`
	case TargetLot:
		query = `SELECT 0 FROM honey_lots WHERE id = ? AND owner_sub = ?`
	default:
		return false, ErrNotFound
	}
	err = q.QueryRowContext(ctx, query, id, actor.Sub).Scan(&protected)
	if errors.Is(err, sql.ErrNoRows) {
		return false, ErrNotFound
	}
	if err != nil {
		return false, fmt.Errorf("store: attachment target: %w", err)
	}
	return protected, nil
}

// AttachmentTarget returns ErrNotFound unless target id of kind belongs
// to actor; the upload checks it before it reads the file.
func (s *Store) AttachmentTarget(ctx context.Context, actor Actor, kind, id string) error {
	_, err := attachmentTarget(ctx, s.db, actor, kind, id)
	return err
}

// CreateAttachment records the receipt a (content already in place) at
// target id of kind of actor. Target, the number of receipts there and
// both quotas are checked in the same transaction as the insert.
func (s *Store) CreateAttachment(ctx context.Context, actor Actor, kind, id string, a Attachment, quota AttachmentQuota) (Attachment, error) {
	err := inTx(ctx, s.db, func(tx *sql.Tx) error {
		protected, err := attachmentTarget(ctx, tx, actor, kind, id)
		if err != nil {
			return err
		}
		var count int
		var owner, module int64
		if err := tx.QueryRowContext(ctx, `SELECT
			(SELECT count(*) FROM attachments WHERE owner_sub = :sub AND target_kind = :kind AND target_id = :id),
			(SELECT COALESCE(sum(size), 0) FROM attachments WHERE owner_sub = :sub),
			(SELECT COALESCE(sum(size), 0) FROM attachments)`,
			sql.Named("sub", actor.Sub), sql.Named("kind", kind), sql.Named("id", id)).Scan(&count, &owner, &module); err != nil {
			return fmt.Errorf("store: create attachment: %w", err)
		}
		if count >= MaxAttachmentsPerTarget {
			return ErrAttachmentLimit
		}
		if owner+a.Size > quota.Owner || module+a.Size > quota.Module {
			return ErrQuotaExceeded
		}
		a.ID, a.TargetKind, a.TargetID, a.Protected, a.CreatedAt = s.newID(), kind, id, protected, s.now().UTC().Truncate(time.Millisecond)
		if _, err := tx.ExecContext(ctx, `INSERT INTO attachments (id, owner_sub, sha256, name, type, size, target_kind, target_id, protected,
			created_by_sub, created_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			a.ID, actor.Sub, a.SHA256, a.Name, a.Type, a.Size, kind, id, protected, actor.Sub, FormatTime(a.CreatedAt)); err != nil {
			return fmt.Errorf("store: create attachment: %w", err)
		}
		return nil
	})
	if err != nil {
		return Attachment{}, err
	}
	return a, nil
}

// Attachments returns the receipts at target id of kind of actor, oldest
// first, or ErrNotFound.
func (s *Store) Attachments(ctx context.Context, actor Actor, kind, id string) ([]Attachment, error) {
	if _, err := attachmentTarget(ctx, s.db, actor, kind, id); err != nil {
		return nil, err
	}
	return queryAttachments(ctx, s.db, `SELECT `+attachmentColumns+` FROM attachments a
		WHERE a.owner_sub = ? AND a.target_kind = ? AND a.target_id = ? ORDER BY a.created_at, a.id`, actor.Sub, kind, id)
}

// Attachment returns receipt attID at target id of kind of actor, or
// ErrNotFound.
func (s *Store) Attachment(ctx context.Context, actor Actor, kind, id, attID string) (Attachment, error) {
	if _, err := attachmentTarget(ctx, s.db, actor, kind, id); err != nil {
		return Attachment{}, err
	}
	a, err := scanAttachment(s.db.QueryRowContext(ctx, `SELECT `+attachmentColumns+` FROM attachments a
		WHERE a.id = ? AND a.owner_sub = ? AND a.target_kind = ? AND a.target_id = ?`, attID, actor.Sub, kind, id))
	if errors.Is(err, sql.ErrNoRows) {
		return Attachment{}, ErrNotFound
	}
	if err != nil {
		return Attachment{}, fmt.Errorf("store: attachment: %w", err)
	}
	return a, nil
}

// DeleteAttachment deletes receipt attID at target id of kind of actor;
// a protected one is ErrAttachmentProtected. The content goes with
// files.Collect after the commit.
func (s *Store) DeleteAttachment(ctx context.Context, actor Actor, kind, id, attID string) error {
	return inTx(ctx, s.db, func(tx *sql.Tx) error {
		if _, err := attachmentTarget(ctx, tx, actor, kind, id); err != nil {
			return err
		}
		var protected bool
		err := tx.QueryRowContext(ctx, `SELECT protected FROM attachments WHERE id = ? AND owner_sub = ? AND target_kind = ? AND target_id = ?`,
			attID, actor.Sub, kind, id).Scan(&protected)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return fmt.Errorf("store: delete attachment: %w", err)
		}
		if protected {
			return ErrAttachmentProtected
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM attachments WHERE id = ?`, attID); err != nil {
			return attachmentError("delete attachment", err)
		}
		return nil
	})
}

// attachmentError makes the refusal of the triggers ErrAttachmentProtected.
func attachmentError(op string, err error) error {
	if strings.Contains(err.Error(), "attachment_protected") {
		return fmt.Errorf("store: %s: %w", op, ErrAttachmentProtected)
	}
	return fmt.Errorf("store: %s: %w", op, err)
}

// deleteFreeAttachments deletes the protected receipts whose movement is
// gone and no longer held by the medicine record (after /vos/erase past
// the hold, after the hold ended); the triggers allow it then.
func deleteFreeAttachments(ctx context.Context, tx *sql.Tx) error {
	_, err := tx.ExecContext(ctx, `DELETE FROM attachments WHERE protected = 1 AND target_kind = 'movement'
		AND NOT EXISTS (SELECT 1 FROM stock_movements m WHERE m.id = attachments.target_id)
		AND NOT EXISTS (SELECT 1 FROM medicine_record_holds h WHERE h.kind = 'ACQUISITION' AND h.source_id = attachments.target_id)`)
	if err != nil {
		return attachmentError("delete free attachments", err)
	}
	return nil
}

// DeleteUnreferencedBlobs returns the hashes of contents whose last
// receipt (of any keeper, protected and held ones included) went, and
// forgets them; their files may go after the commit (files.Collect).
func (s *Store) DeleteUnreferencedBlobs(ctx context.Context) ([]string, error) {
	var pending bool
	if err := s.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM attachment_orphans)`).Scan(&pending); err != nil {
		return nil, fmt.Errorf("store: unreferenced blobs: %w", err)
	}
	if !pending {
		return nil, nil
	}
	var sums []string
	err := inTx(ctx, s.db, func(tx *sql.Tx) error {
		sums = nil
		rows, err := tx.QueryContext(ctx, `SELECT o.sha256 FROM attachment_orphans o
			WHERE NOT EXISTS (SELECT 1 FROM attachments a WHERE a.sha256 = o.sha256) ORDER BY o.sha256`)
		if err != nil {
			return fmt.Errorf("store: unreferenced blobs: %w", err)
		}
		for rows.Next() {
			var sum string
			if err := rows.Scan(&sum); err != nil {
				rows.Close()
				return fmt.Errorf("store: unreferenced blobs: %w", err)
			}
			sums = append(sums, sum)
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			return fmt.Errorf("store: unreferenced blobs: %w", err)
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM attachment_orphans`); err != nil {
			return fmt.Errorf("store: unreferenced blobs: %w", err)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return sums, nil
}

// HasBlob reports whether any receipt (of any keeper) uses content sum.
func (s *Store) HasBlob(ctx context.Context, sum string) (bool, error) {
	var known bool
	if err := s.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM attachments WHERE sha256 = ?)`, sum).Scan(&known); err != nil {
		return false, fmt.Errorf("store: has blob: %w", err)
	}
	return known, nil
}

// exportAttachments returns the receipts of sub, oldest first; Held marks
// those of a movement that is gone and held by the medicine record.
func exportAttachments(ctx context.Context, q querier, sub string) ([]Attachment, error) {
	rows, err := q.QueryContext(ctx, `SELECT `+attachmentColumns+`,
		a.target_kind = 'movement' AND NOT EXISTS (SELECT 1 FROM stock_movements m WHERE m.id = a.target_id)
			AND EXISTS (SELECT 1 FROM medicine_record_holds h WHERE h.kind = 'ACQUISITION' AND h.source_id = a.target_id)
		FROM attachments a WHERE a.owner_sub = ? ORDER BY a.created_at, a.id`, sub)
	if err != nil {
		return nil, fmt.Errorf("store: export attachments: %w", err)
	}
	defer rows.Close()
	list := []Attachment{}
	for rows.Next() {
		var a Attachment
		var created string
		if err := rows.Scan(&a.ID, &a.SHA256, &a.Name, &a.Type, &a.Size, &a.TargetKind, &a.TargetID, &a.Protected, &created, &a.Held); err != nil {
			return nil, fmt.Errorf("store: export attachments: %w", err)
		}
		if a.CreatedAt, err = parseTime(created); err != nil {
			return nil, err
		}
		list = append(list, a)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: export attachments: %w", err)
	}
	return list, nil
}

// ExportAttachment returns receipt id of sub for /vos/export/files, held
// ones included, or ErrNotFound.
func (s *Store) ExportAttachment(ctx context.Context, sub, id string) (Attachment, error) {
	a, err := scanAttachment(s.db.QueryRowContext(ctx, `SELECT `+attachmentColumns+` FROM attachments a WHERE a.id = ? AND a.owner_sub = ?`, id, sub))
	if errors.Is(err, sql.ErrNoRows) {
		return Attachment{}, ErrNotFound
	}
	if err != nil {
		return Attachment{}, fmt.Errorf("store: export attachment: %w", err)
	}
	return a, nil
}
