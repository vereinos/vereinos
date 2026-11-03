package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math"
	"slices"
	"time"
)

// Batch states (BatchInspectionStatus of Stockkarte). No step sets
// CANCELLED, as in Stockkarte.
const (
	BatchDraft      = "DRAFT"
	BatchInProgress = "IN_PROGRESS"
	BatchCompleted  = "COMPLETED"
	BatchCancelled  = "CANCELLED"
)

// States of a hive in a batch (BatchHiveStatus of Stockkarte).
const (
	BatchHivePending   = "PENDING"
	BatchHiveCompleted = "COMPLETED"
	BatchHiveCancelled = "CANCELLED"
)

// BatchError is a step a batch inspection does not allow, with the text
// of Stockkarte for the caller. Missing ones (the batch, a pending hive)
// are also ErrNotFound.
type BatchError struct {
	Msg     string
	Missing bool
}

func (e *BatchError) Error() string { return "store: " + e.Msg }

// Is makes errors.Is(err, ErrNotFound) true for missing ones.
func (e *BatchError) Is(target error) bool { return e.Missing && target == ErrNotFound }

var (
	errBatchNotFound = &BatchError{Msg: "Batch inspection not found", Missing: true}
	errNoPending     = &BatchError{Msg: "No pending hives in this batch", Missing: true}
	errNotInProgress = &BatchError{Msg: "Batch inspection is not in progress"}
)

// BatchHive is one hive in the queue of a batch (BatchInspectionHive of
// Stockkarte), with name, status and apiary of the hive.
type BatchHive struct {
	ID           string
	HiveID       string
	Order        int
	Status       string
	InspectionID *string
	CompletedAt  *time.Time
	SkippedCount int
	HiveName     string
	HiveStatus   string
	HiveApiaryID string
}

// BatchProgress is the progress of a batch (mapToResponse of Stockkarte).
// Elapsed is nil before the start; Average and Remaining also without a
// completed hive.
type BatchProgress struct {
	Total, Completed, Pending, Cancelled int
	ElapsedMinutes                       *int
	AverageMinutesPerHive                *float64
	EstimatedRemainingMinutes            *int
}

// Batch is a batch inspection (Sammel-Durchsicht) of an apiary, as one
// actor sees it.
type Batch struct {
	ID          string
	ApiaryID    string
	Name        string
	Status      string
	StartedAt   *time.Time
	CompletedAt *time.Time
	CreatedAt   time.Time
	UpdatedAt   time.Time
	// Hives is the queue by order, then ID.
	Hives []BatchHive
	// Progress is computed with the clock of the store when read.
	Progress BatchProgress
	// Role is that of the actor at the apiary (read only).
	Role Role
}

// BatchCurrent is the hive to inspect next: the first pending one in the
// queue, its position (from 1) among all entries and whether entries come
// before or after it. ApiaryID is that of the batch.
type BatchCurrent struct {
	Hive                 BatchHive
	ApiaryID             string
	Position             int
	HasNext, HasPrevious bool
}

// HiveOrder is a new place of a hive in the queue of a batch.
type HiveOrder struct {
	HiveID string
	Order  int
}

// progress is mapToResponse of Stockkarte.
func progress(b Batch, now time.Time) BatchProgress {
	p := BatchProgress{Total: len(b.Hives)}
	for _, h := range b.Hives {
		switch h.Status {
		case BatchHiveCompleted:
			p.Completed++
		case BatchHivePending:
			p.Pending++
		case BatchHiveCancelled:
			p.Cancelled++
		}
	}
	if b.StartedAt == nil {
		return p
	}
	elapsed := int(math.Floor(float64(now.Sub(*b.StartedAt).Milliseconds()) / 60000))
	p.ElapsedMinutes = &elapsed
	if p.Completed > 0 {
		avg := float64(elapsed) / float64(p.Completed)
		remaining := int(math.Ceil(avg * float64(p.Pending)))
		p.AverageMinutesPerHive, p.EstimatedRemainingMinutes = &avg, &remaining
	}
	return p
}

// current returns the first pending hive of b, or false.
func current(b Batch) (BatchCurrent, bool) {
	for i, h := range b.Hives {
		if h.Status == BatchHivePending {
			return BatchCurrent{Hive: h, ApiaryID: b.ApiaryID, Position: i + 1, HasNext: i+1 < len(b.Hives), HasPrevious: i > 0}, true
		}
	}
	return BatchCurrent{}, false
}

