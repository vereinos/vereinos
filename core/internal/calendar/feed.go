package calendar

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"errors"
	"fmt"
	"time"
)

// tokenLen is the length of a feed token: 32 random bytes in base64url
// without padding.
const tokenLen = 43

// Feed is the state of the secret iCal link of an account.
type Feed struct {
	Active    bool
	CreatedAt time.Time
}

// FeedStatus tells whether accountID has a link and since when.
func (s *Service) FeedStatus(ctx context.Context, accountID string) (Feed, error) {
	var created string
	err := s.db.QueryRowContext(ctx, `SELECT created_at FROM calendar_feeds WHERE account_id = ?`, accountID).Scan(&created)
	if errors.Is(err, sql.ErrNoRows) {
		return Feed{}, nil
	}
	if err != nil {
		return Feed{}, fmt.Errorf("calendar: feed: %w", err)
	}
	t, err := parseTime(created)
	if err != nil {
		return Feed{}, fmt.Errorf("calendar: feed: created_at: %w", err)
	}
	return Feed{Active: true, CreatedAt: t}, nil
}

// NewFeed makes a new link for accountID and returns its URL; an older
// link of the account stops working at once. Only the SHA-256 of the
// token is stored, so the URL cannot be shown again.
func (s *Service) NewFeed(ctx context.Context, accountID string) (string, Feed, error) {
	var b [32]byte
	_, _ = rand.Read(b[:]) // never fails; crashes the program if the OS has no randomness
	token := base64.RawURLEncoding.EncodeToString(b[:])
	hash := sha256.Sum256([]byte(token))
	now := s.now().UTC().Truncate(time.Second)
	if _, err := s.db.ExecContext(ctx, `INSERT INTO calendar_feeds (account_id, token_hash, created_at) VALUES (?, ?, ?)
		ON CONFLICT (account_id) DO UPDATE SET token_hash = excluded.token_hash, created_at = excluded.created_at`,
		accountID, hash[:], formatTime(now)); err != nil {
		return "", Feed{}, fmt.Errorf("calendar: new feed: %w", err)
	}
	return s.publicURL + ICSPrefix + "/" + token, Feed{Active: true, CreatedAt: now}, nil
}

// DeleteFeed revokes the link of accountID; without one nothing changes.
func (s *Service) DeleteFeed(ctx context.Context, accountID string) error {
	if _, err := s.db.ExecContext(ctx, `DELETE FROM calendar_feeds WHERE account_id = ?`, accountID); err != nil {
		return fmt.Errorf("calendar: delete feed: %w", err)
	}
	return nil
}

// feedAccount returns the active account whose link has the token hash;
// unknown, revoked and those of locked accounts are ErrNotFound alike.
func (s *Service) feedAccount(ctx context.Context, hash [32]byte) (string, error) {
	var id string
	err := s.db.QueryRowContext(ctx, `SELECT f.account_id FROM calendar_feeds f JOIN accounts a ON a.id = f.account_id
		WHERE f.token_hash = ? AND a.disabled_at IS NULL`, hash[:]).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrNotFound
	}
	if err != nil {
		return "", fmt.Errorf("calendar: feed account: %w", err)
	}
	return id, nil
}

// feedEvents returns the events of the feed of accountID: FeedBehind back
// to FeedAhead ahead, at most MaxEvents.
func (s *Service) feedEvents(ctx context.Context, accountID string) ([]Event, error) {
	sources, err := s.visibleSources(ctx, accountID)
	if err != nil {
		return nil, err
	}
	now := s.now().UTC()
	from, to := now.Add(-FeedBehind), now.Add(FeedAhead)
	w := window{From: from, To: to, FromDate: from.Format(dateLayout), ToDate: to.AddDate(0, 0, 1).Format(dateLayout), Loc: time.UTC}
	events, _, err := s.list(ctx, accountID, sources, "", w, MaxEvents)
	return events, err
}

// Events returns the events accountID may see on the days [from, to) in
// loc, of source only if not "", ordered by start, at most MaxEvents and
// whether more were left out, and the sources the account may see.
func (s *Service) Events(ctx context.Context, accountID string, from, to time.Time, loc *time.Location, source string) ([]Event, bool, []Source, error) {
	sources, err := s.visibleSources(ctx, accountID)
	if err != nil {
		return nil, false, nil, err
	}
	events, more, err := s.list(ctx, accountID, sources, source, dayWindow(from, to, loc), MaxEvents)
	if err != nil {
		return nil, false, nil, err
	}
	return events, more, sources, nil
}
