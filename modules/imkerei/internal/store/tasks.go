package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"modernc.org/sqlite"
)

// Task states.
const (
	TaskOpen      = "OPEN"
	TaskDone      = "DONE"
	TaskDismissed = "DISMISSED"
)

// TaskStatuses lists every task status.
var TaskStatuses = []string{TaskOpen, TaskDone, TaskDismissed}

// Task kinds. The list is open: a later source may add kinds.
const (
	TaskAddSuper      = "ADD_SUPER"
	TaskTreat         = "TREAT"
	TaskFeed          = "FEED"
	TaskCheckQueen    = "CHECK_QUEEN"
	TaskWinterPrep    = "WINTER_PREP"
	TaskWithdrawalEnd = "WITHDRAWAL_END"
	TaskRemoveSupers  = "REMOVE_SUPERS"
	TaskPlanFeeding   = "PLAN_FEEDING"
	TaskPlanTreatment = "PLAN_TREATMENT"
)

// TaskKinds lists the kinds this version creates.
var TaskKinds = []string{TaskAddSuper, TaskTreat, TaskFeed, TaskCheckQueen, TaskWinterPrep, TaskWithdrawalEnd,
	TaskRemoveSupers, TaskPlanFeeding, TaskPlanTreatment}

// HarvestTaskKinds are the follow-ups of a harvest a person may add.
var HarvestTaskKinds = []string{TaskRemoveSupers, TaskPlanFeeding, TaskPlanTreatment}

// Task sources.
const (
	TaskFromInspection = "inspection"
	TaskFromTreatment  = "treatment"
	TaskFromHarvest    = "harvest"
	TaskFromManual     = "manual"
)

// TaskRetention is how long a closed task is kept after it was closed.
const TaskRetention = 90 * 24 * time.Hour

// reminderTasks maps the reminder flags of an inspection (observation
// types) to the kind of task they create.
var reminderTasks = []struct{ observation, kind string }{
	{"reminder_needs_super", TaskAddSuper},
	{"reminder_honey_bound", TaskAddSuper},
	{"reminder_overcrowded", TaskAddSuper},
	{"reminder_requires_treatment", TaskTreat},
	{"reminder_low_stores", TaskFeed},
	{"reminder_queen_issues", TaskCheckQueen},
	{"reminder_prepare_for_winter", TaskWinterPrep},
}

// ErrTaskOpen means a task cannot open again: another open task of its
// kind exists at the hive.
var ErrTaskOpen = errors.New("store: an open task of this kind exists at the hive")

// ErrHarvestTask means a harvest task names a harvest that is not
// completed or does not hold the hive.
var ErrHarvestTask = errors.New("store: the hive is not in this completed harvest")

// Task is a reminder of work at a hive, as one actor sees it. It names no
// author.
type Task struct {
	ID       string
	HiveID   string
	ApiaryID string
	Kind     string
	Source   string
	SourceID *string
	// DueDate is a calendar day (YYYY-MM-DD) in the time zone of the club.
	DueDate  string
	Status   string
	ClosedAt *time.Time
	// NotifiedOn is the day the keeper was notified of it, nil if not.
	NotifiedOn *string
	CreatedAt  time.Time
	// HiveName and Role (of the actor at the apiary) are read only.
	HiveName string
	Role     Role
}

// Day formats the calendar day of t in the time zone of the club.
func (s *Store) Day(t time.Time) string { return t.In(s.loc).Format(time.DateOnly) }

