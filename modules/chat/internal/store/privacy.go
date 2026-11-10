package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

// Export is everything the module stores about one subject (Art. 15).
type Export struct {
	Account     *ExportAccount     `json:"account"`
	Memberships []ExportMembership `json:"memberships"`
	Messages    []ExportMessage    `json:"messages"`
	Sessions    []ExportSession    `json:"sessions"`
	// Attachments are the files the subject uploaded, metadata only.
	Attachments []ExportAttachment `json:"attachments"`
}

// NewExport returns an export with empty lists, nothing stored.
func NewExport() Export {
	return Export{
		Memberships: []ExportMembership{}, Messages: []ExportMessage{}, Sessions: []ExportSession{},
		Attachments: []ExportAttachment{},
	}
}

// ExportSession is one running browser session, without its token hash.
type ExportSession struct {
	CreatedAt time.Time `json:"created_at"`
	ExpiresAt time.Time `json:"expires_at"`
}

// ExportAccount holds the times of first and last sign-in.
type ExportAccount struct {
	FirstSeen time.Time `json:"first_seen"`
	LastSeen  time.Time `json:"last_seen"`
}

// ExportMembership is one conversation of the subject.
type ExportMembership struct {
	ConversationID int64  `json:"conversation_id"`
	Kind           string `json:"kind"`
	Name           string `json:"name,omitempty"`
	Role           string `json:"role"`
	// GroupRole is the ID of the club role a role group is bound to; nil
	// for other groups and direct conversations.
	GroupRole *string   `json:"group_role"`
	JoinedAt  time.Time `json:"joined_at"`
	// LastReadMessageID is the read pointer, 0 if nothing was read.
	LastReadMessageID int64 `json:"last_read_message_id"`
	Muted             bool  `json:"muted"`
	// NotifiedAt is when the person was last told of a new message here.
	NotifiedAt *time.Time `json:"notified_at"`
}

// ExportMessage is one message the subject wrote.
type ExportMessage struct {
	ID             int64      `json:"id"`
	ConversationID int64      `json:"conversation_id"`
	Body           string     `json:"body"`
	ReplyTo        *int64     `json:"reply_to"`
	CreatedAt      time.Time  `json:"created_at"`
	EditedAt       *time.Time `json:"edited_at"`
	DeletedAt      *time.Time `json:"deleted_at"`
}

