package api_test

import (
	"database/sql"
	"net/http"
	"strings"
	"testing"
)

// queenTestJSON is what the tests read of a queen and her history.
type queenTestJSON struct {
	ID         string  `json:"id"`
	HiveID     *string `json:"hiveId"`
	Year       *int    `json:"year"`
	Color      *string `json:"color"`
	Marked     bool    `json:"marked"`
	Status     string  `json:"status"`
	Line       *string `json:"line"`
	Notes      *string `json:"notes"`
	ReplacedAt *string `json:"replacedAt"`
	Movements  []struct {
		Kind       string  `json:"kind"`
		FromHiveID *string `json:"fromHiveId"`
		ToHiveID   *string `json:"toHiveId"`
	} `json:"movements"`
}

func (q queenTestJSON) kinds() string {
	k := make([]string, len(q.Movements))
	for i, m := range q.Movements {
		k[i] = m.Kind
	}
	return strings.Join(k, ",")
}

func (e *env) queen(c *http.Cookie, path string, body any, status int) queenTestJSON {
	e.t.Helper()
	w := e.call(c, method(path, body), path, body)
	mustStatus(e.t, w, status)
	var q queenTestJSON
	if status < 300 {
		decodeBody(e.t, w, &q)
	}
	return q
}

func method(path string, body any) string {
	if body == nil {
		return "GET"
	}
	return "POST"
}

