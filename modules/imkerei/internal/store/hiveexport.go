package store

import (
	"context"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"
)

// HiveExportColumns are the columns of the export kind hives
// (provides.exports of the manifest), in the order of the manifest.
var HiveExportColumns = []string{"apiary", "name", "status", "installation_date", "since", "notes"}

// hiveExportExprs are the expressions behind HiveExportColumns; only the
// columns asked for are read.
var hiveExportExprs = map[string]string{
	"apiary":            "a.name",
	"name":              "h.name",
	"status":            "h.status",
	"installation_date": "h.installation_date",
	// The day of the last move, when the hive came to its apiary; NULL
	// without a move written since moves are recorded.
	"since": "(SELECT MAX(m.date) FROM hive_moves m WHERE m.hive_id = h.id)",
	"notes": "h.notes",
}

// MaxExportCell is the most runes of a text cell of vos-club-export.v1;
// longer notes are cut to it, ending in "…".
const MaxExportCell = 4096

// MaxCursor is the most characters of a cursor of vos-club-export.v1.
const MaxCursor = 256

// ErrInvalidCursor means a cursor the export did not hand out, or, for the
// hive list, one whose hive the actor no longer reaches.
var ErrInvalidCursor = errors.New("store: invalid cursor")

// ErrInvalidColumns means columns are empty, unknown or doubled.
var ErrInvalidColumns = errors.New("store: invalid export columns")

// ExportRow is one row of an export kind.
type ExportRow struct {
	// Cells are the values of the columns asked for, in their order:
	// strings, numbers, booleans and nil.
	Cells []any
	// Cursor is the opaque position right after this row.
	Cursor string
}

// ExportPage is a page of an export kind.
type ExportPage struct {
	// Total is the number of rows of the whole export.
	Total int
	Rows  []ExportRow
	// More tells whether rows follow the last one.
	More bool
}

// hiveExportFrom is every hive the actor reaches except the ARCHIVED ones,
// as its list in the surface shows them.
const hiveExportFrom = ` FROM hives h JOIN apiaries a ON a.id = h.apiary_id JOIN access x ON x.apiary_id = a.id
	WHERE h.status <> 'ARCHIVED'`

// HiveExport returns at most limit rows of the hive list of actor after
// cursor ("" for the first page): the hives of the apiaries it reaches,
// without the ARCHIVED ones, by apiary and hive name, with the columns
// asked for. Only those columns are read.
func (s *Store) HiveExport(ctx context.Context, actor Actor, columns []string, cursor string, limit int) (ExportPage, error) {
	if err := checkExportColumns(columns, HiveExportColumns); err != nil {
		return ExportPage{}, err
	}
	if limit < 1 {
		return ExportPage{}, fmt.Errorf("store: hive export: limit %d", limit)
	}
	args := actor.args(sql.Named("limit", limit+1))
	where := ""
	if cursor != "" {
		key, err := s.exportKey(ctx, actor, cursor)
		if err != nil {
			return ExportPage{}, err
		}
		where = ` AND (a.name, a.id, h.name, h.id) > (:an, :ai, :hn, :hi)`
		args = append(args, sql.Named("an", key[0]), sql.Named("ai", key[1]), sql.Named("hn", key[2]), sql.Named("hi", key[3]))
	}
	var sel strings.Builder
	sel.WriteString(`SELECT (SELECT COUNT(*)` + hiveExportFrom + `), a.name, a.id, h.name, h.id`)
	for _, c := range columns {
		sel.WriteString(", " + hiveExportExprs[c])
	}
	rows, err := s.db.QueryContext(ctx, accessCTE+sel.String()+hiveExportFrom+where+` ORDER BY a.name, a.id, h.name, h.id LIMIT :limit`, args...)
	if err != nil {
		return ExportPage{}, fmt.Errorf("store: hive export: %w", err)
	}
	defer rows.Close()
	page := ExportPage{Rows: []ExportRow{}}
	for rows.Next() {
		var key [4]string
		values := make([]sql.NullString, len(columns))
		dest := []any{&page.Total, &key[0], &key[1], &key[2], &key[3]}
		for i := range values {
			dest = append(dest, &values[i])
		}
		if err := rows.Scan(dest...); err != nil {
			return ExportPage{}, fmt.Errorf("store: hive export: %w", err)
		}
		if len(page.Rows) == limit {
			page.More = true
			break
		}
		row := ExportRow{Cells: make([]any, len(columns)), Cursor: encodeCursor(key)}
		for i, c := range columns {
			if row.Cells[i], err = s.exportCell(c, values[i]); err != nil {
				return ExportPage{}, err
			}
		}
		page.Rows = append(page.Rows, row)
	}
	if err := rows.Err(); err != nil {
		return ExportPage{}, fmt.Errorf("store: hive export: %w", err)
	}
	// Past the last row there is no row to carry the total.
	if len(page.Rows) == 0 && cursor != "" {
		if err := s.db.QueryRowContext(ctx, accessCTE+`SELECT COUNT(*)`+hiveExportFrom, actor.args()...).Scan(&page.Total); err != nil {
			return ExportPage{}, fmt.Errorf("store: hive export: count: %w", err)
		}
	}
	return page, nil
}

