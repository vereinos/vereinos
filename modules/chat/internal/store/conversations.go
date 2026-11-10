package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"time"
)

// Errors of the chat rules; the API turns them into status codes.
var (
	ErrForbidden      = errors.New("store: not allowed")
	ErrUnknownSubject = errors.New("store: unknown subject")
	ErrSelf           = errors.New("store: conversation with oneself")
	ErrNotGroup       = errors.New("store: not a group")
	ErrReplyTo        = errors.New("store: reply_to not in this conversation")
	ErrDeleted        = errors.New("store: message is deleted")
	ErrNotMember      = errors.New("store: not a member")
)

// Kinds and roles.
const (
	KindDirect = "direct"
	KindGroup  = "group"
	RoleLead   = "lead"
	RoleMember = "member"
)

// Member is one member of a conversation.
type Member struct {
	Subject string `json:"subject"`
	Role    string `json:"role"`
}

// Conversation is a conversation with its members, oldest first.
type Conversation struct {
	ID          int64     `json:"id"`
	Kind        string    `json:"kind"`
	Name        string    `json:"name"`
	Description string    `json:"description"`
	CreatedAt   time.Time `json:"created_at"`
	// Role is the ID of the core role whose holders are the members of
	// this group; nil for a normal group or a direct conversation.
	Role    *string  `json:"role"`
	Members []Member `json:"members"`
}

// Subjects returns the subjects of the members.
func (c Conversation) Subjects() []string {
	out := make([]string, len(c.Members))
	for i, m := range c.Members {
		out[i] = m.Subject
	}
	return out
}

// LastMessage points to the newest message of a conversation.
type LastMessage struct {
	ID        int64     `json:"id"`
	CreatedAt time.Time `json:"created_at"`
}

// Summary is a conversation as one member sees it in the list.
type Summary struct {
	Conversation
	LastMessage       *LastMessage `json:"last_message"`
	LastReadMessageID int64        `json:"last_read_message_id"`
	Unread            int          `json:"unread"`
	// Muted: the member hears nothing of the conversation (no notices).
	Muted bool `json:"muted"`
}

type querier interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

// directKey is the key of the direct conversation of a and b.
func directKey(a, b string) string {
	if b < a {
		a, b = b, a
	}
	return a + "\n" + b
}

// membership returns the role of subject in conversation id, ErrNotFound
// if subject is no member (or the conversation does not exist).
func membership(ctx context.Context, q querier, id int64, subject string) (role, kind string, err error) {
	err = q.QueryRowContext(ctx, `SELECT m.role, c.kind FROM members m JOIN conversations c ON c.id = m.conversation_id
		WHERE m.conversation_id = ? AND m.subject = ?`, id, subject).Scan(&role, &kind)
	if errors.Is(err, sql.ErrNoRows) {
		return "", "", ErrNotFound
	}
	if err != nil {
		return "", "", fmt.Errorf("store: membership: %w", err)
	}
	return role, kind, nil
}

// Accounts says what happens to a subject being added that has no row in
// accounts yet.
type Accounts int

const (
	// KnownOnly refuses it with ErrUnknownSubject: only people who signed
	// in once can be added (part 1, and whenever the directory of the core
	// is not available).
	KnownOnly Accounts = iota
	// CreateMissing creates the row (first_seen = last_seen = now), which
	// the foreign key of members needs. The caller has checked the subject
	// against the directory of the core.
	CreateMissing
)

// ensureAccount makes sure subject has an account row, after mode.
func ensureAccount(ctx context.Context, tx *sql.Tx, subject string, mode Accounts, now time.Time) error {
	if mode == CreateMissing {
		n := FormatTime(now)
		if _, err := tx.ExecContext(ctx, `INSERT INTO accounts (subject, first_seen, last_seen) VALUES (?, ?, ?)
			ON CONFLICT (subject) DO NOTHING`, subject, n, n); err != nil {
			return fmt.Errorf("store: account: %w", err)
		}
		return nil
	}
	ok, err := accountExists(ctx, tx, subject)
	if err != nil {
		return err
	}
	if !ok {
		return ErrUnknownSubject
	}
	return nil
}

func accountExists(ctx context.Context, q querier, subject string) (bool, error) {
	var one int
	err := q.QueryRowContext(ctx, `SELECT 1 FROM accounts WHERE subject = ?`, subject).Scan(&one)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("store: account: %w", err)
	}
	return true, nil
}