// batchColumns need the aliases b (batch_inspections) and x (access, or a
// constant role).
const batchColumns = `b.id, b.apiary_id, b.name, b.status, b.started_at, b.completed_at, b.created_at, b.updated_at, x.role`

func scanBatch(row scanner) (Batch, error) {
	var b Batch
	var started, completed sql.NullString
	var created, updated string
	if err := row.Scan(&b.ID, &b.ApiaryID, &b.Name, &b.Status, &started, &completed, &created, &updated, &b.Role); err != nil {
		return Batch{}, err
	}
	var err error
	if b.StartedAt, err = optParseTime(started); err != nil {
		return Batch{}, err
	}
	if b.CompletedAt, err = optParseTime(completed); err != nil {
		return Batch{}, err
	}
	if b.CreatedAt, err = parseTime(created); err != nil {
		return Batch{}, err
	}
	if b.UpdatedAt, err = parseTime(updated); err != nil {
		return Batch{}, err
	}
	return b, nil
}

func optParseTime(s sql.NullString) (*time.Time, error) {
	if !s.Valid {
		return nil, nil
	}
	t, err := parseTime(s.String)
	if err != nil {
		return nil, err
	}
	return &t, nil
}

// queryBatches runs query, which selects batchColumns, and loads the
// queues of the result with one more query.
func queryBatches(ctx context.Context, q querier, now time.Time, query string, args ...any) ([]Batch, error) {
	rows, err := q.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("store: batch inspections: %w", err)
	}
	list := []Batch{}
	for rows.Next() {
		b, err := scanBatch(rows)
		if err != nil {
			rows.Close()
			return nil, fmt.Errorf("store: batch inspections: %w", err)
		}
		list = append(list, b)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return nil, fmt.Errorf("store: batch inspections: %w", err)
	}
	if err := loadBatchHives(ctx, q, list); err != nil {
		return nil, err
	}
	for i := range list {
		list[i].Progress = progress(list[i], now)
	}
	return list, nil
}