// checkExportColumns returns ErrInvalidColumns if columns are empty, hold
// one that is not in known or one twice.
func checkExportColumns(columns, known []string) error {
	if len(columns) == 0 {
		return ErrInvalidColumns
	}
	for i, c := range columns {
		if !slices.Contains(known, c) || slices.Contains(columns[:i], c) {
			return ErrInvalidColumns
		}
	}
	return nil
}

// exportCell is the cell of column c: the date of installation and of
// the last move as a day of the club time zone, notes cut to MaxExportCell runes, the rest as
// stored.
func (s *Store) exportCell(c string, v sql.NullString) (any, error) {
	if !v.Valid {
		return nil, nil
	}
	switch c {
	case "installation_date", "since":
		t, err := parseTime(v.String)
		if err != nil {
			return nil, err
		}
		return t.In(s.loc).Format("2006-01-02"), nil
	case "notes":
		return cutText(v.String, MaxExportCell), nil
	}
	return v.String, nil
}

// cutText returns s with at most n runes, ending in "…" where it was cut.
func cutText(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	runes := []rune(s)
	return string(runes[:n-1]) + "…"
}

// A cursor is base64url of a JSON array of strings: the sort key
// [apiary name, apiary ID, hive name, hive ID] of the last row, or, if
// that is longer than MaxCursor, [hive ID] alone, whose key exportKey
// looks up again.
func encodeCursor(key [4]string) string {
	b, _ := json.Marshal(key[:])
	if c := base64.RawURLEncoding.EncodeToString(b); len(c) <= MaxCursor {
		return c
	}
	b, _ = json.Marshal([]string{key[3]})
	return base64.RawURLEncoding.EncodeToString(b)
}

// exportKey returns the sort key of cursor. A cursor with the hive ID
// alone takes the key the hive has now, if actor still reaches it.
func (s *Store) exportKey(ctx context.Context, actor Actor, cursor string) ([4]string, error) {
	var key [4]string
	b, err := base64.RawURLEncoding.DecodeString(cursor)
	if err != nil || len(cursor) > MaxCursor {
		return key, ErrInvalidCursor
	}
	var parts []string
	if err := json.Unmarshal(b, &parts); err != nil || slices.Contains(parts, "") {
		return key, ErrInvalidCursor
	}
	switch len(parts) {
	case 4:
		copy(key[:], parts)
		return key, nil
	case 1:
		err := s.db.QueryRowContext(ctx, accessCTE+`SELECT a.name, a.id, h.name, h.id FROM hives h JOIN apiaries a ON a.id = h.apiary_id
			JOIN access x ON x.apiary_id = a.id WHERE h.id = :hi`, actor.args(sql.Named("hi", parts[0]))...).Scan(&key[0], &key[1], &key[2], &key[3])
		if errors.Is(err, sql.ErrNoRows) {
			return key, ErrInvalidCursor
		}
		if err != nil {
			return key, fmt.Errorf("store: hive export: cursor: %w", err)
		}
		return key, nil
	}
	return key, ErrInvalidCursor
}
