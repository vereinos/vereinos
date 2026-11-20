package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"time"
)

// Queen states, queenStatusSchema of Stockkarte. ACTIVE and VIRGIN are
// the current queen of a hive; a hive has at most one.
const (
	QueenVirgin   = "VIRGIN"
	QueenActive   = "ACTIVE"
	QueenReplaced = "REPLACED"
	QueenDead     = "DEAD"
	QueenUnknown  = "UNKNOWN"
)

// QueenStatuses lists every queen status.
var QueenStatuses = []string{QueenVirgin, QueenActive, QueenReplaced, QueenDead, QueenUnknown}

// QueenSources lists where a queen comes from; SUPERSEDURE is a silent
// supersedure.
var QueenSources = []string{"OWN_REARING", "PURCHASED", "SWARM", "SUPERSEDURE"}

// Kinds of queen events.
const (
	QueenInstall   = "INSTALL"
	QueenRequeen   = "REQUEEN"
	QueenSplit     = "SPLIT"
	QueenSplitUndo = "SPLIT_UNDO"
	QueenTransfer  = "TRANSFER"
	QueenRemoved   = "REMOVED"
)

// The international marking colours.
const (
	ColorWhite  = "WHITE"
	ColorYellow = "YELLOW"
	ColorRed    = "RED"
	ColorGreen  = "GREEN"
	ColorBlue   = "BLUE"
)

// QueenColor returns the marking colour of a queen of year by its last
// digit (1/6 white, 2/7 yellow, 3/8 red, 4/9 green, 5/0 blue); "" without
// a year. It is never stored.
func QueenColor(year *int) string {
	if year == nil {
		return ""
	}
	switch (*year%10 + 10) % 10 {
	case 1, 6:
		return ColorWhite
	case 2, 7:
		return ColorYellow
	case 3, 8:
		return ColorRed
	case 4, 9:
		return ColorGreen
	default:
		return ColorBlue
	}
}

func isCurrentQueen(status string) bool { return status == QueenActive || status == QueenVirgin }

// Queen is a queen as one actor sees it.
type Queen struct {
	ID string
	// HiveID is the hive she is in, nil if none. HiveName, ApiaryID and
	// ApiaryName come with it where the actor reaches that hive (read
	// only).
	HiveID                         *string
	HiveName, ApiaryID, ApiaryName *string
	Year                           *int
	Marked, Clipped                bool
	Source                         *string
	Status                         string
	Line, Notes                    *string
	InstalledAt, ReplacedAt        *time.Time
	StatusChangedAt                time.Time
	CreatedAt, UpdatedAt           time.Time
	// Role is the role of the actor: at the apiary of the hive, OWNER for
	// an own queen without a hive (read only).
	Role Role
	// ownerSub is the keeper.
	ownerSub string
}

// QueenEvent is a step in the life of a queen. A hive the actor does not
// reach (or one deleted) shows as nil.
type QueenEvent struct {
	ID, QueenID              string
	FromHiveID, FromHiveName *string
	ToHiveID, ToHiveName     *string
	Date                     time.Time
	Kind                     string
	Notes                    *string
}

// QueenError is a change of a queen the module refuses (400); Msg names
// no value.
type QueenError struct{ Msg string }

func (e *QueenError) Error() string { return "store: " + e.Msg }

var (
	// ErrQueenOtherOwner means a queen would go to a hive of another
	// keeper.
	ErrQueenOtherOwner = fmt.Errorf("store: queen to a hive of another owner: %w", ErrForbidden)
	// ErrQueenWithoutHive means an account that reaches only shares
	// would keep a queen without a hive, which only its keeper sees.
	ErrQueenWithoutHive = fmt.Errorf("store: a queen without a hive belongs to a keeper: %w", ErrForbidden)
)

// queenColumns need the aliases q (queens), h (hives), a (apiaries) and x
// (access), the last three by LEFT JOIN.
const queenColumns = `q.id, q.owner_sub, q.hive_id, h.name, h.apiary_id, a.name, x.role, q.year, q.marked, q.clipped, q.source, q.status,
	q.line, q.notes, q.installed_at, q.replaced_at, q.status_changed_at, q.created_at, q.updated_at`