// loadBatchHives fills the queues of list with one query.
func loadBatchHives(ctx context.Context, q querier, list []Batch) error {
	if len(list) == 0 {
		return nil
	}
	ids := make([]string, len(list))
	index := make(map[string]int, len(list))
	for i, b := range list {
		ids[i], index[b.ID] = b.ID, i
		list[i].Hives = []BatchHive{}
	}
	rows, err := q.QueryContext(ctx, `SELECT bh.batch_inspection_id, bh.id, bh.hive_id, bh.order_index, bh.status, bh.inspection_id,
		bh.completed_at, bh.skipped_count, h.name, h.status, h.apiary_id
		FROM batch_inspection_hives bh JOIN hives h ON h.id = bh.hive_id
		WHERE bh.batch_inspection_id IN (SELECT value FROM json_each(?)) ORDER BY bh.batch_inspection_id, bh.order_index, bh.id`, idList(ids))
	if err != nil {
		return fmt.Errorf("store: batch hives: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var batch string
		var h BatchHive
		var inspection, completed sql.NullString
		if err := rows.Scan(&batch, &h.ID, &h.HiveID, &h.Order, &h.Status, &inspection, &completed, &h.SkippedCount,
			&h.HiveName, &h.HiveStatus, &h.HiveApiaryID); err != nil {
			return fmt.Errorf("store: batch hives: %w", err)
		}
		h.InspectionID = optString(inspection)
		if h.CompletedAt, err = optParseTime(completed); err != nil {
			return err
		}
		b := &list[index[batch]]
		b.Hives = append(b.Hives, h)
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("store: batch hives: %w", err)
	}
	return nil
}

// getBatch returns batch id if actor's role at its apiary is at least
// need: a missing *BatchError if the actor does not reach it, else a
// *ForbiddenError.
func getBatch(ctx context.Context, q querier, actor Actor, id string, need Role, now time.Time) (Batch, error) {
	list, err := queryBatches(ctx, q, now, accessCTE+`SELECT `+batchColumns+` FROM batch_inspections b
		JOIN access x ON x.apiary_id = b.apiary_id WHERE b.id = :id`, actor.args(sql.Named("id", id))...)
	if err != nil {
		return Batch{}, err
	}
	if len(list) == 0 {
		return Batch{}, errBatchNotFound
	}
	if !list[0].Role.allows(need) {
		return Batch{}, &ForbiddenError{Role: list[0].Role}
	}
	return list[0], nil
}

// Batches returns the batch inspections of the apiaries actor reaches,
// newest first. A non-empty apiary limits them to that apiary; the actor
// must reach it, else ErrNotFound. The number of queries does not depend
// on the number of batches.
func (s *Store) Batches(ctx context.Context, actor Actor, apiary string) ([]Batch, error) {
	return batches(ctx, s.db, actor, apiary, s.now())
}

func batches(ctx context.Context, q querier, actor Actor, apiary string, now time.Time) ([]Batch, error) {
	query := accessCTE + `SELECT ` + batchColumns + ` FROM batch_inspections b JOIN access x ON x.apiary_id = b.apiary_id WHERE 1 = 1`
	args := actor.args()
	if apiary != "" {
		if _, err := requireRole(ctx, q, actor, apiary, RoleViewer); err != nil {
			return nil, err
		}
		query += ` AND b.apiary_id = :apiary`
		args = append(args, sql.Named("apiary", apiary))
	}
	return queryBatches(ctx, q, now, query+` ORDER BY b.created_at DESC, b.id`, args...)
}

// Batch returns batch inspection id if actor reaches its apiary, else a
// missing *BatchError.
func (s *Store) Batch(ctx context.Context, actor Actor, id string) (Batch, error) {
	return getBatch(ctx, s.db, actor, id, RoleViewer, s.now())
}

// CreateBatch stores a new batch inspection name of apiary with the hives
// hiveIDs in that order, as DRAFT. The actor must be owner or editor of
// the apiary (ErrNotFound if it does not reach it, else a
// *ForbiddenError); every hive must stand there, without repeats.
//
// An empty id gets a new one. A taken id is ErrIDTaken, unless it is a
// batch of apiary with the same set of hives, whatever their order and
// the name are now: then nothing changes and the stored batch comes back
// with ErrReplay.
func (s *Store) CreateBatch(ctx context.Context, actor Actor, id, apiary, name string, hiveIDs []string) (Batch, error) {
	if id == "" {
		id = s.newID()
	}
	err := inTx(ctx, s.db, func(tx *sql.Tx) error {
		if _, err := requireRole(ctx, tx, actor, apiary, RoleEditor); err != nil {
			return err
		}
		// Before the replay: a repeat with a hive twice is a bad request, not a taken id.
		seen := make(map[string]bool, len(hiveIDs))
		for _, h := range hiveIDs {
			seen[h] = true
		}
		if len(seen) != len(hiveIDs) {
			return &BatchError{Msg: "hiveIds must not repeat a hive"}
		}
		if err := createReplay(ctx, tx, id, apiary, hiveIDs); err != nil {
			return err
		}
		var n int
		err := tx.QueryRowContext(ctx, `SELECT count(*) FROM hives WHERE apiary_id = ? AND id IN (SELECT value FROM json_each(?))`,
			apiary, idList(hiveIDs)).Scan(&n)
		if err != nil {
			return fmt.Errorf("store: create batch inspection: %w", err)
		}
		if n != len(hiveIDs) {
			return &BatchError{Msg: "One or more hives do not belong to this apiary"}
		}
		now := FormatTime(s.now())
		_, err = tx.ExecContext(ctx, `INSERT INTO batch_inspections (id, apiary_id, name, status, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?, ?)`, id, apiary, name, BatchDraft, now, now)
		if err != nil {
			return fmt.Errorf("store: create batch inspection: %w", err)
		}
		for i, h := range hiveIDs {
			_, err := tx.ExecContext(ctx, `INSERT INTO batch_inspection_hives (id, batch_inspection_id, hive_id, order_index, status)
				VALUES (?, ?, ?, ?, ?)`, s.newID(), id, h, i, BatchHivePending)
			if err != nil {
				return fmt.Errorf("store: create batch inspection: %w", err)
			}
		}
		return nil
	})
	if errors.Is(err, ErrReplay) {
		stored, err := s.Batch(ctx, actor, id)
		if err != nil {
			return Batch{}, err
		}
		return stored, ErrReplay
	}
	if err != nil {
		return Batch{}, err
	}
	return s.Batch(ctx, actor, id)
}

// createReplay is nil if batch id does not exist, ErrReplay if it is a
// batch of apiary with the set of hives hiveIDs and ErrIDTaken else.
func createReplay(ctx context.Context, tx *sql.Tx, id, apiary string, hiveIDs []string) error {
	var stored string
	err := tx.QueryRowContext(ctx, `SELECT apiary_id FROM batch_inspections WHERE id = ?`, id).Scan(&stored)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("store: create batch inspection: %w", err)
	}
	if stored != apiary {
		return ErrIDTaken
	}
	rows, err := tx.QueryContext(ctx, `SELECT hive_id FROM batch_inspection_hives WHERE batch_inspection_id = ? ORDER BY hive_id`, id)
	if err != nil {
		return fmt.Errorf("store: create batch inspection: %w", err)
	}
	defer rows.Close()
	var have []string
	for rows.Next() {
		var h string
		if err := rows.Scan(&h); err != nil {
			return fmt.Errorf("store: create batch inspection: %w", err)
		}
		have = append(have, h)
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("store: create batch inspection: %w", err)
	}
	want := slices.Sorted(slices.Values(hiveIDs))
	if !slices.Equal(have, want) {
		return ErrIDTaken
	}
	return ErrReplay
}

