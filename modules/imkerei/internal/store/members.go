package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
)

// StatusMemberActive is the only status of a share: helpers are added
// from the directory, there are no invitations to accept.
const StatusMemberActive = "ACTIVE"

// MissingRetention is how long a share stays after its subject went
// missing from the member directory. It stops counting at once; the delay
// keeps a short lock or a faulty answer of the core from wiping the
// shares of the whole club.
const MissingRetention = 30 * 24 * time.Hour

var (
	// ErrSelf means the owner tried to share an apiary with itself.
	ErrSelf = errors.New("store: the owner cannot be a member")
	// ErrAlreadyMember means the subject is a member already.
	ErrAlreadyMember = errors.New("store: already a member")
)

// Member is a share of an apiary with a helper (ApiaryMember of
// Stockkarte). Sub is the pairwise subject of the helper; its name is not
// stored.
type Member struct {
	ID       string
	ApiaryID string
	Sub      string
	Role     Role
	Status   string
	JoinedAt time.Time
	// MissingSince is when the subject went missing from the directory,
	// nil while it is there.
	MissingSince *time.Time
}

const memberColumns = `m.id, m.apiary_id, m.member_sub, m.role, m.status, m.joined_at, m.missing_since`

func scanMember(row scanner) (Member, error) {
	var m Member
	var joined string
	var missing sql.NullString
	if err := row.Scan(&m.ID, &m.ApiaryID, &m.Sub, &m.Role, &m.Status, &joined, &missing); err != nil {
		return Member{}, err
	}
	var err error
	if m.JoinedAt, err = parseTime(joined); err != nil {
		return Member{}, err
	}
	if missing.Valid {
		t, err := parseTime(missing.String)
		if err != nil {
			return Member{}, err
		}
		m.MissingSince = &t
	}
	return m, nil
}

func (s *Store) queryMembers(ctx context.Context, q string, args ...any) ([]Member, error) {
	rows, err := s.db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, fmt.Errorf("store: members: %w", err)
	}
	defer rows.Close()
	list := []Member{}
	for rows.Next() {
		m, err := scanMember(rows)
		if err != nil {
			return nil, fmt.Errorf("store: members: %w", err)
		}
		list = append(list, m)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: members: %w", err)
	}
	return list, nil
}

// Members returns the shares of apiary id that count (the subject is in
// the directory), newest first. Only the owner may list them.
func (s *Store) Members(ctx context.Context, actor Actor, id string) ([]Member, error) {
	if _, err := ownApiary(ctx, s.db, actor, id); err != nil {
		return nil, err
	}
	return s.queryMembers(ctx, `SELECT `+memberColumns+` FROM apiary_members m
		WHERE m.apiary_id = ? AND m.missing_since IS NULL ORDER BY m.joined_at DESC, m.id`, id)
}