// queenOnlyColumns are queenColumns read from queens alone, without names
// and role, for reading as the module rather than as an actor.
const queenOnlyColumns = `q.id, q.owner_sub, q.hive_id, NULL, NULL, NULL, NULL, q.year, q.marked, q.clipped, q.source, q.status,
	q.line, q.notes, q.installed_at, q.replaced_at, q.status_changed_at, q.created_at, q.updated_at`

// queensFrom keeps the queens actor reaches: in a hive at an apiary of
// access, or without a hive and its own.
const queensFrom = ` FROM queens q LEFT JOIN hives h ON h.id = q.hive_id LEFT JOIN apiaries a ON a.id = h.apiary_id
	LEFT JOIN access x ON x.apiary_id = h.apiary_id
	WHERE ((q.hive_id IS NOT NULL AND x.role IS NOT NULL) OR (q.hive_id IS NULL AND :owned = 1 AND q.owner_sub = :sub)) `

func scanQueen(row scanner) (Queen, error) {
	var q Queen
	var hive, hiveName, apiary, apiaryName, role, source, line, notes, installed, replaced sql.NullString
	var year sql.NullInt64
	var changed, created, updated string
	if err := row.Scan(&q.ID, &q.ownerSub, &hive, &hiveName, &apiary, &apiaryName, &role, &year, &q.Marked, &q.Clipped, &source, &q.Status,
		&line, &notes, &installed, &replaced, &changed, &created, &updated); err != nil {
		return Queen{}, err
	}
	q.HiveID, q.Source, q.Line, q.Notes = optString(hive), optString(source), optString(line), optString(notes)
	if role.Valid {
		q.Role = Role(role.String)
		q.HiveName, q.ApiaryID, q.ApiaryName = optString(hiveName), optString(apiary), optString(apiaryName)
	} else if !hive.Valid {
		q.Role = RoleOwner
	}
	if year.Valid {
		y := int(year.Int64)
		q.Year = &y
	}
	var err error
	if q.InstalledAt, err = optParseTime(installed); err != nil {
		return Queen{}, err
	}
	if q.ReplacedAt, err = optParseTime(replaced); err != nil {
		return Queen{}, err
	}
	if q.StatusChangedAt, err = parseTime(changed); err != nil {
		return Queen{}, err
	}
	if q.CreatedAt, err = parseTime(created); err != nil {
		return Queen{}, err
	}
	if q.UpdatedAt, err = parseTime(updated); err != nil {
		return Queen{}, err
	}
	return q, nil
}

func queryQueens(ctx context.Context, q querier, query string, args ...any) ([]Queen, error) {
	rows, err := q.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("store: queens: %w", err)
	}
	defer rows.Close()
	list := []Queen{}
	for rows.Next() {
		qu, err := scanQueen(rows)
		if err != nil {
			return nil, fmt.Errorf("store: queens: %w", err)
		}
		list = append(list, qu)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: queens: %w", err)
	}
	return list, nil
}

// getQueen returns queen id if actor reaches her, else ErrNotFound.
func getQueen(ctx context.Context, q querier, actor Actor, id string) (Queen, error) {
	list, err := queryQueens(ctx, q, accessCTE+`SELECT `+queenColumns+queensFrom+`AND q.id = :id`, actor.args(sql.Named("id", id))...)
	if err != nil {
		return Queen{}, err
	}
	if len(list) == 0 {
		return Queen{}, ErrNotFound
	}
	return list[0], nil
}

// writableQueen returns queen id if actor may change her: owner or editor
// at the apiary of her hive, the keeper for one without a hive.
func writableQueen(ctx context.Context, q querier, actor Actor, id string) (Queen, error) {
	qu, err := getQueen(ctx, q, actor, id)
	if err != nil {
		return Queen{}, err
	}
	if !qu.Role.allows(RoleEditor) {
		return Queen{}, &ForbiddenError{Role: qu.Role}
	}
	return qu, nil
}

// QueenFilter selects queens an actor reaches.
type QueenFilter struct {
	// HiveID limits the list to the queens in one hive the actor must
	// reach (else ErrNotFound); empty is every queen it reaches.
	HiveID string
	// Status limits the list to one status; empty is all.
	Status string
}