// loadConversation reads conversation id with its members.
func loadConversation(ctx context.Context, q querier, id int64) (Conversation, error) {
	var c Conversation
	var created string
	var role sql.NullString
	err := q.QueryRowContext(ctx, `SELECT id, kind, name, description, created_at, role_id FROM conversations WHERE id = ?`, id).
		Scan(&c.ID, &c.Kind, &c.Name, &c.Description, &created, &role)
	if errors.Is(err, sql.ErrNoRows) {
		return Conversation{}, ErrNotFound
	}
	if err != nil {
		return Conversation{}, fmt.Errorf("store: conversation: %w", err)
	}
	if c.CreatedAt, err = ParseTime(created); err != nil {
		return Conversation{}, fmt.Errorf("store: conversation: %w", err)
	}
	c.Role = nullString(role)
	rows, err := q.QueryContext(ctx, `SELECT subject, role FROM members WHERE conversation_id = ? ORDER BY joined_at, rowid`, id)
	if err != nil {
		return Conversation{}, fmt.Errorf("store: members: %w", err)
	}
	defer rows.Close()
	c.Members = []Member{}
	for rows.Next() {
		var m Member
		if err := rows.Scan(&m.Subject, &m.Role); err != nil {
			return Conversation{}, fmt.Errorf("store: members: %w", err)
		}
		c.Members = append(c.Members, m)
	}
	if err := rows.Err(); err != nil {
		return Conversation{}, fmt.Errorf("store: members: %w", err)
	}
	return c, nil
}

