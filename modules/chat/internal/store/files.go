package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
)

// Rules of files.
const (
	// UploadTTL is how long an upload may stay unsent (open or complete);
	// the retention deletes it afterwards.
	UploadTTL = time.Hour
	// MaxOpenUploads is the number of incomplete uploads one account may
	// have at a time.
	MaxOpenUploads = 3
	// MaxAttachments is the number of attachments of one message.
	MaxAttachments = 10
	// MaxUnsentUploads is the number of unsent uploads (open or complete)
	// one account may have at a time: enough for two messages.
	MaxUnsentUploads = 2 * MaxAttachments
)

// Errors of files; the API turns them into status codes.
var (
	ErrQuota          = errors.New("store: quota exceeded")
	ErrTooManyUploads = errors.New("store: too many open uploads")
	ErrAttachments    = errors.New("store: attachments not usable")
	ErrNotImage       = errors.New("store: attachment is no image")
	ErrIncomplete     = errors.New("store: upload is not complete")
)

// Attachment is a file of a message as members see it. Thumbnail tells
// whether a preview image exists, ThumbnailWidth and ThumbnailHeight its
// size in pixels; no hash ever leaves the module.
type Attachment struct {
	ID              int64  `json:"id"`
	Name            string `json:"name"`
	Type            string `json:"type"`
	Size            int64  `json:"size"`
	Image           bool   `json:"image"`
	Thumbnail       bool   `json:"thumbnail"`
	ThumbnailWidth  int    `json:"thumbnail_width,omitempty"`
	ThumbnailHeight int    `json:"thumbnail_height,omitempty"`
}

const attachmentColumns = `id, name, type, size, image, thumb_sha256 IS NOT NULL, thumb_width, thumb_height`

func (a *Attachment) fields() []any {
	return []any{&a.ID, &a.Name, &a.Type, &a.Size, &a.Image, &a.Thumbnail, &a.ThumbnailWidth, &a.ThumbnailHeight}
}

func scanAttachment(row scanner) (Attachment, error) {
	var a Attachment
	err := row.Scan(a.fields()...)
	return a, err
}