// EnsureTask creates an open task of kind at hive, due on the calendar
// day of due in the time zone of the club, unless the hive has an open
// task of that kind already; it reports whether it created one. An
// empty sourceID is none.
func (s *Store) EnsureTask(ctx context.Context, tx *sql.Tx, hive, kind, source, sourceID string, due time.Time) (bool, error) {
	var src *string
	if sourceID != "" {
		src = &sourceID
	}
	res, err := tx.ExecContext(ctx, `INSERT INTO tasks (id, hive_id, apiary_id, kind, source, source_id, due_date, status, created_at)
		SELECT ?, h.id, h.apiary_id, ?, ?, ?, ?, 'OPEN', ? FROM hives h WHERE h.id = ?
		ON CONFLICT (hive_id, kind) WHERE status = 'OPEN' DO NOTHING`,
		s.newID(), kind, source, src, s.Day(due), FormatTime(s.now()), hive)
	if err != nil {
		return false, fmt.Errorf("store: ensure task: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("store: ensure task: %w", err)
	}
	return n > 0, nil
}

// reminderKinds returns the kinds of task the reminder flags of obs ask
// for, each once, in the order of reminderTasks.
func reminderKinds(obs []Observation) []string {
	set := make(map[string]bool, len(obs))
	for _, o := range obs {
		if o.Flag != nil && *o.Flag {
			set[o.Type] = true
		}
	}
	var kinds []string
	for _, r := range reminderTasks {
		if set[r.observation] && !slices.Contains(kinds, r.kind) {
			kinds = append(kinds, r.kind)
		}
	}
	return kinds
}

// inspectionTasks creates the tasks of the reminder flags of the
// completed inspection in that before (the flags it had, nil for a new
// one or one that was not completed) did not have, due on its day.
func (s *Store) inspectionTasks(ctx context.Context, tx *sql.Tx, in Inspection, before []Observation) error {
	if in.Status != InspectionCompleted {
		return nil
	}
	had := reminderKinds(before)
	for _, kind := range reminderKinds(in.Observations) {
		if slices.Contains(had, kind) {
			continue
		}
		if _, err := s.EnsureTask(ctx, tx, in.HiveID, kind, TaskFromInspection, in.ID, in.Date); err != nil {
			return err
		}
	}
	return nil
}

// syncWithdrawalTask keeps the WITHDRAWAL_END task of action id in step
// with it: a treatment with a withdrawal period has one due on the first
// day without it; a changed date moves the open one; without a period
// (or as another type) the open one goes. A closed one stays closed.
func (s *Store) syncWithdrawalTask(ctx context.Context, tx *sql.Tx, id string) error {
	var hive, date string
	var days sql.NullInt64
	err := tx.QueryRowContext(ctx, `SELECT ac.hive_id, ac.date, t.withdrawal_period_days FROM actions ac
		JOIN treatment_actions t ON t.action_id = ac.id WHERE ac.id = ? AND ac.type = 'TREATMENT'`, id).Scan(&hive, &date, &days)
	if errors.Is(err, sql.ErrNoRows) || err == nil && (!days.Valid || days.Int64 <= 0) {
		if _, err := tx.ExecContext(ctx, `DELETE FROM tasks WHERE source = 'treatment' AND source_id = ? AND status = 'OPEN'`, id); err != nil {
			return fmt.Errorf("store: withdrawal task: %w", err)
		}
		return nil
	}
	if err != nil {
		return fmt.Errorf("store: withdrawal task: %w", err)
	}
	at, err := parseTime(date)
	if err != nil {
		return err
	}
	n := int(days.Int64)
	end, _ := withdrawalEnd(civilDay(at, s.loc), &n, s.loc)
	var status string
	err = tx.QueryRowContext(ctx, `SELECT status FROM tasks WHERE source = 'treatment' AND source_id = ? ORDER BY status = 'OPEN' DESC LIMIT 1`, id).
		Scan(&status)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		_, err = s.EnsureTask(ctx, tx, hive, TaskWithdrawalEnd, TaskFromTreatment, id, end)
		return err
	case err != nil:
		return fmt.Errorf("store: withdrawal task: %w", err)
	case status == TaskOpen:
		_, err = tx.ExecContext(ctx, `UPDATE tasks SET due_date = ?, notified_on = CASE WHEN due_date = ? THEN notified_on END
			WHERE source = 'treatment' AND source_id = ? AND status = 'OPEN'`, s.Day(end), s.Day(end), id)
		if err != nil {
			return fmt.Errorf("store: withdrawal task: %w", err)
		}
	}
	return nil
}