// Queens returns the queens actor reaches that match f, newest first.
func (s *Store) Queens(ctx context.Context, actor Actor, f QueenFilter) ([]Queen, error) {
	query := accessCTE + `SELECT ` + queenColumns + queensFrom
	args := actor.args()
	if f.HiveID != "" {
		if _, err := getHive(ctx, s.db, actor, f.HiveID); err != nil {
			return nil, err
		}
		query += `AND q.hive_id = :hive `
		args = append(args, sql.Named("hive", f.HiveID))
	}
	if f.Status != "" {
		query += `AND q.status = :status `
		args = append(args, sql.Named("status", f.Status))
	}
	return queryQueens(ctx, s.db, query+`ORDER BY q.created_at DESC, q.id`, args...)
}

// Queen returns queen id if actor reaches her, else ErrNotFound.
func (s *Store) Queen(ctx context.Context, actor Actor, id string) (Queen, error) {
	return getQueen(ctx, s.db, actor, id)
}

// QueenHistory returns queen id with all her events, newest first.
func (s *Store) QueenHistory(ctx context.Context, actor Actor, id string) (Queen, []QueenEvent, error) {
	qu, err := getQueen(ctx, s.db, actor, id)
	if err != nil {
		return Queen{}, nil, err
	}
	events, err := queenEvents(ctx, s.db, actor, []string{id}, "")
	if err != nil {
		return Queen{}, nil, err
	}
	return qu, events[id], nil
}

// HiveQueen is a queen that was in a hive, with her events there.
type HiveQueen struct {
	Queen
	Events []QueenEvent
}

// HiveQueenHistory returns the queens that are or were in hive id, which
// actor must reach (else ErrNotFound), the latest first. Where a queen is
// now shows only if the actor reaches that hive.
func (s *Store) HiveQueenHistory(ctx context.Context, actor Actor, id string) ([]HiveQueen, error) {
	if _, err := getHive(ctx, s.db, actor, id); err != nil {
		return nil, err
	}
	// Every queen with an event at the hive or in it now; queens are
	// part of the history of the hive, wherever they went.
	list, err := queryQueens(ctx, s.db, accessCTE+`SELECT `+queenColumns+` FROM queens q LEFT JOIN hives h ON h.id = q.hive_id
		LEFT JOIN apiaries a ON a.id = h.apiary_id LEFT JOIN access x ON x.apiary_id = h.apiary_id
		WHERE q.hive_id = :hive OR q.id IN (SELECT queen_id FROM queen_events WHERE from_hive_id = :hive OR to_hive_id = :hive)`,
		actor.args(sql.Named("hive", id))...)
	if err != nil {
		return nil, err
	}
	ids := make([]string, len(list))
	for i, q := range list {
		ids[i] = q.ID
		// Without a hive, or in one the actor does not reach, line and
		// notes are the keeper's alone.
		if (q.HiveID == nil || q.Role == "") && (q.ownerSub != actor.Sub || actor.SharesOnly) {
			list[i].Line, list[i].Notes = nil, nil
		}
		if q.Role == "" && q.HiveID != nil {
			list[i].HiveID = nil
		}
		list[i].Role = ""
	}
	events, err := queenEvents(ctx, s.db, actor, ids, id)
	if err != nil {
		return nil, err
	}
	out := make([]HiveQueen, len(list))
	for i, q := range list {
		out[i] = HiveQueen{Queen: q, Events: events[q.ID]}
		if out[i].Events == nil {
			out[i].Events = []QueenEvent{}
		}
	}
	latest := func(h HiveQueen) time.Time {
		if len(h.Events) > 0 {
			return h.Events[0].Date
		}
		if h.InstalledAt != nil {
			return *h.InstalledAt
		}
		return h.CreatedAt
	}
	slices.SortStableFunc(out, func(a, b HiveQueen) int { return latest(b).Compare(latest(a)) })
	return out, nil
}