// HasShares reports whether an apiary of someone else is shared with sub,
// whether the share counts right now or not: only then does the directory
// matter for what sub reaches.
func (s *Store) HasShares(ctx context.Context, sub string) (bool, error) {
	var has bool
	err := s.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM apiary_members WHERE member_sub = ?)`, sub).Scan(&has)
	if err != nil {
		return false, fmt.Errorf("store: has shares: %w", err)
	}
	return has, nil
}

// AddMember shares apiary id, which actor must own, with the subject sub
// in role (RoleEditor or RoleViewer). The caller checks that sub is in the
// directory. ErrSelf for the owner, ErrAlreadyMember for a second share.
func (s *Store) AddMember(ctx context.Context, actor Actor, id, sub string, role Role) (Member, error) {
	if role != RoleEditor && role != RoleViewer {
		return Member{}, fmt.Errorf("store: invalid member role %q", role)
	}
	m := Member{ID: s.newID(), ApiaryID: id, Sub: sub, Role: role, Status: StatusMemberActive, JoinedAt: s.now().UTC().Truncate(time.Millisecond)}
	err := inTx(ctx, s.db, func(tx *sql.Tx) error {
		if _, err := ownApiary(ctx, tx, actor, id); err != nil {
			return err
		}
		if sub == actor.Sub {
			return ErrSelf
		}
		var one int
		err := tx.QueryRowContext(ctx, `SELECT 1 FROM apiary_members WHERE apiary_id = ? AND member_sub = ?`, id, sub).Scan(&one)
		if err == nil {
			return ErrAlreadyMember
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return fmt.Errorf("store: add member: %w", err)
		}
		_, err = tx.ExecContext(ctx, `INSERT INTO apiary_members (id, apiary_id, member_sub, role, status, joined_at) VALUES (?, ?, ?, ?, ?, ?)`,
			m.ID, id, sub, role, m.Status, FormatTime(m.JoinedAt))
		if err != nil {
			return fmt.Errorf("store: add member: %w", err)
		}
		return nil
	})
	if err != nil {
		return Member{}, err
	}
	return m, nil
}

// getMember returns share memberID of apiary id if it counts, or
// ErrNotFound.
func getMember(ctx context.Context, q querier, id, memberID string) (Member, error) {
	m, err := scanMember(q.QueryRowContext(ctx, `SELECT `+memberColumns+` FROM apiary_members m
		WHERE m.id = ? AND m.apiary_id = ? AND m.missing_since IS NULL`, memberID, id))
	if errors.Is(err, sql.ErrNoRows) {
		return Member{}, ErrNotFound
	}
	if err != nil {
		return Member{}, fmt.Errorf("store: member: %w", err)
	}
	return m, nil
}

// UpdateMember sets the role of share memberID of apiary id, which actor
// must own. An empty role changes nothing. A share of another apiary is
// ErrNotFound.
func (s *Store) UpdateMember(ctx context.Context, actor Actor, id, memberID string, role Role) (Member, error) {
	if role != "" && role != RoleEditor && role != RoleViewer {
		return Member{}, fmt.Errorf("store: invalid member role %q", role)
	}
	var m Member
	err := inTx(ctx, s.db, func(tx *sql.Tx) error {
		if _, err := ownApiary(ctx, tx, actor, id); err != nil {
			return err
		}
		var err error
		if m, err = getMember(ctx, tx, id, memberID); err != nil {
			return err
		}
		if role == "" || role == m.Role {
			return nil
		}
		if _, err := tx.ExecContext(ctx, `UPDATE apiary_members SET role = ? WHERE id = ?`, role, m.ID); err != nil {
			return fmt.Errorf("store: update member: %w", err)
		}
		m.Role = role
		return nil
	})
	if err != nil {
		return Member{}, err
	}
	return m, nil
}

// RemoveMember ends share memberID of apiary id, which actor must own.
func (s *Store) RemoveMember(ctx context.Context, actor Actor, id, memberID string) error {
	return inTx(ctx, s.db, func(tx *sql.Tx) error {
		if _, err := ownApiary(ctx, tx, actor, id); err != nil {
			return err
		}
		if _, err := getMember(ctx, tx, id, memberID); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM apiary_members WHERE id = ?`, memberID); err != nil {
			return fmt.Errorf("store: remove member: %w", err)
		}
		return nil
	})
}