func addMember(ctx context.Context, tx *sql.Tx, id int64, subject, role string, now time.Time) (bool, error) {
	res, err := tx.ExecContext(ctx, `INSERT INTO members (conversation_id, subject, role, joined_at) VALUES (?, ?, ?, ?)
		ON CONFLICT DO NOTHING`, id, subject, role, FormatTime(now))
	if err != nil {
		return false, fmt.Errorf("store: add member: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("store: add member: %w", err)
	}
	return n == 1, nil
}

// removeMembership removes subject from conversation id. If a group loses
// its last lead, the member present longest becomes lead; a conversation
// without members is deleted with its messages (deleted = true).
func removeMembership(ctx context.Context, tx *sql.Tx, id int64, subject string) (deleted bool, err error) {
	if _, err := tx.ExecContext(ctx, `DELETE FROM members WHERE conversation_id = ? AND subject = ?`, id, subject); err != nil {
		return false, fmt.Errorf("store: remove member: %w", err)
	}
	var left, leads int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*), COUNT(*) FILTER (WHERE role = 'lead') FROM members WHERE conversation_id = ?`, id).
		Scan(&left, &leads); err != nil {
		return false, fmt.Errorf("store: remove member: %w", err)
	}
	if left == 0 {
		if _, err := tx.ExecContext(ctx, `DELETE FROM conversations WHERE id = ?`, id); err != nil {
			return false, fmt.Errorf("store: delete conversation: %w", err)
		}
		return true, nil
	}
	if leads == 0 {
		_, err := tx.ExecContext(ctx, `UPDATE members SET role = 'lead' WHERE rowid = (
			SELECT m.rowid FROM members m JOIN conversations c ON c.id = m.conversation_id
			WHERE m.conversation_id = ? AND c.kind = 'group' ORDER BY m.joined_at, m.rowid LIMIT 1)`, id)
		if err != nil {
			return false, fmt.Errorf("store: hand over lead: %w", err)
		}
	}
	return false, nil
}

// CreateDirect returns the direct conversation of a and b, created if it
// does not exist (created = true). If one of the two had left it, they are
// back in (changed = true). mode decides about b without account.
func (s *Store) CreateDirect(ctx context.Context, a, b string, now time.Time, mode Accounts) (c Conversation, created, changed bool, err error) {
	if a == b {
		return Conversation{}, false, false, ErrSelf
	}
	err = s.tx(ctx, func(tx *sql.Tx) error {
		if err := ensureAccount(ctx, tx, b, mode, now); err != nil {
			return err
		}
		var id int64
		err = tx.QueryRowContext(ctx, `INSERT INTO conversations (kind, direct_key, created_at) VALUES ('direct', ?, ?)
			ON CONFLICT (direct_key) DO NOTHING RETURNING id`, directKey(a, b), FormatTime(now)).Scan(&id)
		switch {
		case err == nil:
			created = true
		case errors.Is(err, sql.ErrNoRows):
			if err := tx.QueryRowContext(ctx, `SELECT id FROM conversations WHERE direct_key = ?`, directKey(a, b)).Scan(&id); err != nil {
				return fmt.Errorf("store: direct conversation: %w", err)
			}
		default:
			return fmt.Errorf("store: direct conversation: %w", err)
		}
		for _, subject := range []string{a, b} {
			added, err := addMember(ctx, tx, id, subject, RoleMember, now)
			if err != nil {
				return err
			}
			changed = changed || added
		}
		c, err = loadConversation(ctx, tx, id)
		return err
	})
	return c, created, changed, err
}

// CreateGroup creates a group led by creator, with members as members;
// mode decides about members without account.
func (s *Store) CreateGroup(ctx context.Context, creator, name, description string, members []string, now time.Time, mode Accounts) (Conversation, error) {
	var c Conversation
	err := s.tx(ctx, func(tx *sql.Tx) error {
		var id int64
		if err := tx.QueryRowContext(ctx, `INSERT INTO conversations (kind, name, description, created_at) VALUES ('group', ?, ?, ?) RETURNING id`,
			name, description, FormatTime(now)).Scan(&id); err != nil {
			return fmt.Errorf("store: create group: %w", err)
		}
		if _, err := addMember(ctx, tx, id, creator, RoleLead, now); err != nil {
			return err
		}
		for _, m := range members {
			if m == creator {
				continue
			}
			if err := ensureAccount(ctx, tx, m, mode, now); err != nil {
				return err
			}
			if _, err := addMember(ctx, tx, id, m, RoleMember, now); err != nil {
				return err
			}
		}
		var err error
		c, err = loadConversation(ctx, tx, id)
		return err
	})
	return c, err
}

// UpdateGroup changes name and/or description; only a lead may.
func (s *Store) UpdateGroup(ctx context.Context, actor string, id int64, name, description *string) (Conversation, error) {
	var c Conversation
	err := s.tx(ctx, func(tx *sql.Tx) error {
		if err := mayLead(ctx, tx, id, actor); err != nil {
			return err
		}
		if name != nil {
			if _, err := tx.ExecContext(ctx, `UPDATE conversations SET name = ? WHERE id = ?`, *name, id); err != nil {
				return fmt.Errorf("store: update group: %w", err)
			}
		}
		if description != nil {
			if _, err := tx.ExecContext(ctx, `UPDATE conversations SET description = ? WHERE id = ?`, *description, id); err != nil {
				return fmt.Errorf("store: update group: %w", err)
			}
		}
		var err error
		c, err = loadConversation(ctx, tx, id)
		return err
	})
	return c, err
}

// mayLead checks that actor is a lead of group id.
func mayLead(ctx context.Context, q querier, id int64, actor string) error {
	role, kind, err := membership(ctx, q, id, actor)
	switch {
	case err != nil:
		return err
	case kind != KindGroup:
		return ErrNotGroup
	case role != RoleLead:
		return ErrForbidden
	}
	return nil
}

// AddMember adds subject to group id; only a lead may, and not in a role
// group (ErrRoleBound). added is false if
// subject was a member already; mode decides about a subject without
// account.
func (s *Store) AddMember(ctx context.Context, actor string, id int64, subject string, now time.Time, mode Accounts) (c Conversation, added bool, err error) {
	err = s.tx(ctx, func(tx *sql.Tx) error {
		if err := mayLead(ctx, tx, id, actor); err != nil {
			return err
		}
		if err := notRoleBound(ctx, tx, id); err != nil {
			return err
		}
		if err := ensureAccount(ctx, tx, subject, mode, now); err != nil {
			return err
		}
		var err error
		if added, err = addMember(ctx, tx, id, subject, RoleMember, now); err != nil {
			return err
		}
		c, err = loadConversation(ctx, tx, id)
		return err
	})
	return c, added, err
}

// TransferLead makes subject the lead of group id and the lead actor a
// member, also in a role group: a group keeps exactly one lead. Only the
// lead may (ErrForbidden); subject must be another member (ErrSelf,
// ErrNotMember).
func (s *Store) TransferLead(ctx context.Context, actor string, id int64, subject string) (Conversation, error) {
	var c Conversation
	err := s.tx(ctx, func(tx *sql.Tx) error {
		if err := mayLead(ctx, tx, id, actor); err != nil {
			return err
		}
		if subject == actor {
			return ErrSelf
		}
		if _, _, err := membership(ctx, tx, id, subject); errors.Is(err, ErrNotFound) {
			return ErrNotMember
		} else if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE members SET role = CASE WHEN subject = ? THEN 'lead' ELSE 'member' END
			WHERE conversation_id = ? AND (subject = ? OR role = 'lead')`, subject, id, subject); err != nil {
			return fmt.Errorf("store: transfer lead: %w", err)
		}
		var err error
		c, err = loadConversation(ctx, tx, id)
		return err
	})
	return c, err
}

// Removal is the result of RemoveMember.
type Removal struct {
	// Conversation after the removal; empty if it was deleted.
	Conversation Conversation
	Deleted      bool
	// Before are the members before the removal, sorted: whose counters
	// a deletion changes.
	Before []string
}