// queenEvents returns the events of the queens ids by queen, newest
// first; hive, if set, keeps only those from or to it. Hives the actor
// does not reach show as nil.
func queenEvents(ctx context.Context, q querier, actor Actor, ids []string, hive string) (map[string][]QueenEvent, error) {
	query := accessCTE + `SELECT e.id, e.queen_id, fx.role IS NOT NULL, e.from_hive_id, fh.name, tx.role IS NOT NULL, e.to_hive_id, th.name,
		e.date, e.kind, e.notes
		FROM queen_events e
		LEFT JOIN hives fh ON fh.id = e.from_hive_id LEFT JOIN access fx ON fx.apiary_id = fh.apiary_id
		LEFT JOIN hives th ON th.id = e.to_hive_id LEFT JOIN access tx ON tx.apiary_id = th.apiary_id
		WHERE e.queen_id IN (SELECT value FROM json_each(:ids))`
	args := actor.args(sql.Named("ids", idList(ids)))
	if hive != "" {
		query += ` AND (e.from_hive_id = :hive OR e.to_hive_id = :hive)`
		args = append(args, sql.Named("hive", hive))
	}
	rows, err := q.QueryContext(ctx, query+` ORDER BY e.date DESC, e.rowid DESC`, args...)
	if err != nil {
		return nil, fmt.Errorf("store: queen events: %w", err)
	}
	defer rows.Close()
	out := map[string][]QueenEvent{}
	for rows.Next() {
		var e QueenEvent
		var fromOK, toOK bool
		var from, fromName, to, toName, notes sql.NullString
		var date string
		if err := rows.Scan(&e.ID, &e.QueenID, &fromOK, &from, &fromName, &toOK, &to, &toName, &date, &e.Kind, &notes); err != nil {
			return nil, fmt.Errorf("store: queen events: %w", err)
		}
		if fromOK {
			e.FromHiveID, e.FromHiveName = optString(from), optString(fromName)
		}
		if toOK {
			e.ToHiveID, e.ToHiveName = optString(to), optString(toName)
		}
		e.Notes = optString(notes)
		if e.Date, err = parseTime(date); err != nil {
			return nil, err
		}
		out[e.QueenID] = append(out[e.QueenID], e)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: queen events: %w", err)
	}
	return out, nil
}

// currentQueens returns the current queen of each of the hives ids that
// has one, without hive and apiary names.
func currentQueens(ctx context.Context, q querier, ids []string) (map[string]Queen, error) {
	list, err := queryQueens(ctx, q, `SELECT `+queenOnlyColumns+` FROM queens q
		WHERE q.status IN ('ACTIVE', 'VIRGIN') AND q.hive_id IN (SELECT value FROM json_each(?))`, idList(ids))
	if err != nil {
		return nil, err
	}
	out := make(map[string]Queen, len(list))
	for _, qu := range list {
		out[*qu.HiveID] = qu
	}
	return out, nil
}