// taskColumns need the aliases t (tasks), h (hives) and x (access, or a
// constant role).
const taskColumns = `t.id, t.hive_id, t.apiary_id, t.kind, t.source, t.source_id, t.due_date, t.status, t.closed_at, t.notified_on,
	t.created_at, h.name, x.role`

func scanTask(row scanner) (Task, error) {
	var t Task
	var source, closed, notified sql.NullString
	var created string
	if err := row.Scan(&t.ID, &t.HiveID, &t.ApiaryID, &t.Kind, &t.Source, &source, &t.DueDate, &t.Status, &closed, &notified,
		&created, &t.HiveName, &t.Role); err != nil {
		return Task{}, fmt.Errorf("store: scan task: %w", err)
	}
	t.SourceID, t.NotifiedOn = optString(source), optString(notified)
	var err error
	if t.CreatedAt, err = parseTime(created); err != nil {
		return Task{}, err
	}
	if closed.Valid {
		c, err := parseTime(closed.String)
		if err != nil {
			return Task{}, err
		}
		t.ClosedAt = &c
	}
	return t, nil
}

func queryTasks(ctx context.Context, q querier, query string, args ...any) ([]Task, error) {
	rows, err := q.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("store: tasks: %w", err)
	}
	defer rows.Close()
	list := []Task{}
	for rows.Next() {
		t, err := scanTask(rows)
		if err != nil {
			return nil, err
		}
		list = append(list, t)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: tasks: %w", err)
	}
	return list, nil
}

// Tasks returns the open tasks at the hives actor reaches, that are not
// archived, earliest due first, then by hive name. A non-empty apiary
// limits them to that apiary, which the actor must reach (else
// ErrNotFound).
func (s *Store) Tasks(ctx context.Context, actor Actor, apiary string) ([]Task, error) {
	q := accessCTE + `SELECT ` + taskColumns + ` FROM tasks t JOIN hives h ON h.id = t.hive_id JOIN access x ON x.apiary_id = t.apiary_id
		WHERE t.status = 'OPEN' AND h.status <> 'ARCHIVED'`
	args := actor.args()
	if apiary != "" {
		if _, err := requireRole(ctx, s.db, actor, apiary, RoleViewer); err != nil {
			return nil, err
		}
		q += ` AND t.apiary_id = :apiary`
		args = append(args, sql.Named("apiary", apiary))
	}
	return queryTasks(ctx, s.db, q+` ORDER BY t.due_date, h.name, t.kind, t.id`, args...)
}

// getTask returns task id if actor's role at its apiary is at least need:
// ErrNotFound if the actor does not reach it, else a *ForbiddenError.
func getTask(ctx context.Context, q querier, actor Actor, id string, need Role) (Task, error) {
	list, err := queryTasks(ctx, q, accessCTE+`SELECT `+taskColumns+` FROM tasks t JOIN hives h ON h.id = t.hive_id
		JOIN access x ON x.apiary_id = t.apiary_id WHERE t.id = :id`, actor.args(sql.Named("id", id))...)
	if err != nil {
		return Task{}, err
	}
	if len(list) == 0 {
		return Task{}, ErrNotFound
	}
	if !list[0].Role.allows(need) {
		return Task{}, &ForbiddenError{Role: list[0].Role}
	}
	return list[0], nil
}

// TaskChange is a change of a task: a new status, a new due day, or both.
type TaskChange struct {
	Status  *string
	DueDate *string
}

