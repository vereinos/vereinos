package calendar

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
)

// clubWhere limits a query to the events for everybody from the sources
// (JSON array) an active account may see. Events for a role or an account
// stay out, even those of the account itself: the club events are the
// plan of the club, which goes to the newsletter or the website
// (docs/export.md).
const clubWhere = ` e.audience = 'all' AND e.source IN (SELECT value FROM json_each(?))
	AND EXISTS (SELECT 1 FROM accounts a WHERE a.id = ? AND a.disabled_at IS NULL)`

// clubSources returns the IDs of the sources accountID may see as JSON
// array, and whether there is one.
func (s *Service) clubSources(ctx context.Context, accountID string) (string, bool, error) {
	sources, err := s.visibleSources(ctx, accountID)
	if err != nil || len(sources) == 0 {
		return "", false, err
	}
	ids := make([]string, len(sources))
	for i, src := range sources {
		ids[i] = src.ID
	}
	b, err := json.Marshal(ids)
	if err != nil {
		return "", false, fmt.Errorf("calendar: club events: %w", err)
	}
	return string(b), true, nil
}

// CountClubEvents is how many events ClubEvents hands out at this moment.
func (s *Service) CountClubEvents(ctx context.Context, accountID string) (int, error) {
	ids, ok, err := s.clubSources(ctx, accountID)
	if err != nil || !ok {
		return 0, err
	}
	var n int
	if err := s.db.QueryRowContext(ctx, `SELECT count(*) FROM calendar_events e WHERE`+clubWhere, ids, accountID).Scan(&n); err != nil {
		return 0, fmt.Errorf("calendar: count club events: %w", err)
	}
	return n, nil
}

// ClubEvents hands every stored event for everybody from the modules
// accountID may see (as the page /kalender) to fn: ordered by start, with
// all-day events at midnight in the club's zone and before timed ones at
// the same moment, then by ID. Retention limits them already, so there is
// no window. It reads pageSize timed and pageSize all-day events at a time
// (MaxEvents if not positive) and merges them. A disabled account gets
// none. A URL that is a core path comes back absolute. An error of fn is
// returned as it is.
func (s *Service) ClubEvents(ctx context.Context, accountID string, pageSize int, fn func(Event) error) error {
	ids, ok, err := s.clubSources(ctx, accountID)
	if err != nil || !ok {
		return err
	}
	if pageSize <= 0 {
		pageSize = MaxEvents
	}
	timed := &pager{s: s, size: pageSize, args: []any{ids, accountID},
		q: selectEvent + ` WHERE e.all_day = 0 AND` + clubWhere + ` ORDER BY e.starts_at, e.id LIMIT ? OFFSET ?`}
	allDay := &pager{s: s, size: pageSize, args: []any{ids, accountID},
		q: selectEvent + ` WHERE e.all_day = 1 AND` + clubWhere + ` ORDER BY e.start_date, e.id LIMIT ? OFFSET ?`}
	for {
		a, err := timed.head(ctx)
		if err != nil {
			return err
		}
		b, err := allDay.head(ctx)
		if err != nil {
			return err
		}
		var next *pager
		switch {
		case a == nil && b == nil:
			return nil
		case a == nil:
			next = allDay
		case b == nil:
			next = timed
		case compareEvents(*b, *a, s.berlin) < 0:
			next = allDay
		default:
			next = timed
		}
		e := next.pop()
		if strings.HasPrefix(e.URL, "/") {
			e.URL = s.publicURL + e.URL
		}
		if err := fn(e); err != nil {
			return err
		}
	}
}

// pager reads the events of one query page by page.
type pager struct {
	s      *Service
	q      string
	args   []any
	size   int
	page   []Event
	offset int
	done   bool
}

// head returns the next event without taking it, nil at the end.
func (p *pager) head(ctx context.Context) (*Event, error) {
	if len(p.page) == 0 && !p.done {
		page, err := p.s.query(ctx, p.q, append(slices.Clip(p.args), p.size, p.offset)...)
		if err != nil {
			return nil, fmt.Errorf("calendar: club events: %w", err)
		}
		p.page, p.offset, p.done = page, p.offset+len(page), len(page) < p.size
	}
	if len(p.page) == 0 {
		return nil, nil
	}
	return &p.page[0], nil
}

func (p *pager) pop() Event {
	e := p.page[0]
	p.page = p.page[1:]
	return e
}
