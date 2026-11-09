package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// Limits of a search.
const (
	MinQuery   = 2   // characters
	MaxQuery   = 200 // characters
	MaxWords   = 8   // words of a query; further ones are left out
	snippetLen = 12  // tokens of the excerpt
)

// Marks around the matched words in Hit.Snippet: characters of the
// Private Use Area, which the surface turns into <mark>.
const (
	MarkStart = "\uE000"
	MarkEnd   = "\uE001"
)

// ErrBadQuery means the search text is too short, too long or holds no
// word.
var ErrBadQuery = errors.New("store: bad search query")

// Hit is a message found by Search.
type Hit struct {
	MessageID      int64     `json:"message_id"`
	ConversationID int64     `json:"conversation_id"`
	Author         *string   `json:"author_subject"` // nil once the author was erased
	CreatedAt      time.Time `json:"created_at"`
	// Snippet is an excerpt of the text with the matched words between
	// MarkStart and MarkEnd; plain text, never HTML.
	Snippet string `json:"snippet"`
}

// MatchQuery turns what a person typed into an FTS5 query: the words
// (runs of letters, digits and combining marks), each quoted as a prefix
// ("word"*), joined by spaces (all must occur). Nothing of the input is
// passed on as FTS5 syntax. q must have MinQuery to MaxQuery characters
// and at least one word (ErrBadQuery otherwise); only the first MaxWords
// words count.
func MatchQuery(q string) (string, error) {
	if !utf8.ValidString(q) {
		return "", ErrBadQuery
	}
	if n := utf8.RuneCountInString(q); n < MinQuery || n > MaxQuery {
		return "", ErrBadQuery
	}
	words := strings.FieldsFunc(q, func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r) && !unicode.Is(unicode.Mn, r)
	})
	if len(words) == 0 {
		return "", ErrBadQuery
	}
	words = words[:min(len(words), MaxWords)]
	var b strings.Builder
	for i, w := range words {
		if i > 0 {
			b.WriteByte(' ')
		}
		// The words hold no quote, so nothing needs escaping.
		b.WriteString(`"` + w + `"*`)
	}
	return b.String(), nil
}

// Search finds the messages of the conversations subject is a member of
// now whose text holds all words of q, newest first: at most limit, with
// an ID below before (0 = from the newest). The membership is part of the
// query itself. A ctx that ends stops the query (ctx.Err() is returned).
func (s *Store) Search(ctx context.Context, subject, q string, before int64, limit int) ([]Hit, error) {
	match, err := MatchQuery(q)
	if err != nil {
		return nil, err
	}
	if before <= 0 {
		before = math.MaxInt64
	}
	rows, err := s.r.QueryContext(ctx, `SELECT m.id, m.conversation_id, m.author_subject, m.created_at,
			snippet(messages_fts, 0, ?, ?, '…', ?)
		FROM messages_fts
		JOIN messages m ON m.id = messages_fts.rowid
		JOIN members me ON me.conversation_id = m.conversation_id AND me.subject = ?
		WHERE messages_fts MATCH ? AND messages_fts.rowid < ? AND m.deleted_at IS NULL
		ORDER BY messages_fts.rowid DESC
		LIMIT ?`, MarkStart, MarkEnd, snippetLen, subject, match, before, limit)
	if err != nil {
		return nil, searchError(ctx, err)
	}
	defer rows.Close()
	out := []Hit{}
	for rows.Next() {
		var h Hit
		var author sql.NullString
		var created string
		if err := rows.Scan(&h.MessageID, &h.ConversationID, &author, &created, &h.Snippet); err != nil {
			return nil, searchError(ctx, err)
		}
		if author.Valid {
			h.Author = &author.String
		}
		if h.CreatedAt, err = ParseTime(created); err != nil {
			return nil, fmt.Errorf("store: search: %w", err)
		}
		out = append(out, h)
	}
	if err := rows.Err(); err != nil {
		return nil, searchError(ctx, err)
	}
	return out, nil
}

// searchError prefers the end of ctx over the driver's error ("interrupted").
func searchError(ctx context.Context, err error) error {
	if ctxErr := ctx.Err(); ctxErr != nil {
		return ctxErr
	}
	return fmt.Errorf("store: search: %w", err)
}