// UpdateTask changes task id, where actor must be owner or editor
// (ErrNotFound if it does not reach it, else a *ForbiddenError). DONE and
// DISMISSED close it now, OPEN opens it again (ErrTaskOpen while another
// open task of its kind is at the hive). A new due day sets the
// notification back.
func (s *Store) UpdateTask(ctx context.Context, actor Actor, id string, c TaskChange) (Task, error) {
	err := inTx(ctx, s.db, func(tx *sql.Tx) error {
		t, err := getTask(ctx, tx, actor, id, RoleEditor)
		if err != nil {
			return err
		}
		if c.Status != nil && *c.Status != t.Status {
			var closed *string
			if *c.Status != TaskOpen {
				now := FormatTime(s.now())
				closed = &now
			}
			_, err := tx.ExecContext(ctx, `UPDATE tasks SET status = ?, closed_at = ? WHERE id = ?`, *c.Status, closed, id)
			if err != nil {
				if uniqueViolation(err) {
					return ErrTaskOpen
				}
				return fmt.Errorf("store: update task: %w", err)
			}
		}
		if c.DueDate != nil && *c.DueDate != t.DueDate {
			if _, err := tx.ExecContext(ctx, `UPDATE tasks SET due_date = ?, notified_on = NULL WHERE id = ?`, *c.DueDate, id); err != nil {
				return fmt.Errorf("store: update task: %w", err)
			}
		}
		return nil
	})
	if err != nil {
		return Task{}, err
	}
	return getTask(ctx, s.db, actor, id, RoleViewer)
}

// CreateHarvestTask adds a follow-up of the COMPLETED harvest harvestID
// for hive, one of its hives (else ErrHarvestTask), where actor must be
// owner or editor at the apiary of the harvest (ErrNotFound if it does
// not reach it, else a *ForbiddenError). kind must be one of
// HarvestTaskKinds; due is a calendar day. With an open task of that kind
// at the hive that one comes back and created is false.
func (s *Store) CreateHarvestTask(ctx context.Context, actor Actor, hive, kind, harvestID, due string) (t Task, created bool, err error) {
	if !slices.Contains(HarvestTaskKinds, kind) {
		return Task{}, false, fmt.Errorf("store: invalid harvest task kind %q", kind)
	}
	day, err := time.ParseInLocation(time.DateOnly, due, s.loc)
	if err != nil {
		return Task{}, false, fmt.Errorf("store: invalid due day: %w", err)
	}
	var id string
	err = inTx(ctx, s.db, func(tx *sql.Tx) error {
		var apiary, status string
		err := tx.QueryRowContext(ctx, `SELECT apiary_id, status FROM harvests WHERE id = ?`, harvestID).Scan(&apiary, &status)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return fmt.Errorf("store: harvest task: %w", err)
		}
		if _, err := requireRole(ctx, tx, actor, apiary, RoleEditor); err != nil {
			return err
		}
		var one int
		err = tx.QueryRowContext(ctx, `SELECT 1 FROM harvest_hives WHERE harvest_id = ? AND hive_id = ?`, harvestID, hive).Scan(&one)
		if errors.Is(err, sql.ErrNoRows) || status != "COMPLETED" {
			return ErrHarvestTask
		}
		if err != nil {
			return fmt.Errorf("store: harvest task: %w", err)
		}
		if _, err := writableHive(ctx, tx, actor, hive, RoleEditor); err != nil {
			return err
		}
		if created, err = s.EnsureTask(ctx, tx, hive, kind, TaskFromHarvest, harvestID, day); err != nil {
			return err
		}
		return tx.QueryRowContext(ctx, `SELECT id FROM tasks WHERE hive_id = ? AND kind = ? AND status = 'OPEN'`, hive, kind).Scan(&id)
	})
	if err != nil {
		return Task{}, false, err
	}
	t, err = getTask(ctx, s.db, actor, id, RoleViewer)
	return t, created, err
}

// TaskSettings reports whether sub wants a notification when tasks are
// due; false without a setting.
func (s *Store) TaskSettings(ctx context.Context, sub string) (bool, error) {
	var notify bool
	err := s.db.QueryRowContext(ctx, `SELECT notify FROM task_settings WHERE sub = ?`, sub).Scan(&notify)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("store: task settings: %w", err)
	}
	return notify, nil
}

// SetTaskSettings stores whether sub wants a notification when tasks are
// due. Off leaves no row behind.
func (s *Store) SetTaskSettings(ctx context.Context, sub string, notify bool) error {
	var err error
	if notify {
		_, err = s.db.ExecContext(ctx, `INSERT INTO task_settings (sub, notify) VALUES (?, 1) ON CONFLICT (sub) DO UPDATE SET notify = 1`, sub)
	} else {
		_, err = s.db.ExecContext(ctx, `DELETE FROM task_settings WHERE sub = ?`, sub)
	}
	if err != nil {
		return fmt.Errorf("store: task settings: %w", err)
	}
	return nil
}