// LeaveApiary ends the share of apiary id with sub: a helper leaves.
// ErrNotFound if sub is no helper there. Leaving only takes access away,
// so it works whether or not shares count right now.
func (s *Store) LeaveApiary(ctx context.Context, sub, id string) error {
	res, err := s.db.ExecContext(ctx, `DELETE FROM apiary_members WHERE apiary_id = ? AND member_sub = ?`, id, sub)
	if err != nil {
		return fmt.Errorf("store: leave apiary: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("store: leave apiary: %w", err)
	}
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

// Reconciled counts what Reconcile changed.
type Reconciled struct {
	// Missing shares stopped counting, Back ones count again, Deleted
	// ones were removed after MissingRetention.
	Missing, Back, Deleted int
	// Unlinked inspections, actions, moves, quick checks and varroa counts forgot a creator
	// missing for MissingRetention.
	Unlinked int
}

// Directory is a fresh directory of the core as Reconcile needs it.
type Directory interface {
	// Allowed reports whether a share of an apiary of owner with sub
	// counts: sub is a member, or a helper of owner.
	Allowed(owner, sub string) bool
	// Known reports whether sub is a member or a helper of anyone.
	Known(sub string) bool
}

// Reconcile matches the shares with the directory after a successful
// fetch. The directory client calls it only with a directory it has
// fetched, never with an unknown or stale one (fail closed). A share
// counts while dir.Allowed(keeper, helper): shares that do not get
// missing_since (and stop counting), shares that do again lose it, and
// shares missing for MissingRetention are deleted.
//
// The link to the creator of an inspection or action at an apiary of
// someone else goes by the subject, not by the apiary, so it does not
// depend on where the hive stands today: once the creator has been missing
// from the directory (dir.Known) for MissingRetention and no share of it is
// left, its inspections, actions, moves, quick checks and varroa counts at apiaries of others
// forget it; they stay with the hive. The time it went missing is kept in
// missing_authors, also for helpers who left or were removed before.
func (s *Store) Reconcile(ctx context.Context, dir Directory) (Reconciled, error) {
	var r Reconciled
	now := s.now()
	err := inTx(ctx, s.db, func(tx *sql.Tx) error {
		pairs, err := memberPairs(ctx, tx)
		if err != nil {
			return err
		}
		for _, p := range pairs {
			here := dir.Allowed(p.owner, p.sub)
			q := `UPDATE apiary_members SET missing_since = ? WHERE member_sub = ? AND missing_since IS NULL
				AND apiary_id IN (SELECT id FROM apiaries WHERE owner_sub = ?)`
			args := []any{FormatTime(now), p.sub, p.owner}
			if here {
				q = `UPDATE apiary_members SET missing_since = NULL WHERE member_sub = ? AND missing_since IS NOT NULL
				AND apiary_id IN (SELECT id FROM apiaries WHERE owner_sub = ?)`
				args = args[1:]
			}
			res, err := tx.ExecContext(ctx, q, args...)
			if err != nil {
				return fmt.Errorf("store: reconcile: %w", err)
			}
			n, err := res.RowsAffected()
			if err != nil {
				return fmt.Errorf("store: reconcile: %w", err)
			}
			if here {
				r.Back += int(n)
			} else {
				r.Missing += int(n)
			}
		}
		expired := FormatTime(now.Add(-MissingRetention))
		res, err := tx.ExecContext(ctx, `DELETE FROM apiary_members WHERE missing_since IS NOT NULL AND missing_since <= ?`, expired)
		if err != nil {
			return fmt.Errorf("store: reconcile: %w", err)
		}
		n, err := res.RowsAffected()
		if err != nil {
			return fmt.Errorf("store: reconcile: %w", err)
		}
		r.Deleted = int(n)
		if r.Unlinked, err = unlinkMissingAuthors(ctx, tx, dir.Known, now); err != nil {
			return err
		}
		return nil
	})
	if err != nil {
		return Reconciled{}, err
	}
	return r, nil
}

// otherAuthors selects the rows of one of authoredTables at an apiary of
// someone else than their creator, with the alias t for the table.
// Inspections, actions and moves reach their apiary through their hive,
// quick checks and varroa counts directly.
func otherAuthors(table string) string {
	apiary := `JOIN hives h ON h.id = t.hive_id JOIN apiaries a ON a.id = h.apiary_id`
	if table == "quick_checks" || table == "varroa_counts" {
		apiary = `JOIN apiaries a ON a.id = t.apiary_id`
	}
	return `FROM ` + table + ` t ` + apiary + `
	WHERE t.created_by_sub IS NOT NULL AND a.owner_sub <> t.created_by_sub`
}

// dropUnlinkedClientIDs clears the client ids of actions that lost their
// author: no repeat can find them any more.
func dropUnlinkedClientIDs(ctx context.Context, tx *sql.Tx) error {
	_, err := tx.ExecContext(ctx, `UPDATE actions SET client_id = NULL, client_hash = NULL WHERE created_by_sub IS NULL AND client_id IS NOT NULL`)
	return err
}

// authoredTables are the tables with a link to their creator.
var authoredTables = []string{"inspections", "actions", "quick_checks", "varroa_counts", "hive_moves"}

// unlinkMissingAuthors notes the creators of inspections, actions,
// moves, quick checks and varroa counts at apiaries of others that are missing from the directory
// (present is false) and unlinks those missing for MissingRetention
// without a share left. It returns the number of unlinked rows.
func unlinkMissingAuthors(ctx context.Context, tx *sql.Tx, present func(sub string) bool, now time.Time) (int, error) {
	var union []string
	for _, table := range authoredTables {
		union = append(union, `SELECT t.created_by_sub `+otherAuthors(table))
	}
	// The table names are constants of this package.
	authors, err := querySubs(ctx, tx, strings.Join(union, ` UNION `))
	if err != nil {
		return 0, err
	}
	missing := []string{}
	for _, sub := range authors {
		if !present(sub) {
			missing = append(missing, sub)
		}
	}
	list := idList(missing)
	// Back, or nothing left to unlink: forget the time.
	if _, err := tx.ExecContext(ctx, `DELETE FROM missing_authors WHERE sub NOT IN (SELECT value FROM json_each(?))`, list); err != nil {
		return 0, fmt.Errorf("store: reconcile: %w", err)
	}
	// The first time missing; a share that went missing before counts
	// from then, so link and share end together.
	if _, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO missing_authors (sub, missing_since)
		SELECT j.value, COALESCE((SELECT MIN(m.missing_since) FROM apiary_members m WHERE m.member_sub = j.value), ?)
		FROM json_each(?) j`, FormatTime(now), list); err != nil {
		return 0, fmt.Errorf("store: reconcile: %w", err)
	}
	expired := sql.Named("expired", FormatTime(now.Add(-MissingRetention)))
	const due = `SELECT ma.sub FROM missing_authors ma WHERE ma.missing_since <= :expired
		AND NOT EXISTS (SELECT 1 FROM apiary_members m WHERE m.member_sub = ma.sub)`
	unlinked := 0
	for _, table := range authoredTables {
		// The table names are constants of this package.
		res, err := tx.ExecContext(ctx, `UPDATE `+table+` SET created_by_sub = NULL WHERE id IN (
			SELECT t.id `+otherAuthors(table)+` AND t.created_by_sub IN (`+due+`))`, expired)
		if err != nil {
			return 0, fmt.Errorf("store: reconcile: %w", err)
		}
		n, err := res.RowsAffected()
		if err != nil {
			return 0, fmt.Errorf("store: reconcile: %w", err)
		}
		unlinked += int(n)
	}
	if err := dropUnlinkedClientIDs(ctx, tx); err != nil {
		return 0, fmt.Errorf("store: reconcile: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM missing_authors WHERE sub IN (`+due+`)`, expired); err != nil {
		return 0, fmt.Errorf("store: reconcile: %w", err)
	}
	return unlinked, nil
}

// sharePair is keeper – helper of a share.
type sharePair struct{ owner, sub string }

func memberPairs(ctx context.Context, tx *sql.Tx) ([]sharePair, error) {
	rows, err := tx.QueryContext(ctx, `SELECT DISTINCT a.owner_sub, m.member_sub FROM apiary_members m JOIN apiaries a ON a.id = m.apiary_id`)
	if err != nil {
		return nil, fmt.Errorf("store: reconcile: %w", err)
	}
	defer rows.Close()
	var pairs []sharePair
	for rows.Next() {
		var p sharePair
		if err := rows.Scan(&p.owner, &p.sub); err != nil {
			return nil, fmt.Errorf("store: reconcile: %w", err)
		}
		pairs = append(pairs, p)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: reconcile: %w", err)
	}
	return pairs, nil
}

// querySubs returns the subjects of the one column of q.
func querySubs(ctx context.Context, tx *sql.Tx, q string) ([]string, error) {
	rows, err := tx.QueryContext(ctx, q)
	if err != nil {
		return nil, fmt.Errorf("store: reconcile: %w", err)
	}
	defer rows.Close()
	var subs []string
	for rows.Next() {
		var sub string
		if err := rows.Scan(&sub); err != nil {
			return nil, fmt.Errorf("store: reconcile: %w", err)
		}
		subs = append(subs, sub)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: reconcile: %w", err)
	}
	return subs, nil
}

// ApiaryExport is an own apiary with all its hives, shares, batch
// inspections, quick checks and harvests, oldest first.
type ApiaryExport struct {
	Apiary
	Hives       []HiveExport
	Members     []Member
	Batches     []Batch
	QuickChecks []QuickCheck
	Harvests    []Harvest
}

// HiveExport is a hive with its boxes and all its inspections, actions
// (those at inspections too), moves and varroa counts, oldest first.
type HiveExport struct {
	Hive
	Inspections  []Inspection
	Actions      []Action
	Moves        []Move
	VarroaCounts []VarroaCount
}

// AuthoredInspection is an inspection a subject created at an apiary of
// someone else: only the link, the content belongs to the keeper.
type AuthoredInspection struct {
	ID, ApiaryID, HiveID string
	Date                 time.Time
	Status               string
}

// Export is everything stored for one subject (/vos/export).
type Export struct {
	// Apiaries are the apiaries it owns.
	Apiaries []ApiaryExport
	// Memberships are its shares of apiaries of others.
	Memberships []Member
	// Authored are the inspections it created at apiaries of others.
	Authored []AuthoredInspection
	// AuthoredActions are the actions it created at apiaries of others.
	AuthoredActions []AuthoredAction
	// AuthoredQuickChecks are the quick checks it created at apiaries of
	// others.
	AuthoredQuickChecks []AuthoredQuickCheck
	// AuthoredMoves are the moves of hives it made at apiaries of others.
	AuthoredMoves []AuthoredMove
	// AuthoredVarroaCounts are the varroa counts it made at apiaries of
	// others.
	AuthoredVarroaCounts []AuthoredVarroaCount
	// VarroaThresholds are its own varroa thresholds, nil if it never
	// stored or confirmed any.
	VarroaThresholds *VarroaThresholds
	// AuthorMissingSince is when it went missing from the directory as
	// the creator of inspections, actions, moves, quick checks or varroa counts at apiaries of
	// others, nil if not.
	AuthorMissingSince *time.Time
	// FeedTypes are its own feed types, by label.
	FeedTypes []UserFeedType
	// TreatmentProducts are its own products, by name.
	TreatmentProducts []TreatmentProduct
	// StockItems are its items with their movements, oldest first.
	StockItems []StockItemExport
	// HoneyLots are its lots with confirmation and fillings, JarTypes its
	// jar types with their parts, both oldest first.
	HoneyLots []HoneyLot
	JarTypes  []JarType
	// HeldRecords are its held entries of the medicine record, by date.
	HeldRecords []HeldRecord
	// KeeperProfile is its keeper data, nil if it has none.
	KeeperProfile *KeeperProfile
	// Attachments are its receipts, held ones included, oldest first.
	Attachments []Attachment
	// SalesSettings is its setting of sales, nil without one; Sales are
	// its sales and reversals with their lines, oldest first, also those
	// kept after /vos/erase; Customers are its customers.
	SalesSettings *SalesSettingsExport
	Sales         []Sale
	Customers     []Customer
	// DatevSettings are its settings of the DATEV export, nil without.
	DatevSettings *DatevSettings
	// Queens are its queens with their events, oldest first.
	Queens []QueenExport
	// Tasks are the tasks at its own apiaries, oldest first;
	// TaskSettings its setting of notifications, nil without one.
	Tasks        []Task
	TaskSettings *TaskSettingsExport
}

// TaskSettingsExport is the stored setting of tasks of a subject.
type TaskSettingsExport struct{ Notify bool }

// StockItemExport is an item with all its movements.
type StockItemExport struct {
	StockItem
	Movements []StockMovement
}

// Export returns everything stored for sub.
func (s *Store) Export(ctx context.Context, sub string) (Export, error) {
	owner := sql.Named("sub", sub)
	apiaries, err := s.queryApiaries(ctx, `SELECT `+apiaryColumns+` FROM apiaries a JOIN (SELECT 'OWNER' AS role) x
		WHERE a.owner_sub = :sub ORDER BY a.name, a.id`, owner)
	if err != nil {
		return Export{}, err
	}
	hives, err := s.queryHives(ctx, `SELECT `+hiveColumns+` FROM hives h JOIN apiaries a ON a.id = h.apiary_id JOIN (SELECT 'OWNER' AS role) x
		WHERE a.owner_sub = :sub ORDER BY h.name, h.id`, owner)
	if err != nil {
		return Export{}, err
	}
	if err := fillHives(ctx, s.db, hives, true); err != nil {
		return Export{}, err
	}
	inspections, err := queryInspections(ctx, s.db, `SELECT `+inspectionColumns+` FROM inspections i JOIN hives h ON h.id = i.hive_id
		JOIN apiaries a ON a.id = h.apiary_id JOIN (SELECT 'OWNER' AS role) x
		WHERE a.owner_sub = :sub ORDER BY i.date, i.id`, owner)
	if err != nil {
		return Export{}, err
	}
	actions, err := queryActions(ctx, s.db, `SELECT `+actionColumns+` FROM actions ac JOIN hives h ON h.id = ac.hive_id
		JOIN apiaries a ON a.id = h.apiary_id JOIN (SELECT 'OWNER' AS role) x`+actionDetails+`
		WHERE a.owner_sub = :sub ORDER BY ac.date, ac.id`, owner)
	if err != nil {
		return Export{}, err
	}
	moves, err := queryMoves(ctx, s.db, `SELECT `+moveColumns+` FROM hive_moves m JOIN hives h ON h.id = m.hive_id
		JOIN apiaries a ON a.id = h.apiary_id WHERE a.owner_sub = :sub ORDER BY m.date, m.rowid`, owner)
	if err != nil {
		return Export{}, err
	}
	members, err := s.queryMembers(ctx, `SELECT `+memberColumns+` FROM apiary_members m JOIN apiaries a ON a.id = m.apiary_id
		WHERE a.owner_sub = :sub ORDER BY m.joined_at, m.id`, owner)
	if err != nil {
		return Export{}, err
	}
	batches, err := s.ownBatches(ctx, sub)
	if err != nil {
		return Export{}, err
	}
	checks, err := s.ownQuickChecks(ctx, sub)
	if err != nil {
		return Export{}, err
	}
	harvests, err := s.ownHarvests(ctx, sub)
	if err != nil {
		return Export{}, err
	}
	counts, err := s.ownVarroaCounts(ctx, sub)
	if err != nil {
		return Export{}, err
	}
	out := Export{Apiaries: make([]ApiaryExport, 0, len(apiaries))}
	for _, a := range apiaries {
		e := ApiaryExport{Apiary: a, Hives: []HiveExport{}, Members: []Member{}, Batches: []Batch{}, QuickChecks: []QuickCheck{},
			Harvests: []Harvest{}}
		for _, h := range harvests {
			if h.ApiaryID == a.ID {
				e.Harvests = append(e.Harvests, h)
			}
		}
		for _, b := range batches {
			if b.ApiaryID == a.ID {
				e.Batches = append(e.Batches, b)
			}
		}
		for _, c := range checks {
			if c.ApiaryID == a.ID {
				e.QuickChecks = append(e.QuickChecks, c)
			}
		}
		for _, h := range hives {
			if h.ApiaryID != a.ID {
				continue
			}
			he := HiveExport{Hive: h, Inspections: []Inspection{}, Actions: []Action{}, Moves: []Move{}, VarroaCounts: []VarroaCount{}}
			for _, m := range moves {
				if m.HiveID == h.ID {
					he.Moves = append(he.Moves, m)
				}
			}
			for _, c := range counts {
				if c.HiveID == h.ID {
					he.VarroaCounts = append(he.VarroaCounts, c)
				}
			}
			for _, in := range inspections {
				if in.HiveID == h.ID {
					he.Inspections = append(he.Inspections, in)
				}
			}
			for _, ac := range actions {
				if ac.HiveID == h.ID {
					he.Actions = append(he.Actions, ac)
				}
			}
			e.Hives = append(e.Hives, he)
		}
		for _, m := range members {
			if m.ApiaryID == a.ID {
				e.Members = append(e.Members, m)
			}
		}
		out.Apiaries = append(out.Apiaries, e)
	}
	out.Memberships, err = s.queryMembers(ctx, `SELECT `+memberColumns+` FROM apiary_members m
		WHERE m.member_sub = :sub ORDER BY m.joined_at, m.id`, owner)
	if err != nil {
		return Export{}, err
	}
	if out.Authored, err = s.authored(ctx, sub); err != nil {
		return Export{}, err
	}
	if out.AuthoredActions, err = s.authoredActions(ctx, sub); err != nil {
		return Export{}, err
	}
	if out.AuthoredQuickChecks, err = s.authoredQuickChecks(ctx, sub); err != nil {
		return Export{}, err
	}
	if out.AuthoredMoves, err = s.authoredMoves(ctx, sub); err != nil {
		return Export{}, err
	}
	if out.Tasks, err = s.ownTasks(ctx, sub); err != nil {
		return Export{}, err
	}
	var notify bool
	err = s.db.QueryRowContext(ctx, `SELECT notify FROM task_settings WHERE sub = ?`, sub).Scan(&notify)
	switch {
	case err == nil:
		out.TaskSettings = &TaskSettingsExport{Notify: notify}
	case !errors.Is(err, sql.ErrNoRows):
		return Export{}, fmt.Errorf("store: export task settings: %w", err)
	}
	if out.AuthoredVarroaCounts, err = s.authoredVarroaCounts(ctx, sub); err != nil {
		return Export{}, err
	}
	if out.VarroaThresholds, err = s.ownVarroaThresholds(ctx, sub); err != nil {
		return Export{}, err
	}
	if out.FeedTypes, err = ownerFeedTypes(ctx, s.db, sub); err != nil {
		return Export{}, err
	}
	if err := s.exportStock(ctx, sub, &out); err != nil {
		return Export{}, err
	}
	if out.HoneyLots, out.JarTypes, err = s.ownLotsAndJarTypes(ctx, sub); err != nil {
		return Export{}, err
	}
	if out.KeeperProfile, err = keeperProfile(ctx, s.db, sub); err != nil {
		return Export{}, err
	}
	if out.Attachments, err = exportAttachments(ctx, s.db, sub); err != nil {
		return Export{}, err
	}
	if out.SalesSettings, out.Sales, out.Customers, err = s.salesExport(ctx, sub); err != nil {
		return Export{}, err
	}
	if out.DatevSettings, err = datevExport(ctx, s.db, sub); err != nil {
		return Export{}, err
	}
	if out.Queens, err = s.ownQueens(ctx, sub); err != nil {
		return Export{}, err
	}
	var missing string
	err = s.db.QueryRowContext(ctx, `SELECT missing_since FROM missing_authors WHERE sub = ?`, sub).Scan(&missing)
	switch {
	case errors.Is(err, sql.ErrNoRows):
	case err != nil:
		return Export{}, fmt.Errorf("store: export: %w", err)
	default:
		t, err := parseTime(missing)
		if err != nil {
			return Export{}, err
		}
		out.AuthorMissingSince = &t
	}
	return out, nil
}

// exportStock fills the products, stock and held entries of sub into out.
func (s *Store) exportStock(ctx context.Context, sub string, out *Export) error {
	var err error
	if out.TreatmentProducts, err = queryProducts(ctx, s.db, `SELECT `+productColumns+` FROM treatment_products p
		WHERE p.owner_sub = ? ORDER BY p.name, p.id`, sub); err != nil {
		return err
	}
	items, err := queryItems(ctx, s.db, `SELECT `+itemColumns+itemsFrom+`WHERE i.owner_sub = ? ORDER BY i.created_at, i.id`, sub)
	if err != nil {
		return err
	}
	movements, err := queryMovements(ctx, s.db, `SELECT `+movementColumns+movementsFrom+`JOIN stock_items i ON i.id = m.item_id
		WHERE i.owner_sub = ? ORDER BY m.date, m.created_at, m.id`, sub)
	if err != nil {
		return err
	}
	out.StockItems = make([]StockItemExport, 0, len(items))
	for _, it := range items {
		e := StockItemExport{StockItem: it, Movements: []StockMovement{}}
		for _, m := range movements {
			if m.ItemID == it.ID {
				e.Movements = append(e.Movements, m)
			}
		}
		out.StockItems = append(out.StockItems, e)
	}
	out.HeldRecords, err = heldRecords(ctx, s.db, sub, "", nil, nil)
	return err
}

// authored returns the inspections sub created at apiaries of others.
func (s *Store) authored(ctx context.Context, sub string) ([]AuthoredInspection, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT i.id, h.apiary_id, i.hive_id, i.date, i.status FROM inspections i
		JOIN hives h ON h.id = i.hive_id JOIN apiaries a ON a.id = h.apiary_id
		WHERE i.created_by_sub = :sub AND a.owner_sub <> :sub ORDER BY i.date, i.id`, sql.Named("sub", sub))
	if err != nil {
		return nil, fmt.Errorf("store: authored inspections: %w", err)
	}
	defer rows.Close()
	list := []AuthoredInspection{}
	for rows.Next() {
		var a AuthoredInspection
		var date string
		if err := rows.Scan(&a.ID, &a.ApiaryID, &a.HiveID, &date, &a.Status); err != nil {
			return nil, fmt.Errorf("store: authored inspections: %w", err)
		}
		if a.Date, err = parseTime(date); err != nil {
			return nil, err
		}
		list = append(list, a)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: authored inspections: %w", err)
	}
	return list, nil
}

// Erase deletes everything stored for sub (/vos/erase): its apiaries with
// their hives, boxes, inspections, actions, batch inspections, quick
// checks, varroa counts, harvests and shares, its varroa thresholds, its honey lots with their fillings, its jar
// types, its feed types, treatment products and stock, its shares of
// apiaries of others, and the link to it as the creator of inspections,
// actions, moves, quick checks and varroa counts there (they stay with their keeper) with the
// time it went missing, its keeper data, its customers with their links to
// sales, its setting of sales and its queens with their events. Its sales stay until their
// retain_until (Art. 17(3)(b) GDPR). Its purchases of veterinary medicines and the
// treatments at its hives are held for the medicine record first, as long
// as the record lasts (holdEnd, Art. 17(3)(b) GDPR); the held entries stay,
// and with them the protected receipts of the purchases, unchanged. The
// other receipts go with their movements and lots (triggers), protected
// ones without hold here; their files go with files.Collect after the
// commit.
// Erasing a subject without data is no error.
func (s *Store) Erase(ctx context.Context, sub string) error {
	now := s.now()
	return inTx(ctx, s.db, func(tx *sql.Tx) error {
		if err := holdAcquisitions(ctx, tx, s.loc, now, sub); err != nil {
			return err
		}
		if err := holdAdministrations(ctx, tx, s.loc, now, sub, ""); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM apiaries WHERE owner_sub = ?`, sub); err != nil {
			return fmt.Errorf("store: erase: %w", err)
		}
		// Queens without a hive are left; those in hives went with them.
		if _, err := tx.ExecContext(ctx, `DELETE FROM queens WHERE owner_sub = ?`, sub); err != nil {
			return fmt.Errorf("store: erase: %w", err)
		}
		// R4 (open): lots and fillings go with the keeper like everything
		// else; a hold until the end of their period would start here.
		// Fillings and their movements go with the lots, before the jar
		// types and items they name.
		for _, table := range []string{"honey_lots", "jar_types"} {
			if _, err := tx.ExecContext(ctx, `DELETE FROM `+table+` WHERE owner_sub = ?`, sub); err != nil {
				return fmt.Errorf("store: erase: %w", err)
			}
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM stock_items WHERE owner_sub = ?`, sub); err != nil {
			return fmt.Errorf("store: erase: %w", err)
		}
		if err := deleteProducts(ctx, tx, `SELECT id FROM treatment_products WHERE owner_sub = ?`, sub); err != nil {
			return err
		}
		// Feedings at apiaries of others never name a feed type of sub.
		if err := deleteFeedTypes(ctx, tx, `SELECT id FROM user_feed_types WHERE owner_sub = ?`, sub); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM apiary_members WHERE member_sub = ?`, sub); err != nil {
			return fmt.Errorf("store: erase: %w", err)
		}
		for _, table := range authoredTables {
			// The table names are constants of this package.
			if _, err := tx.ExecContext(ctx, `UPDATE `+table+` SET created_by_sub = NULL WHERE created_by_sub = ?`, sub); err != nil {
				return fmt.Errorf("store: erase: %w", err)
			}
		}
		if err := dropUnlinkedClientIDs(ctx, tx); err != nil {
			return fmt.Errorf("store: erase: %w", err)
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM missing_authors WHERE sub = ?`, sub); err != nil {
			return fmt.Errorf("store: erase: %w", err)
		}
		if err := eraseVarroaThresholds(ctx, tx, sub); err != nil {
			return err
		}
		// The keeper data is not held with the record: Art. 108(2) does
		// not ask for it as an entry.
		if _, err := tx.ExecContext(ctx, `DELETE FROM keeper_profiles WHERE owner_sub = ?`, sub); err != nil {
			return fmt.Errorf("store: erase: %w", err)
		}
		// Tasks go with the apiaries.
		if _, err := tx.ExecContext(ctx, `DELETE FROM task_settings WHERE sub = ?`, sub); err != nil {
			return fmt.Errorf("store: erase: %w", err)
		}
		// Sales keep the copy of the buyer; prices go with the items.
		for _, table := range []string{"customers", "sales_settings", "datev_settings"} {
			if _, err := tx.ExecContext(ctx, `DELETE FROM `+table+` WHERE owner_sub = ?`, sub); err != nil {
				return fmt.Errorf("store: erase: %w", err)
			}
		}
		return deleteFreeAttachments(ctx, tx)
	})
}