func insertQueenEvent(ctx context.Context, tx *sql.Tx, id, queen string, from, to *string, date time.Time, kind string, notes *string) error {
	_, err := tx.ExecContext(ctx, `INSERT INTO queen_events (id, queen_id, from_hive_id, to_hive_id, date, kind, notes) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		id, queen, from, to, FormatTime(date), kind, notes)
	if err != nil {
		return fmt.Errorf("store: queen event: %w", err)
	}
	return nil
}

// replaceCurrent marks the current queen of hive, if any but except,
// REPLACED at date; it reports whether there was one.
func replaceCurrent(ctx context.Context, tx *sql.Tx, hive, except string, date, now time.Time) (bool, error) {
	res, err := tx.ExecContext(ctx, `UPDATE queens SET status = 'REPLACED', replaced_at = ?, status_changed_at = ?, updated_at = ?
		WHERE hive_id = ? AND status IN ('ACTIVE', 'VIRGIN') AND id <> ?`, FormatTime(date), FormatTime(date), FormatTime(now), hive, except)
	if err != nil {
		return false, fmt.Errorf("store: replace queen: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("store: replace queen: %w", err)
	}
	return n > 0, nil
}

// keeperOf returns the owner of the apiary of hive.
func keeperOf(ctx context.Context, q querier, hive string) (string, error) {
	var owner string
	err := q.QueryRowContext(ctx, `SELECT a.owner_sub FROM hives h JOIN apiaries a ON a.id = h.apiary_id WHERE h.id = ?`, hive).Scan(&owner)
	if err != nil {
		return "", fmt.Errorf("store: keeper of hive: %w", err)
	}
	return owner, nil
}

func validQueen(q Queen) error {
	if !slices.Contains(QueenStatuses, q.Status) {
		return fmt.Errorf("store: invalid queen status %q", q.Status)
	}
	if q.Source != nil && !slices.Contains(QueenSources, *q.Source) {
		return fmt.Errorf("store: invalid queen source %q", *q.Source)
	}
	return nil
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

// CreateQueen stores queen q; ID and times are set here, an empty status
// becomes ACTIVE. With a hive, where actor must be owner or editor
// (ErrNotFound, *ForbiddenError), she must be ACTIVE or VIRGIN, installed
// at InstalledAt (default now) with an event INSTALL, or REQUEEN if she
// replaces the current queen there. Without a hive she belongs to the
// actor (ErrQueenWithoutHive for an account that reaches only shares).
func (s *Store) CreateQueen(ctx context.Context, actor Actor, q Queen) (Queen, error) {
	q.ID = s.newID()
	if q.Status == "" {
		q.Status = QueenActive
	}
	if err := validQueen(q); err != nil {
		return Queen{}, err
	}
	now := s.now()
	err := inTx(ctx, s.db, func(tx *sql.Tx) error {
		kind := ""
		var date time.Time
		if q.HiveID != nil {
			if _, err := writableHive(ctx, tx, actor, *q.HiveID, RoleEditor); err != nil {
				return err
			}
			if !isCurrentQueen(q.Status) {
				return &QueenError{Msg: "A queen entered into a hive must be ACTIVE or VIRGIN"}
			}
			owner, err := keeperOf(ctx, tx, *q.HiveID)
			if err != nil {
				return err
			}
			q.ownerSub = owner
			date = now
			if q.InstalledAt != nil {
				date = *q.InstalledAt
			}
			q.InstalledAt = &date
			kind = QueenInstall
			replaced, err := replaceCurrent(ctx, tx, *q.HiveID, q.ID, date, now)
			if err != nil {
				return err
			}
			if replaced {
				kind = QueenRequeen
			}
		} else {
			if actor.SharesOnly {
				return ErrQueenWithoutHive
			}
			q.ownerSub = actor.Sub
		}
		_, err := tx.ExecContext(ctx, `INSERT INTO queens (id, owner_sub, hive_id, year, marked, clipped, source, status, line, notes,
			installed_at, replaced_at, status_changed_at, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			q.ID, q.ownerSub, q.HiveID, q.Year, boolInt(q.Marked), boolInt(q.Clipped), q.Source, q.Status, q.Line, q.Notes,
			optTime(q.InstalledAt), optTime(q.ReplacedAt), FormatTime(now), FormatTime(now), FormatTime(now))
		if err != nil {
			return fmt.Errorf("store: create queen: %w", err)
		}
		if kind != "" {
			return insertQueenEvent(ctx, tx, s.newID(), q.ID, nil, q.HiveID, date, kind, nil)
		}
		return nil
	})
	if err != nil {
		return Queen{}, err
	}
	return s.Queen(ctx, actor, q.ID)
}

