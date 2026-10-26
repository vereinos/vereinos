package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"time"
)

// Message is a message; a deleted one keeps its row with an empty body.
type Message struct {
	ID             int64      `json:"id"`
	ConversationID int64      `json:"conversation_id"`
	Author         *string    `json:"author"` // nil once the author was erased
	Body           string     `json:"body"`
	ReplyTo        *int64     `json:"reply_to"`
	EditedAt       *time.Time `json:"edited_at"`
	DeletedAt      *time.Time `json:"deleted_at"`
	CreatedAt      time.Time  `json:"created_at"`
	// Attachments in the order they were uploaded; empty, never nil, once
	// loaded (none after a deletion).
	Attachments []Attachment `json:"attachments"`
}

const messageColumns = `id, conversation_id, author_subject, body, reply_to, edited_at, deleted_at, created_at`

type scanner interface{ Scan(dest ...any) error }

func scanMessage(row scanner) (Message, error) {
	var m Message
	var author, edited, deleted sql.NullString
	var replyTo sql.NullInt64
	var created string
	if err := row.Scan(&m.ID, &m.ConversationID, &author, &m.Body, &replyTo, &edited, &deleted, &created); err != nil {
		return Message{}, err
	}
	if author.Valid {
		m.Author = &author.String
	}
	if replyTo.Valid {
		m.ReplyTo = &replyTo.Int64
	}
	var err error
	if m.CreatedAt, err = ParseTime(created); err != nil {
		return Message{}, err
	}
	for _, p := range []struct {
		src sql.NullString
		dst **time.Time
	}{{edited, &m.EditedAt}, {deleted, &m.DeletedAt}} {
		if p.src.Valid {
			t, err := ParseTime(p.src.String)
			if err != nil {
				return Message{}, err
			}
			*p.dst = &t
		}
	}
	return m, nil
}