// Export collects the data of subject: the account; the memberships with
// the role a group is bound to, read pointer, muting and the time of the
// last notice; the own messages (nothing written by others); the
// sessions; and the metadata of the own uploads.
func (s *Store) Export(ctx context.Context, subject string) (Export, error) {
	out := NewExport()
	tx, err := s.r.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return Export{}, fmt.Errorf("store: export: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	var first, last string
	switch err := tx.QueryRowContext(ctx, `SELECT first_seen, last_seen FROM accounts WHERE subject = ?`, subject).Scan(&first, &last); err {
	case nil:
		a := &ExportAccount{}
		if a.FirstSeen, err = ParseTime(first); err != nil {
			return Export{}, fmt.Errorf("store: export: %w", err)
		}
		if a.LastSeen, err = ParseTime(last); err != nil {
			return Export{}, fmt.Errorf("store: export: %w", err)
		}
		out.Account = a
	case sql.ErrNoRows:
	default:
		return Export{}, fmt.Errorf("store: export: %w", err)
	}

	rows, err := tx.QueryContext(ctx, `SELECT c.id, c.kind, c.name, m.role, c.role_id, m.joined_at, m.last_read_message_id, m.muted, m.notified_at FROM members m
		JOIN conversations c ON c.id = m.conversation_id WHERE m.subject = ? ORDER BY c.id`, subject)
	if err != nil {
		return Export{}, fmt.Errorf("store: export: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var m ExportMembership
		var joined string
		var notified, groupRole sql.NullString
		if err := rows.Scan(&m.ConversationID, &m.Kind, &m.Name, &m.Role, &groupRole, &joined, &m.LastReadMessageID, &m.Muted, &notified); err != nil {
			return Export{}, fmt.Errorf("store: export: %w", err)
		}
		if m.JoinedAt, err = ParseTime(joined); err != nil {
			return Export{}, fmt.Errorf("store: export: %w", err)
		}
		if notified.Valid {
			t, err := ParseTime(notified.String)
			if err != nil {
				return Export{}, fmt.Errorf("store: export: %w", err)
			}
			m.NotifiedAt = &t
		}
		if m.Kind != KindGroup {
			m.Name = ""
		} else if groupRole.Valid {
			m.GroupRole = &groupRole.String
		}
		out.Memberships = append(out.Memberships, m)
	}
	if err := rows.Err(); err != nil {
		return Export{}, fmt.Errorf("store: export: %w", err)
	}
	rows.Close()

	mrows, err := tx.QueryContext(ctx, `SELECT `+messageColumns+` FROM messages WHERE author_subject = ? ORDER BY id`, subject)
	if err != nil {
		return Export{}, fmt.Errorf("store: export: %w", err)
	}
	defer mrows.Close()
	for mrows.Next() {
		m, err := scanMessage(mrows)
		if err != nil {
			return Export{}, fmt.Errorf("store: export: %w", err)
		}
		out.Messages = append(out.Messages, ExportMessage{
			ID: m.ID, ConversationID: m.ConversationID, Body: m.Body, ReplyTo: m.ReplyTo,
			CreatedAt: m.CreatedAt, EditedAt: m.EditedAt, DeletedAt: m.DeletedAt,
		})
	}
	if err := mrows.Err(); err != nil {
		return Export{}, fmt.Errorf("store: export: %w", err)
	}
	mrows.Close()

	srows, err := tx.QueryContext(ctx, `SELECT created_at, expires_at FROM sessions WHERE subject = ? ORDER BY created_at, expires_at`, subject)
	if err != nil {
		return Export{}, fmt.Errorf("store: export: %w", err)
	}
	defer srows.Close()
	for srows.Next() {
		var created, expires string
		if err := srows.Scan(&created, &expires); err != nil {
			return Export{}, fmt.Errorf("store: export: %w", err)
		}
		var se ExportSession
		if se.CreatedAt, err = ParseTime(created); err != nil {
			return Export{}, fmt.Errorf("store: export: %w", err)
		}
		if se.ExpiresAt, err = ParseTime(expires); err != nil {
			return Export{}, fmt.Errorf("store: export: %w", err)
		}
		out.Sessions = append(out.Sessions, se)
	}
	if err := srows.Err(); err != nil {
		return Export{}, fmt.Errorf("store: export: %w", err)
	}
	srows.Close()
	if out.Attachments, err = exportAttachments(ctx, tx, subject); err != nil {
		return Export{}, err
	}
	return out, nil
}

// Erasure tells the API what changed for the others.
type Erasure struct {
	// Messages emptied in conversations that still exist, with the
	// members to tell per conversation.
	Messages   []Message
	Recipients map[int64][]string
	// Conversations the subject left that still exist.
	Updated []Conversation
	// Uploads of the subject that were still incomplete; their temporary
	// files are the caller's to delete.
	Uploads []int64
}

// Erase removes the data of subject (Art. 17) in one transaction: own
// uploads and attachments go (their contents are left to the caller's
// Collect), own messages lose body and author and stay as placeholders,
// memberships go
// (with hand-over of the lead, empty conversations are deleted), then
// direct keys, account and sessions. A TRUNCATE checkpoint follows, so no
// copy stays in the WAL. Unknown subjects change nothing.
//
// If the checkpoint fails after the commit, Erase returns the Erasure
// together with the error: the data is gone from the tables, and the
// caller must still end streams and tell the others.
func (s *Store) Erase(ctx context.Context, subject string, now time.Time) (Erasure, error) {
	out := Erasure{Recipients: map[int64][]string{}}
	err := s.tx(ctx, func(tx *sql.Tx) error {
		arows, err := tx.QueryContext(ctx, `DELETE FROM attachments WHERE uploader_subject = ? RETURNING id, sha256 IS NULL`, subject)
		if err != nil {
			return fmt.Errorf("store: erase attachments: %w", err)
		}
		for arows.Next() {
			var id int64
			var open bool
			if err := arows.Scan(&id, &open); err != nil {
				arows.Close()
				return fmt.Errorf("store: erase attachments: %w", err)
			}
			if open {
				out.Uploads = append(out.Uploads, id)
			}
		}
		arows.Close()
		if err := arows.Err(); err != nil {
			return fmt.Errorf("store: erase attachments: %w", err)
		}

		rows, err := tx.QueryContext(ctx, `UPDATE messages SET body = '', author_subject = NULL, deleted_at = COALESCE(deleted_at, ?)
			WHERE author_subject = ? RETURNING id`, FormatTime(now), subject)
		if err != nil {
			return fmt.Errorf("store: erase messages: %w", err)
		}
		var ids []int64
		for rows.Next() {
			var id int64
			if err := rows.Scan(&id); err != nil {
				rows.Close()
				return fmt.Errorf("store: erase messages: %w", err)
			}
			ids = append(ids, id)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return fmt.Errorf("store: erase messages: %w", err)
		}

		crow, err := tx.QueryContext(ctx, `SELECT conversation_id FROM members WHERE subject = ?`, subject)
		if err != nil {
			return fmt.Errorf("store: erase memberships: %w", err)
		}
		var convs []int64
		for crow.Next() {
			var id int64
			if err := crow.Scan(&id); err != nil {
				crow.Close()
				return fmt.Errorf("store: erase memberships: %w", err)
			}
			convs = append(convs, id)
		}
		crow.Close()
		if err := crow.Err(); err != nil {
			return fmt.Errorf("store: erase memberships: %w", err)
		}
		for _, id := range convs {
			deleted, err := removeMembership(ctx, tx, id, subject)
			if err != nil {
				return err
			}
			if !deleted {
				c, err := loadConversation(ctx, tx, id)
				if err != nil {
					return err
				}
				out.Updated = append(out.Updated, c)
			}
		}

		for _, id := range ids {
			m, err := loadMessage(ctx, tx, id)
			if errors.Is(err, ErrNotFound) {
				continue // went with its conversation
			}
			if err != nil {
				return err
			}
			if _, ok := out.Recipients[m.ConversationID]; !ok {
				to, err := recipients(ctx, tx, m.ConversationID)
				if err != nil {
					return err
				}
				out.Recipients[m.ConversationID] = to
			}
			out.Messages = append(out.Messages, m)
		}

		for _, q := range []string{
			`UPDATE conversations SET direct_key = NULL
				WHERE kind = 'direct' AND instr(char(10) || direct_key || char(10), char(10) || ? || char(10)) > 0`,
			`DELETE FROM sessions WHERE subject = ?`,
			`DELETE FROM accounts WHERE subject = ?`,
		} {
			if _, err := tx.ExecContext(ctx, q, subject); err != nil {
				return fmt.Errorf("store: erase: %w", err)
			}
		}
		return nil
	})
	if err != nil {
		return Erasure{}, err
	}
	if err := s.Checkpoint(ctx); err != nil {
		return out, err
	}
	return out, nil
}

// PurgeCounts tells how many rows the retention deleted.
type PurgeCounts struct {
	Messages, Uploads, Conversations, Sessions, LoginStates, Accounts int64
}

// Total is the sum of all counts.
func (c PurgeCounts) Total() int64 {
	return c.Messages + c.Uploads + c.Conversations + c.Sessions + c.LoginStates + c.Accounts
}

// PurgeBatch is the number of rows one delete statement takes; between
// two batches other writers get their turn.
const PurgeBatch = 1000

// Purge applies the retention: messages older than retention go with
// their attachments (a reply_to may then point nowhere), uploads unsent
// for UploadTTL, conversations without members or
// without messages and older than retention, expired sessions and sign-in
// states, and accounts without conversation whose last sign-in is older
// than retention. A TRUNCATE checkpoint follows if anything was deleted.
// Contents no longer used are left to the caller's Collect.
func (s *Store) Purge(ctx context.Context, now time.Time, retention time.Duration) (PurgeCounts, error) {
	n := FormatTime(now)
	cutoff := FormatTime(now.Add(-retention))
	var c PurgeCounts
	steps := []struct {
		count *int64
		query string
		arg   string
	}{
		{&c.Messages, `DELETE FROM messages WHERE id IN (SELECT id FROM messages WHERE created_at < ? LIMIT ?)`, cutoff},
		{&c.Uploads, `DELETE FROM attachments WHERE id IN (SELECT id FROM attachments
			WHERE message_id IS NULL AND created_at < ? LIMIT ?)`, FormatTime(now.Add(-UploadTTL))},
		{&c.Conversations, `DELETE FROM conversations WHERE id IN (SELECT c.id FROM conversations c
			WHERE NOT EXISTS (SELECT 1 FROM members m WHERE m.conversation_id = c.id)
				OR (c.created_at < ?1 AND NOT EXISTS (SELECT 1 FROM messages x WHERE x.conversation_id = c.id))
			LIMIT ?2)`, cutoff},
		{&c.Sessions, `DELETE FROM sessions WHERE token_hash IN (SELECT token_hash FROM sessions WHERE expires_at <= ? LIMIT ?)`, n},
		{&c.LoginStates, `DELETE FROM login_states WHERE state_hash IN (SELECT state_hash FROM login_states WHERE expires_at <= ? LIMIT ?)`, n},
		{&c.Accounts, `DELETE FROM accounts WHERE subject IN (SELECT a.subject FROM accounts a
			WHERE a.last_seen < ? AND NOT EXISTS (SELECT 1 FROM members m WHERE m.subject = a.subject) LIMIT ?)`, cutoff},
	}
	for _, st := range steps {
		for {
			var affected int64
			err := s.tx(ctx, func(tx *sql.Tx) error {
				res, err := tx.ExecContext(ctx, st.query, st.arg, PurgeBatch)
				if err != nil {
					return err
				}
				affected, err = res.RowsAffected()
				return err
			})
			if err != nil {
				return c, fmt.Errorf("store: purge: %w", err)
			}
			*st.count += affected
			if affected < PurgeBatch {
				break
			}
			if err := ctx.Err(); err != nil {
				return c, err
			}
		}
	}
	if c.Total() > 0 {
		if err := s.Checkpoint(ctx); err != nil {
			return c, err
		}
	}
	return c, nil
}