// RemoveMember removes subject from conversation id: a lead may remove
// anyone from a group, everyone may leave; not in a role group, whose
// members follow the role (ErrRoleBound).
func (s *Store) RemoveMember(ctx context.Context, actor string, id int64, subject string) (Removal, error) {
	var out Removal
	err := s.tx(ctx, func(tx *sql.Tx) error {
		if subject != actor {
			if err := mayLead(ctx, tx, id, actor); err != nil {
				return err
			}
		}
		if _, _, err := membership(ctx, tx, id, subject); err != nil {
			return err
		}
		if err := notRoleBound(ctx, tx, id); err != nil {
			return err
		}
		before, err := recipients(ctx, tx, id)
		if err != nil {
			return err
		}
		deleted, err := removeMembership(ctx, tx, id, subject)
		if err != nil {
			return err
		}
		out.Before, out.Deleted = before, deleted
		if !deleted {
			out.Conversation, err = loadConversation(ctx, tx, id)
		}
		return err
	})
	return out, err
}

// Conversations lists the conversations of subject, the most recently
// active first.
func (s *Store) Conversations(ctx context.Context, subject string) ([]Summary, error) {
	tx, err := s.r.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return nil, fmt.Errorf("store: conversations: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	rows, err := tx.QueryContext(ctx, `SELECT c.id, c.kind, c.name, c.description, c.created_at, c.role_id, me.last_read_message_id, me.muted,
			lm.id, lm.created_at,
			(SELECT COUNT(*) FROM messages u WHERE u.conversation_id = c.id AND u.id > me.last_read_message_id
				AND u.deleted_at IS NULL AND u.author_subject IS NOT me.subject)
		FROM members me
		JOIN conversations c ON c.id = me.conversation_id
		LEFT JOIN messages lm ON lm.id = (SELECT MAX(id) FROM messages WHERE conversation_id = c.id)
		WHERE me.subject = ?
		ORDER BY COALESCE(lm.id, 0) DESC, c.id DESC`, subject)
	if err != nil {
		return nil, fmt.Errorf("store: conversations: %w", err)
	}
	defer rows.Close()
	out := []Summary{}
	index := map[int64]int{}
	for rows.Next() {
		var sm Summary
		var created string
		var lastID sql.NullInt64
		var lastAt, role sql.NullString
		if err := rows.Scan(&sm.ID, &sm.Kind, &sm.Name, &sm.Description, &created, &role, &sm.LastReadMessageID, &sm.Muted, &lastID, &lastAt, &sm.Unread); err != nil {
			return nil, fmt.Errorf("store: conversations: %w", err)
		}
		sm.Role = nullString(role)
		if sm.CreatedAt, err = ParseTime(created); err != nil {
			return nil, fmt.Errorf("store: conversations: %w", err)
		}
		if lastID.Valid {
			at, err := ParseTime(lastAt.String)
			if err != nil {
				return nil, fmt.Errorf("store: conversations: %w", err)
			}
			sm.LastMessage = &LastMessage{ID: lastID.Int64, CreatedAt: at}
		}
		sm.Members = []Member{}
		index[sm.ID] = len(out)
		out = append(out, sm)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: conversations: %w", err)
	}
	rows.Close()
	mrows, err := tx.QueryContext(ctx, `SELECT conversation_id, subject, role FROM members
		WHERE conversation_id IN (SELECT conversation_id FROM members WHERE subject = ?)
		ORDER BY conversation_id, joined_at, rowid`, subject)
	if err != nil {
		return nil, fmt.Errorf("store: conversations: %w", err)
	}
	defer mrows.Close()
	for mrows.Next() {
		var id int64
		var m Member
		if err := mrows.Scan(&id, &m.Subject, &m.Role); err != nil {
			return nil, fmt.Errorf("store: conversations: %w", err)
		}
		if i, ok := index[id]; ok {
			out[i].Members = append(out[i].Members, m)
		}
	}
	if err := mrows.Err(); err != nil {
		return nil, fmt.Errorf("store: conversations: %w", err)
	}
	return out, nil
}

// recipients returns the members of conversation id, sorted.
func recipients(ctx context.Context, q querier, id int64) ([]string, error) {
	rows, err := q.QueryContext(ctx, `SELECT subject FROM members WHERE conversation_id = ?`, id)
	if err != nil {
		return nil, fmt.Errorf("store: recipients: %w", err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			return nil, fmt.Errorf("store: recipients: %w", err)
		}
		out = append(out, s)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: recipients: %w", err)
	}
	slices.Sort(out)
	return out, nil
}