func loadMessage(ctx context.Context, q querier, id int64) (Message, error) {
	m, err := scanMessage(q.QueryRowContext(ctx, `SELECT `+messageColumns+` FROM messages WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return Message{}, ErrNotFound
	}
	if err != nil {
		return Message{}, fmt.Errorf("store: message: %w", err)
	}
	one := []Message{m}
	if err := withAttachments(ctx, q, one); err != nil {
		return Message{}, err
	}
	return one[0], nil
}

// Page selects messages: the ones after After (exclusive; 0 = from the
// start), else the ones before Before (exclusive, 0 = unset), else the
// newest. Limit bounds the count.
type Page struct {
	After  *int64
	Before int64
	Limit  int
}

// Messages returns a page of conversation id for member subject, oldest
// first.
func (s *Store) Messages(ctx context.Context, subject string, id int64, p Page) ([]Message, error) {
	tx, err := s.r.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return nil, fmt.Errorf("store: messages: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	if _, _, err := membership(ctx, tx, id, subject); err != nil {
		return nil, err
	}
	var rows *sql.Rows
	switch {
	case p.After != nil:
		rows, err = tx.QueryContext(ctx, `SELECT `+messageColumns+` FROM messages WHERE conversation_id = ? AND id > ? ORDER BY id LIMIT ?`, id, *p.After, p.Limit)
	case p.Before > 0:
		rows, err = tx.QueryContext(ctx, `SELECT `+messageColumns+` FROM messages WHERE conversation_id = ? AND id < ? ORDER BY id DESC LIMIT ?`, id, p.Before, p.Limit)
	default:
		rows, err = tx.QueryContext(ctx, `SELECT `+messageColumns+` FROM messages WHERE conversation_id = ? ORDER BY id DESC LIMIT ?`, id, p.Limit)
	}
	if err != nil {
		return nil, fmt.Errorf("store: messages: %w", err)
	}
	defer rows.Close()
	out := []Message{}
	for rows.Next() {
		m, err := scanMessage(rows)
		if err != nil {
			return nil, fmt.Errorf("store: messages: %w", err)
		}
		out = append(out, m)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: messages: %w", err)
	}
	rows.Close()
	if p.After == nil {
		slices.Reverse(out)
	}
	if err := withAttachments(ctx, tx, out); err != nil {
		return nil, err
	}
	return out, nil
}

// PostMessage adds a message of author to conversation id. replyTo (0 =
// none) must be a message of the same conversation; attachments must be
// author's own complete, unsent uploads into that conversation
// (ErrAttachments otherwise). It returns the message and the members to
// tell.
func (s *Store) PostMessage(ctx context.Context, author string, id int64, body string, replyTo int64, now time.Time, attachments ...int64) (Message, []string, error) {
	var m Message
	var to []string
	err := s.tx(ctx, func(tx *sql.Tx) error {
		if _, _, err := membership(ctx, tx, id, author); err != nil {
			return err
		}
		var reply any
		if replyTo != 0 {
			var conv int64
			err := tx.QueryRowContext(ctx, `SELECT conversation_id FROM messages WHERE id = ?`, replyTo).Scan(&conv)
			if errors.Is(err, sql.ErrNoRows) || (err == nil && conv != id) {
				return ErrReplyTo
			}
			if err != nil {
				return fmt.Errorf("store: post message: %w", err)
			}
			reply = replyTo
		}
		var mid int64
		if err := tx.QueryRowContext(ctx, `INSERT INTO messages (conversation_id, author_subject, body, reply_to, created_at)
			VALUES (?, ?, ?, ?, ?) RETURNING id`, id, author, body, reply, FormatTime(now)).Scan(&mid); err != nil {
			return fmt.Errorf("store: post message: %w", err)
		}
		if err := attach(ctx, tx, author, id, mid, attachments); err != nil {
			return err
		}
		var err error
		if m, err = loadMessage(ctx, tx, mid); err != nil {
			return err
		}
		to, err = recipients(ctx, tx, id)
		return err
	})
	return m, to, err
}

// ownMessage loads message id for author: ErrNotFound if author cannot
// see it, ErrForbidden if it is someone else's.
func ownMessage(ctx context.Context, tx *sql.Tx, author string, id int64) (Message, error) {
	m, err := loadMessage(ctx, tx, id)
	if err != nil {
		return Message{}, err
	}
	if _, _, err := membership(ctx, tx, m.ConversationID, author); err != nil {
		return Message{}, err
	}
	if m.Author == nil || *m.Author != author {
		return Message{}, ErrForbidden
	}
	return m, nil
}

// EditMessage replaces the body of an own, not deleted message.
func (s *Store) EditMessage(ctx context.Context, author string, id int64, body string, now time.Time) (Message, []string, error) {
	var m Message
	var to []string
	err := s.tx(ctx, func(tx *sql.Tx) error {
		old, err := ownMessage(ctx, tx, author, id)
		if err != nil {
			return err
		}
		if old.DeletedAt != nil {
			return ErrDeleted
		}
		if _, err := tx.ExecContext(ctx, `UPDATE messages SET body = ?, edited_at = ? WHERE id = ?`, body, FormatTime(now), id); err != nil {
			return fmt.Errorf("store: edit message: %w", err)
		}
		if m, err = loadMessage(ctx, tx, id); err != nil {
			return err
		}
		to, err = recipients(ctx, tx, m.ConversationID)
		return err
	})
	return m, to, err
}

// DeleteMessage empties an own message and marks it deleted; the row stays
// as placeholder, its attachments go (their contents are left to the
// caller's Collect). Deleting again changes nothing (changed = false).
func (s *Store) DeleteMessage(ctx context.Context, author string, id int64, now time.Time) (m Message, to []string, changed bool, err error) {
	err = s.tx(ctx, func(tx *sql.Tx) error {
		old, err := ownMessage(ctx, tx, author, id)
		if err != nil {
			return err
		}
		if old.DeletedAt == nil {
			if _, err := tx.ExecContext(ctx, `UPDATE messages SET body = '', deleted_at = ? WHERE id = ?`, FormatTime(now), id); err != nil {
				return fmt.Errorf("store: delete message: %w", err)
			}
			if _, err := tx.ExecContext(ctx, `DELETE FROM attachments WHERE message_id = ?`, id); err != nil {
				return fmt.Errorf("store: delete message: %w", err)
			}
			changed = true
		}
		if m, err = loadMessage(ctx, tx, id); err != nil {
			return err
		}
		to, err = recipients(ctx, tx, m.ConversationID)
		return err
	})
	return m, to, changed, err
}

// ReadState is the read pointer of a member.
type ReadState struct {
	ConversationID    int64 `json:"conversation_id"`
	LastReadMessageID int64 `json:"last_read_message_id"`
	Unread            int   `json:"unread"`
}

// MarkRead moves the read pointer of subject in conversation id forward
// to messageID (at most to the newest message), never back.
func (s *Store) MarkRead(ctx context.Context, subject string, id, messageID int64) (st ReadState, changed bool, err error) {
	err = s.tx(ctx, func(tx *sql.Tx) error {
		if _, _, err := membership(ctx, tx, id, subject); err != nil {
			return err
		}
		res, err := tx.ExecContext(ctx, `UPDATE members SET last_read_message_id =
				MIN(?, (SELECT COALESCE(MAX(id), 0) FROM messages WHERE conversation_id = ?))
			WHERE conversation_id = ? AND subject = ?
				AND last_read_message_id < MIN(?, (SELECT COALESCE(MAX(id), 0) FROM messages WHERE conversation_id = ?))`,
			messageID, id, id, subject, messageID, id)
		if err != nil {
			return fmt.Errorf("store: mark read: %w", err)
		}
		n, err := res.RowsAffected()
		if err != nil {
			return fmt.Errorf("store: mark read: %w", err)
		}
		changed = n == 1
		st.ConversationID = id
		return tx.QueryRowContext(ctx, `SELECT me.last_read_message_id,
				(SELECT COUNT(*) FROM messages u WHERE u.conversation_id = me.conversation_id AND u.id > me.last_read_message_id
					AND u.deleted_at IS NULL AND u.author_subject IS NOT me.subject)
			FROM members me WHERE me.conversation_id = ? AND me.subject = ?`, id, subject).Scan(&st.LastReadMessageID, &st.Unread)
	})
	return st, changed, err
}
