package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strconv"
)

// The states of a fiscal year; F1a only opens years, F4a closes them.
const (
	YearOpen   = "OPEN"
	YearClosed = "CLOSED"
)

// FirstYear is the earliest fiscal year (R1-a).
const FirstYear = 2000

var (
	// ErrYearExists means the year is open already.
	ErrYearExists = errors.New("store: year exists")
	// ErrYearNotNext means the year is not the one after the latest: years
	// have no gaps (R1-a).
	ErrYearNotNext = errors.New("store: year is not the next")
	// ErrYearNotFound means the year is not an open fiscal year.
	ErrYearNotFound = errors.New("store: year not found")
)

// Year is a fiscal year, the calendar year (E9).
type Year struct {
	Year     int    `json:"year"`
	State    string `json:"state"`
	OpenedAt string `json:"opened_at"`
}

// Years returns every fiscal year, oldest first.
func (s *Store) Years(ctx context.Context) ([]Year, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT year, state, opened_at FROM fiscal_years ORDER BY year`)
	if err != nil {
		return nil, fmt.Errorf("store: years: %w", err)
	}
	defer rows.Close()
	out := []Year{}
	for rows.Next() {
		var y Year
		if err := rows.Scan(&y.Year, &y.State, &y.OpenedAt); err != nil {
			return nil, fmt.Errorf("store: years: %w", err)
		}
		out = append(out, y)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: years: %w", err)
	}
	return out, nil
}

// OpenYear opens the fiscal year year as sub and writes YEAR_OPENED
// (R1-a): the first year lies between FirstYear and the current year,
// every further one is exactly the latest + 1 and at most the current
// year + 1. "Current" is the year of today in Europe/Berlin.
func (s *Store) OpenYear(ctx context.Context, year int, sub string) (Year, error) {
	current := s.Today().Year()
	if year < FirstYear || year > current+1 {
		return Year{}, invalid("year")
	}
	out := Year{Year: year, State: YearOpen, OpenedAt: formatTime(s.now())}
	err := inTx(ctx, s.db, func(tx *sql.Tx) error {
		var exists int
		var latest sql.NullInt64
		if err := tx.QueryRowContext(ctx, `SELECT count(*) FILTER (WHERE year = ?), max(year) FROM fiscal_years`, year).Scan(&exists, &latest); err != nil {
			return fmt.Errorf("store: open year: %w", err)
		}
		switch {
		case exists > 0:
			return ErrYearExists
		case !latest.Valid && year > current:
			return invalid("year")
		case latest.Valid && int64(year) != latest.Int64+1:
			return ErrYearNotNext
		}
		_, err := tx.ExecContext(ctx, `INSERT INTO fiscal_years (year, state, opened_at, opened_by_sub) VALUES (?, ?, ?, ?)`,
			year, YearOpen, out.OpenedAt, nullable(sub))
		if err != nil {
			return fmt.Errorf("store: open year: %w", err)
		}
		return s.audit(ctx, tx, sub, AuditYearOpened, strconv.Itoa(year), DetailCreated)
	})
	if err != nil {
		return Year{}, err
	}
	return out, nil
}

// yearState returns the state of year, or ErrYearNotFound.
func yearState(ctx context.Context, q querier, year int) (string, error) {
	var state string
	err := q.QueryRowContext(ctx, `SELECT state FROM fiscal_years WHERE year = ?`, year).Scan(&state)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrYearNotFound
	}
	if err != nil {
		return "", fmt.Errorf("store: year: %w", err)
	}
	return state, nil
}