// UpdateQueen loads queen id, which actor must be allowed to change, lets
// change edit her and stores the result. Her hive changes only by
// TransferQueen. A status that makes her current again needs a hive
// without another current queen.
func (s *Store) UpdateQueen(ctx context.Context, actor Actor, id string, change func(*Queen) error) (Queen, error) {
	err := inTx(ctx, s.db, func(tx *sql.Tx) error {
		old, err := writableQueen(ctx, tx, actor, id)
		if err != nil {
			return err
		}
		q := old
		if err := change(&q); err != nil {
			return err
		}
		if err := validQueen(q); err != nil {
			return err
		}
		now := s.now()
		changed := old.StatusChangedAt
		if q.Status != old.Status {
			changed = now
			if q.HiveID != nil && isCurrentQueen(q.Status) && !isCurrentQueen(old.Status) {
				var n int
				err := tx.QueryRowContext(ctx, `SELECT count(*) FROM queens WHERE hive_id = ? AND status IN ('ACTIVE', 'VIRGIN') AND id <> ?`,
					*q.HiveID, id).Scan(&n)
				if err != nil {
					return fmt.Errorf("store: update queen: %w", err)
				}
				if n > 0 {
					return &QueenError{Msg: "The hive has a current queen already"}
				}
			}
			if q.Status == QueenReplaced && q.ReplacedAt == nil {
				q.ReplacedAt = &now
			}
		}
		_, err = tx.ExecContext(ctx, `UPDATE queens SET year = ?, marked = ?, clipped = ?, source = ?, status = ?, line = ?, notes = ?,
			installed_at = ?, replaced_at = ?, status_changed_at = ?, updated_at = ? WHERE id = ?`,
			q.Year, boolInt(q.Marked), boolInt(q.Clipped), q.Source, q.Status, q.Line, q.Notes, optTime(q.InstalledAt), optTime(q.ReplacedAt),
			FormatTime(changed), FormatTime(now), id)
		if err != nil {
			return fmt.Errorf("store: update queen: %w", err)
		}
		return nil
	})
	if err != nil {
		return Queen{}, err
	}
	return s.Queen(ctx, actor, id)
}