// exec changes the database behind the module directly, for states the
// API does not lead to.
func (e *env) exec(query string, args ...any) {
	e.t.Helper()
	db, err := sql.Open("sqlite", e.dbPath)
	if err != nil {
		e.t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec(query, args...); err != nil {
		e.t.Fatal(err)
	}
}

// activeQueen reads activeQueen of hive id.
func (e *env) activeQueen(c *http.Cookie, id string) map[string]any {
	e.t.Helper()
	q, _ := e.hive(c, id).Raw["activeQueen"].(map[string]any)
	return q
}

// TestQueenInstallRequeen: the first queen of a hive is installed, the
// second replaces her, and the hive shows the new one with her colour.
func TestQueenInstallRequeen(t *testing.T) {
	f := newSplitFixture(t)
	if q := f.activeQueen(f.c, f.h); q != nil {
		t.Fatalf("activeQueen without a queen: %v", q)
	}
	first := f.queen(f.c, "/api/queens", map[string]any{"hiveId": f.h, "year": 2024, "marked": true, "installedAt": "2025-05-01T00:00:00.000Z",
		"source": "PURCHASED", "line": "Carnica"}, http.StatusCreated)
	if first.Status != "ACTIVE" || first.Color == nil || *first.Color != "GREEN" || !first.Marked {
		t.Fatalf("first queen: %+v", first)
	}
	if h := f.queen(f.c, "/api/queens/"+first.ID+"/history", nil, http.StatusOK); h.kinds() != "INSTALL" {
		t.Errorf("events of the first: %s", h.kinds())
	}
	second := f.queen(f.c, "/api/queens", map[string]any{"hiveId": f.h, "year": 2025, "installedAt": "2026-06-01T00:00:00.000Z"}, http.StatusCreated)
	if h := f.queen(f.c, "/api/queens/"+second.ID+"/history", nil, http.StatusOK); h.kinds() != "REQUEEN" {
		t.Errorf("events of the second: %s", h.kinds())
	}
	old := f.queen(f.c, "/api/queens/"+first.ID, nil, http.StatusOK)
	if old.Status != "REPLACED" || old.ReplacedAt == nil || *old.ReplacedAt != "2026-06-01T00:00:00.000Z" {
		t.Errorf("first after requeening: %+v", old)
	}
	aq := f.activeQueen(f.c, f.h)
	if aq["id"] != second.ID || aq["color"] != "BLUE" || aq["year"] != float64(2025) || aq["hiveId"] != f.h {
		t.Errorf("activeQueen: %v", aq)
	}
	w := f.call(f.c, "GET", "/api/hives", nil)
	mustStatus(t, w, http.StatusOK)
	if !strings.Contains(w.Body.String(), `"activeQueen":{"id":"`+second.ID+`"`) {
		t.Errorf("hive list without activeQueen: %s", w.Body.String())
	}
	var hist []queenTestJSON
	w = f.call(f.c, "GET", "/api/queens/hive/"+f.h+"/history", nil)
	mustStatus(t, w, http.StatusOK)
	decodeBody(t, w, &hist)
	if len(hist) != 2 || hist[0].ID != second.ID || hist[1].ID != first.ID {
		t.Errorf("hive history: %s", w.Body.String())
	}
	var list []queenTestJSON
	decodeBody(t, f.call(f.c, "GET", "/api/queens?hiveId="+f.h+"&status=ACTIVE", nil), &list)
	if len(list) != 1 || list[0].ID != second.ID {
		t.Errorf("list of active queens: %+v", list)
	}
	// A current queen cannot come back beside the new one.
	w = f.call(f.c, "PATCH", "/api/queens/"+first.ID, map[string]any{"status": "ACTIVE"})
	mustStatus(t, w, http.StatusBadRequest)
	if p := f.queen(f.c, "/api/queens/"+second.ID, nil, http.StatusOK); p.Status != "ACTIVE" {
		t.Fatal(p)
	}
	w = f.call(f.c, "PATCH", "/api/queens/"+second.ID, map[string]any{"year": 2026, "marked": true, "line": "  "})
	mustStatus(t, w, http.StatusOK)
	if !strings.Contains(w.Body.String(), `"color":"WHITE"`) || !strings.Contains(w.Body.String(), `"line":null`) {
		t.Errorf("after PATCH: %s", w.Body.String())
	}
	mustStatus(t, f.call(f.c, "PATCH", "/api/queens/"+second.ID, map[string]any{"hiveId": nil}), http.StatusBadRequest)
	for _, body := range []map[string]any{
		{"hiveId": f.h, "status": "DEAD"},
		{"hiveId": f.h, "year": 1800},
		{"hiveId": f.h, "source": "MAGIC"},
		{"hiveId": f.h, "line": strings.Repeat("x", 201)},
		{"hiveId": "kein-volk"},
		{"marking": "rot"},
	} {
		mustStatus(t, f.call(f.c, "POST", "/api/queens", body), http.StatusBadRequest)
	}
}

// TestQueenRights: VIEWER reads, EDITOR writes, strangers and unknown IDs
// get the same 404; no transfer to another keeper; a queen out of her
// hive is the keeper's alone.
func TestQueenRights(t *testing.T) {
	f := newSplitFixture(t)
	cb, cc, cd := f.signIn(bernd), f.signIn(clara), f.signIn(dieter)
	mustStatus(t, f.call(f.c, "POST", "/api/apiaries/"+f.a+"/members", map[string]any{"userId": bernd.sub, "role": "EDITOR"}), http.StatusCreated)
	mustStatus(t, f.call(f.c, "POST", "/api/apiaries/"+f.a+"/members", map[string]any{"userId": clara.sub, "role": "VIEWER"}), http.StatusCreated)
	var bernds, bh idJSON
	decodeBody(t, f.call(cb, "POST", "/api/apiaries", map[string]any{"name": "Bernds Garten"}), &bernds)
	decodeBody(t, f.call(cb, "POST", "/api/hives", map[string]any{"name": "Bernds Volk", "apiaryId": bernds.ID}), &bh)
	var other idJSON
	decodeBody(t, f.call(f.c, "POST", "/api/hives", map[string]any{"name": "Nachbar", "apiaryId": f.a}), &other)

	q := f.queen(cb, "/api/queens", map[string]any{"hiveId": f.h, "year": 2025, "line": "Carnica", "notes": "sanft"}, http.StatusCreated)
	f.queen(cc, "/api/queens/"+q.ID, nil, http.StatusOK)
	mustStatus(t, f.call(cc, "GET", "/api/queens/hive/"+f.h+"/history", nil), http.StatusOK)
	mustStatus(t, f.call(cc, "POST", "/api/queens", map[string]any{"hiveId": f.h}), http.StatusForbidden)
	mustStatus(t, f.call(cc, "PATCH", "/api/queens/"+q.ID, map[string]any{"marked": true}), http.StatusForbidden)
	mustStatus(t, f.call(cc, "DELETE", "/api/queens/"+q.ID, nil), http.StatusForbidden)
	mustStatus(t, f.call(cb, "PATCH", "/api/queens/"+q.ID, map[string]any{"marked": true}), http.StatusOK)

	unknown := "00000000-0000-4000-8000-999999999999"
	for _, path := range []string{"/api/queens/" + q.ID, "/api/queens/" + unknown, "/api/queens/" + q.ID + "/history", "/api/queens/hive/" + f.h + "/history"} {
		w := f.call(cd, "GET", path, nil)
		mustStatus(t, w, http.StatusNotFound)
		if !strings.Contains(w.Body.String(), `"message":"Not Found"`) {
			t.Errorf("%s: %s", path, w.Body.String())
		}
	}
	mustStatus(t, f.call(cd, "PATCH", "/api/queens/"+q.ID, map[string]any{"marked": false}), http.StatusNotFound)
	mustStatus(t, f.call(cd, "POST", "/api/queens", map[string]any{"hiveId": f.h}), http.StatusNotFound)
	var list []queenTestJSON
	decodeBody(t, f.call(cd, "GET", "/api/queens", nil), &list)
	if len(list) != 0 {
		t.Errorf("a stranger lists %d queens", len(list))
	}

	// Into a hive of another keeper: 403; into another hive of Anna: moved.
	w := f.call(cb, "POST", "/api/queens/"+q.ID+"/transfer", map[string]any{"toHiveId": bh.ID})
	mustStatus(t, w, http.StatusForbidden)
	moved := f.queen(cb, "/api/queens/"+q.ID+"/transfer", map[string]any{"toHiveId": other.ID}, http.StatusOK)
	if moved.HiveID == nil || *moved.HiveID != other.ID || moved.kinds() != "TRANSFER,INSTALL" {
		t.Errorf("after transfer: %+v", moved)
	}
	mustStatus(t, f.call(cb, "POST", "/api/queens/"+q.ID+"/transfer", map[string]any{"toHiveId": nil}), http.StatusBadRequest)
	mustStatus(t, f.call(cb, "POST", "/api/queens/"+q.ID+"/transfer", map[string]any{"toHiveId": nil, "status": "REPLACED"}), http.StatusBadRequest)
	gone := f.queen(cb, "/api/queens/"+q.ID+"/transfer", map[string]any{"toHiveId": nil, "status": "DEAD"}, http.StatusOK)
	if gone.HiveID != nil || gone.Status != "DEAD" || gone.kinds() != "REMOVED,TRANSFER,INSTALL" {
		t.Errorf("after removal: %+v", gone)
	}
	// Without a hive only the keeper.
	mustStatus(t, f.call(cb, "GET", "/api/queens/"+q.ID, nil), http.StatusNotFound)
	mustStatus(t, f.call(cc, "GET", "/api/queens/"+q.ID, nil), http.StatusNotFound)
	f.queen(f.c, "/api/queens/"+q.ID, nil, http.StatusOK)
	// The hive history still tells who was there, line and notes only to
	// the keeper.
	var hist []queenTestJSON
	decodeBody(t, f.call(cc, "GET", "/api/queens/hive/"+other.ID+"/history", nil), &hist)
	if len(hist) != 1 || hist[0].HiveID != nil || hist[0].kinds() != "REMOVED,TRANSFER" || hist[0].Line != nil || hist[0].Notes != nil {
		t.Errorf("hive history after removal: %+v", hist)
	}
	decodeBody(t, f.call(f.c, "GET", "/api/queens/hive/"+other.ID+"/history", nil), &hist)
	if len(hist) != 1 || hist[0].Line == nil || *hist[0].Line != "Carnica" || hist[0].Notes == nil {
		t.Errorf("hive history of the keeper: %+v", hist)
	}
	own := f.queen(f.c, "/api/queens", map[string]any{"year": 2026, "status": "VIRGIN"}, http.StatusCreated)
	if own.HiveID != nil || own.kinds() != "" {
		t.Errorf("queen without hive: %+v", own)
	}
	mustStatus(t, f.call(f.c, "DELETE", "/api/queens/"+own.ID, nil), http.StatusOK)
	if n := f.count("queens", "id = ?", own.ID); n != 0 {
		t.Errorf("deleted queen still there")
	}
}

// TestQueenSplit: MOVED_TO_NEW takes the current queen into the daughter,
// undo brings her back; without a queen the split still goes.
func TestQueenSplit(t *testing.T) {
	f := newSplitFixture(t)
	s := f.split(f.c, f.h, f.body(map[string]any{"queenDisposition": "MOVED_TO_NEW"}))
	if f.activeQueen(f.c, s.NewHiveID) != nil {
		t.Fatal("a queen appeared in the daughter")
	}
	mustStatus(t, f.call(f.c, "DELETE", "/api/hives/"+f.h+"/splits/"+s.SplitID, nil), http.StatusOK)

	q := f.queen(f.c, "/api/queens", map[string]any{"hiveId": f.h, "year": 2025, "installedAt": "2025-05-01T00:00:00.000Z"}, http.StatusCreated)
	var other idJSON
	decodeBody(t, f.call(f.c, "POST", "/api/hives", map[string]any{"name": "Nachbar", "apiaryId": f.a}), &other)
	foreign := f.queen(f.c, "/api/queens", map[string]any{"hiveId": other.ID}, http.StatusCreated)
	w := f.call(f.c, "POST", "/api/hives/"+f.h+"/split", f.body(map[string]any{"queenDisposition": "MOVED_TO_NEW", "queenId": foreign.ID}))
	mustStatus(t, w, http.StatusBadRequest)

	s = f.split(f.c, f.h, f.body(map[string]any{"queenDisposition": "MOVED_TO_NEW", "queenId": q.ID}))
	if aq := f.activeQueen(f.c, s.NewHiveID); aq["id"] != q.ID || aq["installedAt"] != "2026-10-24T10:00:00.000Z" {
		t.Errorf("daughter: %v", aq)
	}
	if f.activeQueen(f.c, f.h) != nil {
		t.Error("the mother keeps a queen")
	}
	if h := f.queen(f.c, "/api/queens/"+q.ID+"/history", nil, http.StatusOK); h.kinds() != "SPLIT,INSTALL" {
		t.Errorf("events: %s", h.kinds())
	}
	mustStatus(t, f.call(f.c, "DELETE", "/api/hives/"+f.h+"/splits/"+s.SplitID, nil), http.StatusOK)
	back := f.queen(f.c, "/api/queens/"+q.ID+"/history", nil, http.StatusOK)
	if back.HiveID == nil || *back.HiveID != f.h || back.Status != "ACTIVE" || back.kinds() != "SPLIT_UNDO,SPLIT,INSTALL" {
		t.Errorf("after undo: %+v", back)
	}
	if aq := f.activeQueen(f.c, f.h); aq["id"] != q.ID || aq["installedAt"] != "2025-05-01T00:00:00.000Z" {
		t.Errorf("mother after undo: %v", aq)
	}

	// A queen entered into the daughter later is a record of the daughter.
	s = f.split(f.c, f.h, f.body(map[string]any{"queenDisposition": "STAYED_WITH_SOURCE"}))
	f.queen(f.c, "/api/queens", map[string]any{"hiveId": s.NewHiveID}, http.StatusCreated)
	w = f.call(f.c, "DELETE", "/api/hives/"+f.h+"/splits/"+s.SplitID, nil)
	mustStatus(t, w, http.StatusConflict)
	if c := conflictOf(t, w.Body.String()); strings.Join(c.Reasons, ",") != "queens" {
		t.Errorf("reasons: %v", c.Reasons)
	}
}

// TestQueenSplitUndoKeepsQueen: undoing a split brings back the queen it
// moved whatever her status now; an editor without force never deletes
// her with the daughter.
func TestQueenSplitUndoKeepsQueen(t *testing.T) {
	for _, tc := range []struct {
		status, mother, want string
	}{
		{"UNKNOWN", "", "UNKNOWN"},
		{"DEAD", "", "DEAD"},
		{"REPLACED", "", "REPLACED"},
		{"VIRGIN", "", "VIRGIN"},
		{"UNKNOWN", "requeened", "UNKNOWN"},
		{"ACTIVE", "requeened", "REPLACED"},
	} {
		t.Run(tc.status+"/"+tc.mother, func(t *testing.T) {
			f := newSplitFixture(t)
			cb := f.signIn(bernd)
			mustStatus(t, f.call(f.c, "POST", "/api/apiaries/"+f.a+"/members", map[string]any{"userId": bernd.sub, "role": "EDITOR"}), http.StatusCreated)
			q := f.queen(f.c, "/api/queens", map[string]any{"hiveId": f.h, "year": 2025, "installedAt": "2025-05-01T00:00:00.000Z"}, http.StatusCreated)
			s := f.split(cb, f.h, f.body(map[string]any{"queenDisposition": "MOVED_TO_NEW", "queenId": q.ID}))
			if tc.status != "ACTIVE" {
				mustStatus(t, f.call(cb, "PATCH", "/api/queens/"+q.ID, map[string]any{"status": tc.status}), http.StatusOK)
			}
			var newer queenTestJSON
			if tc.mother != "" {
				newer = f.queen(cb, "/api/queens", map[string]any{"hiveId": f.h, "year": 2026}, http.StatusCreated)
			}
			mustStatus(t, f.call(cb, "DELETE", "/api/hives/"+f.h+"/splits/"+s.SplitID, nil), http.StatusOK)
			back := f.queen(cb, "/api/queens/"+q.ID+"/history", nil, http.StatusOK)
			if back.HiveID == nil || *back.HiveID != f.h || back.Status != tc.want || back.kinds() != "SPLIT_UNDO,SPLIT,INSTALL" {
				t.Errorf("after undo: %+v", back)
			}
			if tc.mother != "" {
				if aq := f.activeQueen(cb, f.h); aq["id"] != newer.ID {
					t.Errorf("mother after undo: %v", aq)
				}
			}
		})
	}
}

// TestQueenSplitOtherKeeper: a queen whose keeper is not the one of the
// daughter does not move with a split.
func TestQueenSplitOtherKeeper(t *testing.T) {
	f := newSplitFixture(t)
	q := f.queen(f.c, "/api/queens", map[string]any{"hiveId": f.h, "year": 2025}, http.StatusCreated)
	f.exec(`UPDATE queens SET owner_sub = ? WHERE id = ?`, bernd.sub, q.ID)
	w := f.call(f.c, "POST", "/api/hives/"+f.h+"/split", f.body(map[string]any{"queenDisposition": "MOVED_TO_NEW", "queenId": q.ID}))
	mustStatus(t, w, http.StatusForbidden)
	if n := f.count("hives", "parent_hive_id = ?", f.h); n != 0 {
		t.Errorf("%d daughters after a refused split", n)
	}
}

// TestQueenExportErase: the export holds the keeper's queens with their
// events; after /vos/erase there are none.
func TestQueenExportErase(t *testing.T) {
	f := newSplitFixture(t)
	f.queen(f.c, "/api/queens", map[string]any{"hiveId": f.h, "year": 2025, "notes": "von Imkerei Muster"}, http.StatusCreated)
	f.queen(f.c, "/api/queens", map[string]any{"year": 2024}, http.StatusCreated)
	var data struct {
		Queens []struct {
			Notes  *string `json:"notes"`
			Color  *string `json:"color"`
			Events []struct {
				Kind string `json:"kind"`
			} `json:"events"`
		} `json:"queens"`
	}
	decodeBody(t, f.vosExport(anna.sub), &data)
	if len(data.Queens) != 2 || data.Queens[0].Notes == nil || len(data.Queens[0].Events) != 1 || data.Queens[0].Events[0].Kind != "INSTALL" ||
		*data.Queens[1].Color != "GREEN" {
		t.Fatalf("export: %+v", data)
	}
	if strings.Contains(f.logs.String(), "Muster") {
		t.Error("the notes of a queen are in the log")
	}
	mustStatus(t, f.vosCall("POST", "/vos/erase?subject="+anna.sub), http.StatusOK)
	decodeBody(t, f.vosExport(anna.sub), &data)
	if len(data.Queens) != 0 || f.count("queens", "1 = 1")+f.count("queen_events", "1 = 1") != 0 {
		t.Errorf("after erase: %+v", data)
	}
}

// TestQueenHiveDeleted: deleting a hive for good deletes its queens.
func TestQueenHiveDeleted(t *testing.T) {
	f := newSplitFixture(t)
	q := f.queen(f.c, "/api/queens", map[string]any{"hiveId": f.h}, http.StatusCreated)
	mustStatus(t, f.call(f.c, "DELETE", "/api/hives/"+f.h, nil), http.StatusOK)
	mustStatus(t, f.call(f.c, "DELETE", "/api/hives/"+f.h+"/permanent", nil), http.StatusNoContent)
	if n := f.count("queens", "id = ?", q.ID); n != 0 {
		t.Error("the queen outlived her hive")
	}
}