// withAttachments fills in the attachments of msgs (each gets a non-nil
// list). Deleted messages have none: their rows went with the deletion.
func withAttachments(ctx context.Context, q querier, msgs []Message) error {
	if len(msgs) == 0 {
		return nil
	}
	at := make(map[int64]int, len(msgs))
	args := make([]any, len(msgs))
	for i := range msgs {
		msgs[i].Attachments = []Attachment{}
		at[msgs[i].ID] = i
		args[i] = msgs[i].ID
	}
	rows, err := q.QueryContext(ctx, `SELECT message_id, `+attachmentColumns+` FROM attachments
		WHERE message_id IN (?`+strings.Repeat(", ?", len(msgs)-1)+`) ORDER BY id`, args...)
	if err != nil {
		return fmt.Errorf("store: attachments: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var mid int64
		var a Attachment
		if err := rows.Scan(append([]any{&mid}, a.fields()...)...); err != nil {
			return fmt.Errorf("store: attachments: %w", err)
		}
		if i, ok := at[mid]; ok {
			msgs[i].Attachments = append(msgs[i].Attachments, a)
		}
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("store: attachments: %w", err)
	}
	return nil
}

// usedBytes is what the files take against the quota: every stored
// content once, plus the announced size of every incomplete upload.
func usedBytes(ctx context.Context, q querier) (int64, error) {
	var used int64
	err := q.QueryRowContext(ctx, `SELECT
		(SELECT COALESCE(SUM(b.size), 0) FROM blobs b
			WHERE EXISTS (SELECT 1 FROM attachments a WHERE a.sha256 = b.sha256)
				OR EXISTS (SELECT 1 FROM attachments a WHERE a.thumb_sha256 = b.sha256))
		+ (SELECT COALESCE(SUM(size), 0) FROM attachments WHERE sha256 IS NULL)`).Scan(&used)
	if err != nil {
		return 0, fmt.Errorf("store: used bytes: %w", err)
	}
	return used, nil
}

// UsedBytes is what the files take against the quota (see usedBytes).
func (s *Store) UsedBytes(ctx context.Context) (int64, error) { return usedBytes(ctx, s.r) }

// CreateUpload reserves size bytes for an upload of subject into
// conversation conv. Check and reservation happen in the same write
// transaction, so concurrent uploads never overbook quota. Subject may
// have MaxOpenUploads incomplete and MaxUnsentUploads unsent uploads.
func (s *Store) CreateUpload(ctx context.Context, subject string, conv int64, name string, size, quota int64, now time.Time) (int64, error) {
	var id int64
	err := s.tx(ctx, func(tx *sql.Tx) error {
		if _, _, err := membership(ctx, tx, conv, subject); err != nil {
			return err
		}
		var open, unsent int
		if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FILTER (WHERE sha256 IS NULL), COUNT(*) FROM attachments
			WHERE uploader_subject = ? AND message_id IS NULL`, subject).Scan(&open, &unsent); err != nil {
			return fmt.Errorf("store: create upload: %w", err)
		}
		if open >= MaxOpenUploads || unsent >= MaxUnsentUploads {
			return ErrTooManyUploads
		}
		used, err := usedBytes(ctx, tx)
		if err != nil {
			return err
		}
		if used+size > quota {
			return ErrQuota
		}
		return tx.QueryRowContext(ctx, `INSERT INTO attachments (conversation_id, uploader_subject, name, size, created_at)
			VALUES (?, ?, ?, ?, ?) RETURNING id`, conv, subject, name, size, FormatTime(now)).Scan(&id)
	})
	return id, err
}

// Upload is an unsent upload as its uploader sees it.
type Upload struct {
	ID             int64
	ConversationID int64
	Name           string
	Size           int64
	Received       int64
	Complete       bool
	Image          bool
}

// Upload returns the unsent upload id of subject, ErrNotFound if it is
// someone else's, sent, gone, or subject left the conversation.
func (s *Store) Upload(ctx context.Context, subject string, id int64) (Upload, error) {
	u := Upload{ID: id}
	err := s.r.QueryRowContext(ctx, `SELECT a.conversation_id, a.name, a.size, a.received, a.sha256 IS NOT NULL, a.image
		FROM attachments a JOIN members m ON m.conversation_id = a.conversation_id AND m.subject = a.uploader_subject
		WHERE a.id = ? AND a.uploader_subject = ? AND a.message_id IS NULL`, id, subject).
		Scan(&u.ConversationID, &u.Name, &u.Size, &u.Received, &u.Complete, &u.Image)
	if errors.Is(err, sql.ErrNoRows) {
		return Upload{}, ErrNotFound
	}
	if err != nil {
		return Upload{}, fmt.Errorf("store: upload: %w", err)
	}
	return u, nil
}

// SetReceived moves the received bytes of an incomplete upload of subject
// from from to to; ErrNotFound if it is gone or moved meanwhile.
func (s *Store) SetReceived(ctx context.Context, subject string, id, from, to int64) error {
	return s.tx(ctx, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, `UPDATE attachments SET received = ? WHERE id = ? AND uploader_subject = ?
			AND message_id IS NULL AND sha256 IS NULL AND received = ? AND ? <= size`, to, id, subject, from, to)
		if err != nil {
			return fmt.Errorf("store: received: %w", err)
		}
		return oneRow(res)
	})
}

func oneRow(res sql.Result) error {
	n, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("store: rows affected: %w", err)
	}
	if n != 1 {
		return ErrNotFound
	}
	return nil
}

// Blob is a stored content.
type Blob struct {
	SHA256 string
	Size   int64
}

// CompleteUpload records that the content of the incomplete upload id of
// subject is blob (whose file the caller has put in place), with the
// detected media type. It returns the attachment; ErrNotFound if the
// upload is gone or not exactly blob.Size long.
func (s *Store) CompleteUpload(ctx context.Context, subject string, id int64, blob Blob, typ string, image bool, now time.Time) (Attachment, error) {
	var a Attachment
	err := s.tx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `INSERT INTO blobs (sha256, size, created_at) VALUES (?, ?, ?)
			ON CONFLICT (sha256) DO NOTHING`, blob.SHA256, blob.Size, FormatTime(now)); err != nil {
			return fmt.Errorf("store: blob: %w", err)
		}
		res, err := tx.ExecContext(ctx, `UPDATE attachments SET sha256 = ?, received = size, type = ?, image = ?
			WHERE id = ? AND uploader_subject = ? AND message_id IS NULL AND sha256 IS NULL AND size = ?`,
			blob.SHA256, typ, image, id, subject, blob.Size)
		if err != nil {
			return fmt.Errorf("store: complete upload: %w", err)
		}
		if err := oneRow(res); err != nil {
			return err
		}
		a, err = scanAttachment(tx.QueryRowContext(ctx, `SELECT `+attachmentColumns+` FROM attachments WHERE id = ?`, id))
		if err != nil {
			return fmt.Errorf("store: complete upload: %w", err)
		}
		return nil
	})
	return a, err
}

// Preview is a preview image: its content and its size in pixels.
type Preview struct {
	Blob
	Width, Height int
}

// SetThumbnail makes p the preview image of the complete, unsent image
// upload id of subject. A content no attachment uses yet counts against
// quota like an upload (ErrQuota), in the same transaction. A replaced
// preview is left to Collect.
func (s *Store) SetThumbnail(ctx context.Context, subject string, id int64, p Preview, quota int64, now time.Time) error {
	return s.tx(ctx, func(tx *sql.Tx) error {
		var complete, image bool
		err := tx.QueryRowContext(ctx, `SELECT a.sha256 IS NOT NULL, a.image FROM attachments a
			JOIN members m ON m.conversation_id = a.conversation_id AND m.subject = a.uploader_subject
			WHERE a.id = ? AND a.uploader_subject = ? AND a.message_id IS NULL`, id, subject).Scan(&complete, &image)
		switch {
		case errors.Is(err, sql.ErrNoRows):
			return ErrNotFound
		case err != nil:
			return fmt.Errorf("store: thumbnail: %w", err)
		case !complete:
			return ErrIncomplete
		case !image:
			return ErrNotImage
		}
		var counted bool
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM attachments WHERE sha256 = ?)
			OR EXISTS (SELECT 1 FROM attachments WHERE thumb_sha256 = ?)`, p.SHA256, p.SHA256).Scan(&counted); err != nil {
			return fmt.Errorf("store: thumbnail: %w", err)
		}
		if !counted {
			used, err := usedBytes(ctx, tx)
			if err != nil {
				return err
			}
			if used+p.Size > quota {
				return ErrQuota
			}
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO blobs (sha256, size, created_at) VALUES (?, ?, ?)
			ON CONFLICT (sha256) DO NOTHING`, p.SHA256, p.Size, FormatTime(now)); err != nil {
			return fmt.Errorf("store: blob: %w", err)
		}
		if _, err := tx.ExecContext(ctx, `UPDATE attachments SET thumb_sha256 = ?, thumb_width = ?, thumb_height = ? WHERE id = ?`,
			p.SHA256, p.Width, p.Height, id); err != nil {
			return fmt.Errorf("store: thumbnail: %w", err)
		}
		return nil
	})
}

// CancelUpload deletes the unsent upload id of subject; ErrNotFound if
// there is none. Its content, if no longer used, is left to Collect.
func (s *Store) CancelUpload(ctx context.Context, subject string, id int64) error {
	return s.tx(ctx, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, `DELETE FROM attachments WHERE id = ? AND uploader_subject = ? AND message_id IS NULL`, id, subject)
		if err != nil {
			return fmt.Errorf("store: cancel upload: %w", err)
		}
		return oneRow(res)
	})
}

// File is a complete attachment with where its content lies.
type File struct {
	ID     int64
	Name   string
	Type   string
	Image  bool
	Size   int64
	SHA256 string
	// Thumb is the content of the preview image, "" if there is none.
	Thumb string
}

const fileColumns = `a.id, a.name, a.type, a.image, a.size, a.sha256, COALESCE(a.thumb_sha256, '')`

func scanFile(row *sql.Row) (File, error) {
	var f File
	err := row.Scan(&f.ID, &f.Name, &f.Type, &f.Image, &f.Size, &f.SHA256, &f.Thumb)
	if errors.Is(err, sql.ErrNoRows) {
		return File{}, ErrNotFound
	}
	if err != nil {
		return File{}, fmt.Errorf("store: file: %w", err)
	}
	return f, nil
}

// File returns attachment id for subject: a sent one to the current
// members of its conversation, an unsent one only to its uploader (while
// a member). Everyone else gets ErrNotFound.
func (s *Store) File(ctx context.Context, subject string, id int64) (File, error) {
	return scanFile(s.r.QueryRowContext(ctx, `SELECT `+fileColumns+` FROM attachments a
		JOIN members m ON m.conversation_id = a.conversation_id AND m.subject = ?
		WHERE a.id = ? AND a.sha256 IS NOT NULL AND (a.message_id IS NOT NULL OR a.uploader_subject = m.subject)`, subject, id))
}

// ExportFile returns the complete attachment id if subject uploaded it
// (Art. 15), whether sent or not and whether still a member or not.
func (s *Store) ExportFile(ctx context.Context, subject string, id int64) (File, error) {
	return scanFile(s.r.QueryRowContext(ctx, `SELECT `+fileColumns+` FROM attachments a
		WHERE a.id = ? AND a.uploader_subject = ? AND a.sha256 IS NOT NULL`, id, subject))
}

// DeleteUnreferencedBlobs deletes the rows of contents no attachment
// uses any more and returns their hashes, so the caller can delete the
// files after the commit. The caller holds the lock of package files.
func (s *Store) DeleteUnreferencedBlobs(ctx context.Context) ([]string, error) {
	var out []string
	for {
		var batch []string
		err := s.tx(ctx, func(tx *sql.Tx) error {
			rows, err := tx.QueryContext(ctx, `DELETE FROM blobs WHERE sha256 IN (SELECT b.sha256 FROM blobs b
				WHERE NOT EXISTS (SELECT 1 FROM attachments a WHERE a.sha256 = b.sha256)
					AND NOT EXISTS (SELECT 1 FROM attachments a WHERE a.thumb_sha256 = b.sha256)
				LIMIT ?) RETURNING sha256`, PurgeBatch)
			if err != nil {
				return err
			}
			defer rows.Close()
			for rows.Next() {
				var sum string
				if err := rows.Scan(&sum); err != nil {
					return err
				}
				batch = append(batch, sum)
			}
			return rows.Err()
		})
		if err != nil {
			return out, fmt.Errorf("store: delete blobs: %w", err)
		}
		out = append(out, batch...)
		if len(batch) < PurgeBatch {
			return out, nil
		}
	}
}

// HasBlob reports whether a row for content sum exists.
func (s *Store) HasBlob(ctx context.Context, sum string) (bool, error) {
	var one int
	err := s.r.QueryRowContext(ctx, `SELECT 1 FROM blobs WHERE sha256 = ?`, sum).Scan(&one)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("store: blob: %w", err)
	}
	return true, nil
}

// UploadOpen reports whether upload id still waits for content.
func (s *Store) UploadOpen(ctx context.Context, id int64) (bool, error) {
	var one int
	err := s.r.QueryRowContext(ctx, `SELECT 1 FROM attachments WHERE id = ? AND sha256 IS NULL`, id).Scan(&one)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("store: upload: %w", err)
	}
	return true, nil
}

// ExportAttachment is one file the subject uploaded, without its content
// (that comes from /vos/export/files/{id}).
type ExportAttachment struct {
	ID             int64     `json:"id"`
	ConversationID int64     `json:"conversation_id"`
	MessageID      *int64    `json:"message_id"`
	Name           string    `json:"name"`
	Type           string    `json:"type"`
	Size           int64     `json:"size"`
	Image          bool      `json:"image"`
	Complete       bool      `json:"complete"`
	CreatedAt      time.Time `json:"created_at"`
}

func exportAttachments(ctx context.Context, tx *sql.Tx, subject string) ([]ExportAttachment, error) {
	rows, err := tx.QueryContext(ctx, `SELECT id, conversation_id, message_id, name, type, size, image, sha256 IS NOT NULL, created_at
		FROM attachments WHERE uploader_subject = ? ORDER BY id`, subject)
	if err != nil {
		return nil, fmt.Errorf("store: export attachments: %w", err)
	}
	defer rows.Close()
	out := []ExportAttachment{}
	for rows.Next() {
		var a ExportAttachment
		var mid sql.NullInt64
		var created string
		if err := rows.Scan(&a.ID, &a.ConversationID, &mid, &a.Name, &a.Type, &a.Size, &a.Image, &a.Complete, &created); err != nil {
			return nil, fmt.Errorf("store: export attachments: %w", err)
		}
		if mid.Valid {
			a.MessageID = &mid.Int64
		}
		if a.CreatedAt, err = ParseTime(created); err != nil {
			return nil, fmt.Errorf("store: export attachments: %w", err)
		}
		out = append(out, a)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: export attachments: %w", err)
	}
	return out, nil
}

// attach links attachments ids to the new message mid of author in
// conversation conv: each must be author's own, complete, unsent and of
// that conversation, and appear once.
func attach(ctx context.Context, tx *sql.Tx, author string, conv, mid int64, ids []int64) error {
	seen := make(map[int64]bool, len(ids))
	for _, id := range ids {
		if seen[id] {
			return ErrAttachments
		}
		seen[id] = true
		res, err := tx.ExecContext(ctx, `UPDATE attachments SET message_id = ? WHERE id = ? AND conversation_id = ?
			AND uploader_subject = ? AND message_id IS NULL AND sha256 IS NOT NULL`, mid, id, conv, author)
		if err != nil {
			return fmt.Errorf("store: attach: %w", err)
		}
		if err := oneRow(res); err != nil {
			return ErrAttachments
		}
	}
	return nil
}