// DeleteQueen removes queen id with her events; actor must be allowed to
// change her.
func (s *Store) DeleteQueen(ctx context.Context, actor Actor, id string) error {
	return inTx(ctx, s.db, func(tx *sql.Tx) error {
		if _, err := writableQueen(ctx, tx, actor, id); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM queens WHERE id = ?`, id); err != nil {
			return fmt.Errorf("store: delete queen: %w", err)
		}
		return nil
	})
}

// QueenMove is a transfer of a queen.
type QueenMove struct {
	// ToHiveID is the new hive; empty takes her out of her hive.
	ToHiveID string
	Date     time.Time
	// Status is DEAD or UNKNOWN when she leaves her hive.
	Status string
	Notes  *string
}

// TransferQueen moves queen id (recordTransfer of Stockkarte). Into a
// hive, where actor must be owner or editor and whose keeper must be hers
// (else ErrQueenOtherOwner), she becomes its current queen (a VIRGIN stays
// one), the one there before REPLACED, with an event TRANSFER. Out of her
// hive she gets Status and an event REMOVED, and from then on only her
// keeper sees her; the answer still shows her to the actor this once.
func (s *Store) TransferQueen(ctx context.Context, actor Actor, id string, m QueenMove) (Queen, []QueenEvent, error) {
	var keeper string
	err := inTx(ctx, s.db, func(tx *sql.Tx) error {
		q, err := writableQueen(ctx, tx, actor, id)
		if err != nil {
			return err
		}
		keeper = q.ownerSub
		now := s.now()
		date := FormatTime(m.Date)
		if m.ToHiveID == "" {
			if q.HiveID == nil {
				return &QueenError{Msg: "The queen is in no hive"}
			}
			if m.Status != QueenDead && m.Status != QueenUnknown {
				return &QueenError{Msg: "A queen taken out of her hive is DEAD or UNKNOWN"}
			}
			_, err := tx.ExecContext(ctx, `UPDATE queens SET hive_id = NULL, status = ?, status_changed_at = ?, updated_at = ? WHERE id = ?`,
				m.Status, date, FormatTime(now), id)
			if err != nil {
				return fmt.Errorf("store: transfer queen: %w", err)
			}
			return insertQueenEvent(ctx, tx, s.newID(), id, q.HiveID, nil, m.Date, QueenRemoved, m.Notes)
		}
		if q.HiveID != nil && *q.HiveID == m.ToHiveID {
			return &QueenError{Msg: "The queen is in this hive already"}
		}
		if _, err := writableHive(ctx, tx, actor, m.ToHiveID, RoleEditor); err != nil {
			return err
		}
		owner, err := keeperOf(ctx, tx, m.ToHiveID)
		if err != nil {
			return err
		}
		if owner != q.ownerSub {
			return ErrQueenOtherOwner
		}
		if _, err := replaceCurrent(ctx, tx, m.ToHiveID, id, m.Date, now); err != nil {
			return err
		}
		status, changed := QueenActive, date
		if q.Status == QueenVirgin {
			status = QueenVirgin
		}
		if status == q.Status {
			changed = FormatTime(q.StatusChangedAt)
		}
		_, err = tx.ExecContext(ctx, `UPDATE queens SET hive_id = ?, installed_at = ?, replaced_at = NULL, status = ?, status_changed_at = ?,
			updated_at = ? WHERE id = ?`, m.ToHiveID, date, status, changed, FormatTime(now), id)
		if err != nil {
			return fmt.Errorf("store: transfer queen: %w", err)
		}
		to := m.ToHiveID
		return insertQueenEvent(ctx, tx, s.newID(), id, q.HiveID, &to, m.Date, QueenTransfer, m.Notes)
	})
	if err != nil {
		return Queen{}, nil, err
	}
	if m.ToHiveID != "" {
		return s.QueenHistory(ctx, actor, id)
	}
	q, err := getQueen(ctx, s.db, Owner(keeper), id)
	if err != nil {
		return Queen{}, nil, err
	}
	q.Role = ""
	events, err := queenEvents(ctx, s.db, actor, []string{id}, "")
	if err != nil {
		return Queen{}, nil, err
	}
	return q, events[id], nil
}

// checkSplitQueen checks queenId of a split of mother: only with
// MOVED_TO_NEW, and the current queen of the mother.
func checkSplitQueen(ctx context.Context, tx *sql.Tx, mother string, in SplitInput) error {
	if in.QueenID == "" {
		return nil
	}
	if in.QueenDisposition != "MOVED_TO_NEW" {
		return &SplitError{Msg: "queenId only goes with MOVED_TO_NEW"}
	}
	var n int
	err := tx.QueryRowContext(ctx, `SELECT count(*) FROM queens WHERE id = ? AND hive_id = ? AND status IN ('ACTIVE', 'VIRGIN')`,
		in.QueenID, mother).Scan(&n)
	if err != nil {
		return fmt.Errorf("store: split: %w", err)
	}
	if n == 0 {
		return &SplitError{Msg: "Queen is not the current queen of the source hive"}
	}
	return nil
}

// moveQueenOnSplit moves the queen queenID, or the current queen of
// mother, into daughter with an event SPLIT; without one nothing moves.
// As for TransferQueen, the keeper of the daughter must be hers (else
// ErrQueenOtherOwner).
func (s *Store) moveQueenOnSplit(ctx context.Context, tx *sql.Tx, mother, daughter, queenID string, date, now time.Time) error {
	if queenID == "" {
		err := tx.QueryRowContext(ctx, `SELECT id FROM queens WHERE hive_id = ? AND status IN ('ACTIVE', 'VIRGIN')`, mother).Scan(&queenID)
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("store: split: %w", err)
		}
	}
	var queenOwner string
	if err := tx.QueryRowContext(ctx, `SELECT owner_sub FROM queens WHERE id = ?`, queenID).Scan(&queenOwner); err != nil {
		return fmt.Errorf("store: split: %w", err)
	}
	keeper, err := keeperOf(ctx, tx, daughter)
	if err != nil {
		return err
	}
	if keeper != queenOwner {
		return ErrQueenOtherOwner
	}
	_, err = tx.ExecContext(ctx, `UPDATE queens SET hive_id = ?, installed_at = ?, updated_at = ? WHERE id = ?`,
		daughter, FormatTime(date), FormatTime(now), queenID)
	if err != nil {
		return fmt.Errorf("store: split: %w", err)
	}
	return insertQueenEvent(ctx, tx, s.newID(), queenID, &mother, &daughter, date, QueenSplit, nil)
}

// splitQueensSQL selects the queens a split moved from :mother into
// :daughter.
const splitQueensSQL = `SELECT queen_id FROM queen_events WHERE kind = 'SPLIT' AND from_hive_id = :mother AND to_hive_id = :daughter`

// returnQueenOnUndo moves every queen a split moved into daughter and
// still there back to mother with an event SPLIT_UNDO, whatever her status:
// deleting the daughter must never take her and her history with it.
// installed_at is again the one of her last arrival in the mother. Should
// the mother have a current queen of her own by now, a current one coming
// back is REPLACED: the later requeening stands.
func (s *Store) returnQueenOnUndo(ctx context.Context, tx *sql.Tx, mother, daughter string, now time.Time) error {
	rows, err := tx.QueryContext(ctx, `SELECT id, status FROM queens WHERE hive_id = :daughter AND id IN (`+splitQueensSQL+`) ORDER BY id`,
		sql.Named("daughter", daughter), sql.Named("mother", mother))
	if err != nil {
		return fmt.Errorf("store: undo split: %w", err)
	}
	type back struct{ id, status string }
	var list []back
	for rows.Next() {
		var b back
		if err := rows.Scan(&b.id, &b.status); err != nil {
			rows.Close()
			return fmt.Errorf("store: undo split: %w", err)
		}
		list = append(list, b)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return fmt.Errorf("store: undo split: %w", err)
	}
	stamp := FormatTime(now)
	for _, b := range list {
		var installed sql.NullString
		err = tx.QueryRowContext(ctx, `SELECT date FROM queen_events WHERE queen_id = ? AND to_hive_id = ? AND kind <> 'SPLIT_UNDO'
			ORDER BY date DESC, rowid DESC LIMIT 1`, b.id, mother).Scan(&installed)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return fmt.Errorf("store: undo split: %w", err)
		}
		taken := 0
		if isCurrentQueen(b.status) {
			if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM queens WHERE hive_id = ? AND status IN ('ACTIVE', 'VIRGIN')`, mother).Scan(&taken); err != nil {
				return fmt.Errorf("store: undo split: %w", err)
			}
		}
		if taken > 0 {
			_, err = tx.ExecContext(ctx, `UPDATE queens SET hive_id = ?, installed_at = ?, status = 'REPLACED', replaced_at = ?, status_changed_at = ?,
				updated_at = ? WHERE id = ?`, mother, installed, stamp, stamp, stamp, b.id)
		} else {
			_, err = tx.ExecContext(ctx, `UPDATE queens SET hive_id = ?, installed_at = ?, updated_at = ? WHERE id = ?`, mother, installed, stamp, b.id)
		}
		if err != nil {
			return fmt.Errorf("store: undo split: %w", err)
		}
		if err := insertQueenEvent(ctx, tx, s.newID(), b.id, &daughter, &mother, now, QueenSplitUndo, nil); err != nil {
			return err
		}
	}
	return nil
}