// sqliteConstraintUnique is the extended result code SQLITE_CONSTRAINT_UNIQUE.
const sqliteConstraintUnique = 2067

// uniqueViolation reports whether err is a failed UNIQUE constraint or index.
func uniqueViolation(err error) bool {
	var e *sqlite.Error
	return errors.As(err, &e) && e.Code() == sqliteConstraintUnique
}

// TaskNotice is what one notification says: the open tasks of an apiary
// due on a day and not yet notified.
type TaskNotice struct {
	OwnerSub   string
	ApiaryID   string
	ApiaryName string
	// TaskIDs are the tasks counted, to be marked after the notification.
	TaskIDs []string
}

// DueTaskNotices returns, for each keeper who switched notifications on,
// each own apiary with open tasks due on day (YYYY-MM-DD) at hives not
// archived that were not notified yet.
func (s *Store) DueTaskNotices(ctx context.Context, day string) ([]TaskNotice, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT a.owner_sub, a.id, a.name, GROUP_CONCAT(t.id) FROM tasks t JOIN hives h ON h.id = t.hive_id
		JOIN apiaries a ON a.id = t.apiary_id JOIN task_settings ts ON ts.sub = a.owner_sub AND ts.notify = 1
		WHERE t.status = 'OPEN' AND t.due_date = ? AND t.notified_on IS NULL AND h.status <> 'ARCHIVED'
		GROUP BY a.id ORDER BY a.owner_sub, a.name, a.id`, day)
	if err != nil {
		return nil, fmt.Errorf("store: due tasks: %w", err)
	}
	defer rows.Close()
	var out []TaskNotice
	for rows.Next() {
		var n TaskNotice
		var ids string
		if err := rows.Scan(&n.OwnerSub, &n.ApiaryID, &n.ApiaryName, &ids); err != nil {
			return nil, fmt.Errorf("store: due tasks: %w", err)
		}
		n.TaskIDs = strings.Split(ids, ",")
		slices.Sort(n.TaskIDs)
		out = append(out, n)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: due tasks: %w", err)
	}
	return out, nil
}

// MarkTasksNotified notes that the tasks ids, as counted by
// DueTaskNotices, were notified on day. A task added since stays for the
// next run.
func (s *Store) MarkTasksNotified(ctx context.Context, ids []string, day string) error {
	return inTx(ctx, s.db, func(tx *sql.Tx) error {
		for _, id := range ids {
			if _, err := tx.ExecContext(ctx, `UPDATE tasks SET notified_on = ? WHERE id = ? AND notified_on IS NULL`, day, id); err != nil {
				return fmt.Errorf("store: tasks notified: %w", err)
			}
		}
		return nil
	})
}

// PurgeTasks deletes the tasks closed more than TaskRetention ago and
// returns how many went.
func (s *Store) PurgeTasks(ctx context.Context) (int, error) {
	res, err := s.db.ExecContext(ctx, `DELETE FROM tasks WHERE closed_at IS NOT NULL AND closed_at < ?`,
		FormatTime(s.now().Add(-TaskRetention)))
	if err != nil {
		return 0, fmt.Errorf("store: purge tasks: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return 0, fmt.Errorf("store: purge tasks: %w", err)
	}
	return int(n), nil
}

// ownTasks returns every task at the apiaries sub owns, oldest first.
func (s *Store) ownTasks(ctx context.Context, sub string) ([]Task, error) {
	return queryTasks(ctx, s.db, `SELECT `+taskColumns+` FROM tasks t JOIN hives h ON h.id = t.hive_id JOIN apiaries a ON a.id = t.apiary_id
		JOIN (SELECT 'OWNER' AS role) x WHERE a.owner_sub = ? ORDER BY t.created_at, t.id`, sub)
}