// changeBatch loads batch id, where actor must be owner or editor, and
// runs change on it in one transaction; then it returns the batch as it
// is afterwards.
func (s *Store) changeBatch(ctx context.Context, actor Actor, id string, change func(*sql.Tx, Batch) error) (Batch, error) {
	var out Batch
	err := inTx(ctx, s.db, func(tx *sql.Tx) error {
		b, err := getBatch(ctx, tx, actor, id, RoleEditor, s.now())
		if err != nil {
			return err
		}
		if err := change(tx, b); err != nil {
			return err
		}
		out, err = getBatch(ctx, tx, actor, id, RoleEditor, s.now())
		return err
	})
	if err != nil {
		return Batch{}, err
	}
	return out, nil
}

// UpdateBatch sets the name of batch id if name is not nil; only a DRAFT
// may change.
func (s *Store) UpdateBatch(ctx context.Context, actor Actor, id string, name *string) (Batch, error) {
	return s.changeBatch(ctx, actor, id, func(tx *sql.Tx, b Batch) error {
		if b.Status != BatchDraft {
			return &BatchError{Msg: "Can only update batch inspection name when in DRAFT status"}
		}
		if name == nil {
			name = &b.Name
		}
		_, err := tx.ExecContext(ctx, `UPDATE batch_inspections SET name = ?, updated_at = ? WHERE id = ?`, *name, FormatTime(s.now()), id)
		if err != nil {
			return fmt.Errorf("store: update batch inspection: %w", err)
		}
		return nil
	})
}

// ReorderBatch gives the hives of orders their new place in the queue of
// batch id, in the order given; only a DRAFT may change. A hive that is
// not in the batch is an error (Stockkarte skips it).
func (s *Store) ReorderBatch(ctx context.Context, actor Actor, id string, orders []HiveOrder) (Batch, error) {
	return s.changeBatch(ctx, actor, id, func(tx *sql.Tx, b Batch) error {
		if b.Status != BatchDraft {
			return &BatchError{Msg: "Can only reorder hives when batch is in DRAFT status"}
		}
		in := make(map[string]bool, len(b.Hives))
		for _, h := range b.Hives {
			in[h.HiveID] = true
		}
		for _, o := range orders {
			if !in[o.HiveID] {
				return &BatchError{Msg: "One or more hives are not in this batch inspection"}
			}
		}
		for _, o := range orders {
			_, err := tx.ExecContext(ctx, `UPDATE batch_inspection_hives SET order_index = ? WHERE batch_inspection_id = ? AND hive_id = ?`,
				o.Order, id, o.HiveID)
			if err != nil {
				return fmt.Errorf("store: reorder batch inspection: %w", err)
			}
		}
		return nil
	})
}