// QueenExport is an own queen with all her events, oldest first.
type QueenExport struct {
	Queen
	Events []QueenEvent
}

// ownQueens returns the queens of keeper sub with their events.
func (s *Store) ownQueens(ctx context.Context, sub string) ([]QueenExport, error) {
	list, err := queryQueens(ctx, s.db, `SELECT `+queenOnlyColumns+` FROM queens q
		WHERE q.owner_sub = ? ORDER BY q.created_at, q.id`, sub)
	if err != nil {
		return nil, err
	}
	rows, err := s.db.QueryContext(ctx, `SELECT e.id, e.queen_id, e.from_hive_id, e.to_hive_id, e.date, e.kind, e.notes FROM queen_events e
		JOIN queens q ON q.id = e.queen_id WHERE q.owner_sub = ? ORDER BY e.date, e.rowid`, sub)
	if err != nil {
		return nil, fmt.Errorf("store: export queens: %w", err)
	}
	defer rows.Close()
	events := map[string][]QueenEvent{}
	for rows.Next() {
		var e QueenEvent
		var from, to, notes sql.NullString
		var date string
		if err := rows.Scan(&e.ID, &e.QueenID, &from, &to, &date, &e.Kind, &notes); err != nil {
			return nil, fmt.Errorf("store: export queens: %w", err)
		}
		e.FromHiveID, e.ToHiveID, e.Notes = optString(from), optString(to), optString(notes)
		if e.Date, err = parseTime(date); err != nil {
			return nil, err
		}
		events[e.QueenID] = append(events[e.QueenID], e)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: export queens: %w", err)
	}
	out := make([]QueenExport, len(list))
	for i, q := range list {
		q.Role = ""
		out[i] = QueenExport{Queen: q, Events: events[q.ID]}
		if out[i].Events == nil {
			out[i].Events = []QueenEvent{}
		}
	}
	return out, nil
}