// StartBatch starts batch id: DRAFT becomes IN_PROGRESS with startedAt.
// A batch IN_PROGRESS already stays as it is and comes back with
// ErrReplay.
func (s *Store) StartBatch(ctx context.Context, actor Actor, id string) (Batch, error) {
	var stored Batch
	b, err := s.changeBatch(ctx, actor, id, func(tx *sql.Tx, b Batch) error {
		if b.Status == BatchInProgress {
			stored = b
			// Rolls back the transaction, which changed nothing.
			return ErrReplay
		}
		if b.Status != BatchDraft {
			return &BatchError{Msg: "Can only start batch inspection from DRAFT status"}
		}
		now := FormatTime(s.now())
		_, err := tx.ExecContext(ctx, `UPDATE batch_inspections SET status = ?, started_at = ?, updated_at = ? WHERE id = ?`,
			BatchInProgress, now, now, id)
		if err != nil {
			return fmt.Errorf("store: start batch inspection: %w", err)
		}
		return nil
	})
	if errors.Is(err, ErrReplay) {
		return stored, err
	}
	return b, err
}

// DeleteBatch removes batch id with its queue, in any status (Stockkarte:
// only a DRAFT). The inspections made with it stay.
func (s *Store) DeleteBatch(ctx context.Context, actor Actor, id string) error {
	return inTx(ctx, s.db, func(tx *sql.Tx) error {
		if _, err := getBatch(ctx, tx, actor, id, RoleEditor, s.now()); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM batch_inspections WHERE id = ?`, id); err != nil {
			return fmt.Errorf("store: delete batch inspection: %w", err)
		}
		return nil
	})
}

// CurrentBatchHive returns the hive to inspect next in batch id, which
// must be DRAFT or IN_PROGRESS.
func (s *Store) CurrentBatchHive(ctx context.Context, actor Actor, id string) (BatchCurrent, error) {
	b, err := getBatch(ctx, s.db, actor, id, RoleViewer, s.now())
	if err != nil {
		return BatchCurrent{}, err
	}
	if b.Status != BatchDraft && b.Status != BatchInProgress {
		return BatchCurrent{}, &BatchError{Msg: "Batch inspection is not active or in draft status"}
	}
	c, ok := current(b)
	if !ok {
		return BatchCurrent{}, errNoPending
	}
	return c, nil
}

// BatchSkip is a skip with an action id of the client: HiveID must be the
// current hive. The zero value is a skip of whatever hive is current
// (Stockkarte).
type BatchSkip struct {
	HiveID, ActionID string
}

// SkipBatchHive moves the current hive of batch id, which must be
// IN_PROGRESS, to the end of the queue and counts the skip. It returns
// the new current hive.
//
// With an action id, a skip the entry of skip.HiveID in this batch already
// had with it changes nothing and comes back with the current hive of
// today (nil unless IN_PROGRESS with a pending hive) and ErrReplay; one
// another entry has is ErrIDTaken.
func (s *Store) SkipBatchHive(ctx context.Context, actor Actor, id string, skip BatchSkip) (*BatchCurrent, error) {
	var next *BatchCurrent
	_, err := s.changeBatch(ctx, actor, id, func(tx *sql.Tx, b Batch) error {
		if skip.ActionID != "" {
			var batch, hive string
			err := tx.QueryRowContext(ctx, `SELECT batch_inspection_id, hive_id FROM batch_inspection_hives WHERE last_skip_id = ?`,
				skip.ActionID).Scan(&batch, &hive)
			switch {
			case errors.Is(err, sql.ErrNoRows):
			case err != nil:
				return fmt.Errorf("store: skip batch hive: %w", err)
			case batch != id || hive != skip.HiveID:
				return ErrIDTaken
			default:
				if c, ok := current(b); ok && b.Status == BatchInProgress {
					next = &c
				}
				// Rolls back the transaction, which changed nothing.
				return ErrReplay
			}
		}
		if b.Status != BatchInProgress {
			return errNotInProgress
		}
		c, ok := current(b)
		if !ok {
			return &BatchError{Msg: "No pending hives to skip", Missing: true}
		}
		if skip.HiveID != "" && skip.HiveID != c.Hive.HiveID {
			return &BatchError{Msg: "Skipped hive is not the current hive in batch"}
		}
		last := 0
		for _, h := range b.Hives {
			last = max(last, h.Order)
		}
		var action any
		if skip.ActionID != "" {
			action = skip.ActionID
		}
		_, err := tx.ExecContext(ctx, `UPDATE batch_inspection_hives SET order_index = ?, skipped_count = skipped_count + 1,
			last_skip_id = coalesce(?, last_skip_id) WHERE id = ?`, last+1, action, c.Hive.ID)
		if err != nil {
			return fmt.Errorf("store: skip batch hive: %w", err)
		}
		after, err := getBatch(ctx, tx, actor, id, RoleEditor, s.now())
		if err != nil {
			return err
		}
		if n, ok := current(after); ok {
			next = &n
		}
		return nil
	})
	if errors.Is(err, ErrReplay) {
		return next, err
	}
	if err != nil {
		return nil, err
	}
	return next, nil
}

// CancelBatchHive takes hive hiveID out of the queue of batch id: a
// pending entry becomes CANCELLED, a completed one stays as it is
// (Stockkarte cancels it too). Without pending entries the batch is
// completed. A hive not in the batch is a missing *BatchError.
//
// An entry CANCELLED already changes nothing, in any status of the batch,
// and the batch comes back with ErrReplay. Else the batch must not be
// COMPLETED.
func (s *Store) CancelBatchHive(ctx context.Context, actor Actor, id, hiveID string) (Batch, error) {
	var stored Batch
	b, err := s.changeBatch(ctx, actor, id, func(tx *sql.Tx, b Batch) error {
		i := slices.IndexFunc(b.Hives, func(h BatchHive) bool { return h.HiveID == hiveID })
		if i < 0 {
			return &BatchError{Msg: "Hive not in this batch", Missing: true}
		}
		if b.Hives[i].Status == BatchHiveCancelled {
			stored = b
			// Rolls back the transaction, which changed nothing.
			return ErrReplay
		}
		if b.Status == BatchCompleted {
			return &BatchError{Msg: "Cannot cancel hives in completed batch"}
		}
		_, err := tx.ExecContext(ctx, `UPDATE batch_inspection_hives SET status = ? WHERE id = ? AND status = ?`,
			BatchHiveCancelled, b.Hives[i].ID, BatchHivePending)
		if err != nil {
			return fmt.Errorf("store: cancel batch hive: %w", err)
		}
		return completeIfDone(ctx, tx, id, s.now())
	})
	if errors.Is(err, ErrReplay) {
		return stored, err
	}
	return b, err
}

// InspectBatchHive stores inspection in for the current hive of batch id,
// which must be IN_PROGRESS, as CreateInspection would, marks the hive
// completed and completes the batch after its last hive, all in one
// transaction. in.HiveID must be the current hive. It returns the
// inspection and the next hive, nil after the last.
//
// A taken in.ID is ErrIDTaken, unless it is the inspection of an entry of
// this batch for in.HiveID that the actor created: then nothing changes,
// whatever the status of the batch, and the stored inspection comes back
// with the current hive of today (nil unless IN_PROGRESS) and ErrReplay.
func (s *Store) InspectBatchHive(ctx context.Context, actor Actor, id string, in Inspection) (Inspection, *BatchCurrent, error) {
	var created Inspection
	var next *BatchCurrent
	_, err := s.changeBatch(ctx, actor, id, func(tx *sql.Tx, b Batch) error {
		if in.ID != "" {
			stored, replay, err := batchReplay(ctx, tx, actor, b, in)
			if err != nil {
				return err
			}
			if replay {
				created = stored
				if c, ok := current(b); ok && b.Status == BatchInProgress {
					next = &c
				}
				// Rolls back the transaction, which changed nothing.
				return ErrReplay
			}
		}
		if b.Status != BatchInProgress {
			return errNotInProgress
		}
		c, ok := current(b)
		if !ok {
			return errNoPending
		}
		if in.HiveID != c.Hive.HiveID {
			return &BatchError{Msg: "Inspection hive does not match current hive in batch"}
		}
		var err error
		if created, err = s.createInspectionTx(ctx, tx, actor, in); err != nil {
			return err
		}
		now := s.now()
		_, err = tx.ExecContext(ctx, `UPDATE batch_inspection_hives SET status = ?, inspection_id = ?, completed_at = ? WHERE id = ?`,
			BatchHiveCompleted, created.ID, FormatTime(now), c.Hive.ID)
		if err != nil {
			return fmt.Errorf("store: inspect batch hive: %w", err)
		}
		if err := completeIfDone(ctx, tx, id, now); err != nil {
			return err
		}
		after, err := getBatch(ctx, tx, actor, id, RoleEditor, now)
		if err != nil {
			return err
		}
		if after.Status == BatchInProgress {
			if n, ok := current(after); ok {
				next = &n
			}
		}
		return nil
	})
	if errors.Is(err, ErrReplay) {
		return created, next, err
	}
	if err != nil {
		return Inspection{}, nil, err
	}
	return created, next, nil
}

// batchReplay looks up in.ID among the inspections: true with the stored
// inspection if b has it in an entry for in.HiveID, it is still at
// in.HiveID and the actor created
// it, ErrIDTaken if it exists otherwise and false if it does not exist.
func batchReplay(ctx context.Context, tx *sql.Tx, actor Actor, b Batch, in Inspection) (Inspection, bool, error) {
	var hive, status, date string
	var by sql.NullString
	err := tx.QueryRowContext(ctx, `SELECT hive_id, status, date, created_by_sub FROM inspections WHERE id = ?`, in.ID).
		Scan(&hive, &status, &date, &by)
	if errors.Is(err, sql.ErrNoRows) {
		return Inspection{}, false, nil
	}
	if err != nil {
		return Inspection{}, false, fmt.Errorf("store: inspect batch hive: %w", err)
	}
	ours := slices.ContainsFunc(b.Hives, func(h BatchHive) bool {
		return h.HiveID == in.HiveID && h.InspectionID != nil && *h.InspectionID == in.ID
	})
	// UpdateInspection may have moved the inspection to another hive since.
	if !ours || hive != in.HiveID || !by.Valid || by.String != actor.Sub {
		return Inspection{}, false, ErrIDTaken
	}
	stored := Inspection{ID: in.ID, HiveID: in.HiveID, Status: status}
	if stored.Date, err = parseTime(date); err != nil {
		return Inspection{}, false, err
	}
	return stored, true, nil
}

// completeIfDone completes batch id once no entry is pending
// (checkAndCompleteIfDone of Stockkarte); a completed batch keeps its
// time.
func completeIfDone(ctx context.Context, tx *sql.Tx, id string, now time.Time) error {
	t := FormatTime(now)
	_, err := tx.ExecContext(ctx, `UPDATE batch_inspections SET status = ?, completed_at = ?, updated_at = ?
		WHERE id = ? AND status <> ? AND NOT EXISTS (SELECT 1 FROM batch_inspection_hives WHERE batch_inspection_id = ? AND status = ?)`,
		BatchCompleted, t, t, id, BatchCompleted, id, BatchHivePending)
	if err != nil {
		return fmt.Errorf("store: complete batch inspection: %w", err)
	}
	return nil
}

// leaveBatchesElsewhere cancels the pending entries of hive in batches of
// apiaries other than apiary, where it stands now, and completes those
// batches that have nothing pending left.
func leaveBatchesElsewhere(ctx context.Context, tx *sql.Tx, hive, apiary string, now time.Time) error {
	rows, err := tx.QueryContext(ctx, `SELECT bh.batch_inspection_id FROM batch_inspection_hives bh
		JOIN batch_inspections b ON b.id = bh.batch_inspection_id
		WHERE bh.hive_id = ? AND bh.status = ? AND b.apiary_id <> ?`, hive, BatchHivePending, apiary)
	if err != nil {
		return fmt.Errorf("store: batches of a moved hive: %w", err)
	}
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return fmt.Errorf("store: batches of a moved hive: %w", err)
		}
		ids = append(ids, id)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return fmt.Errorf("store: batches of a moved hive: %w", err)
	}
	for _, id := range ids {
		_, err := tx.ExecContext(ctx, `UPDATE batch_inspection_hives SET status = ? WHERE batch_inspection_id = ? AND hive_id = ? AND status = ?`,
			BatchHiveCancelled, id, hive, BatchHivePending)
		if err != nil {
			return fmt.Errorf("store: batches of a moved hive: %w", err)
		}
		if err := completeIfDone(ctx, tx, id, now); err != nil {
			return err
		}
	}
	return nil
}

// ownBatches returns the batches of the apiaries sub owns, oldest first.
func (s *Store) ownBatches(ctx context.Context, sub string) ([]Batch, error) {
	return queryBatches(ctx, s.db, s.now(), `SELECT `+batchColumns+` FROM batch_inspections b JOIN apiaries a ON a.id = b.apiary_id
		JOIN (SELECT 'OWNER' AS role) x WHERE a.owner_sub = ? ORDER BY b.created_at, b.id`, sub)
}
