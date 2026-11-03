package api_test

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// batchT is what the tests read of a batch inspection.
type batchT struct {
	ID          string  `json:"id"`
	ApiaryID    string  `json:"apiaryId"`
	Name        string  `json:"name"`
	Status      string  `json:"status"`
	StartedAt   *string `json:"startedAt"`
	CompletedAt *string `json:"completedAt"`
	Hives       []struct {
		ID           string  `json:"id"`
		HiveID       string  `json:"hiveId"`
		Order        int     `json:"order"`
		Status       string  `json:"status"`
		InspectionID *string `json:"inspectionId"`
		CompletedAt  *string `json:"completedAt"`
		SkippedCount int     `json:"skippedCount"`
		Hive         *struct {
			ID   string `json:"id"`
			Name string `json:"name"`
		} `json:"hive"`
	} `json:"hives"`
	Progress struct {
		Total                     int      `json:"total"`
		Completed                 int      `json:"completed"`
		Pending                   int      `json:"pending"`
		Cancelled                 int      `json:"cancelled"`
		ElapsedMinutes            *int     `json:"elapsedMinutes"`
		AverageMinutesPerHive     *float64 `json:"averageMinutesPerHive"`
		EstimatedRemainingMinutes *int     `json:"estimatedRemainingMinutes"`
	} `json:"progress"`
}

// currentT is what the tests read of the current hive of a batch.
type currentT struct {
	BatchInspectionHive struct {
		HiveID       string `json:"hiveId"`
		Order        int    `json:"order"`
		SkippedCount int    `json:"skippedCount"`
		Hive         *struct {
			Name string `json:"name"`
		} `json:"hive"`
	} `json:"batchInspectionHive"`
	Position    int  `json:"position"`
	HasNext     bool `json:"hasNext"`
	HasPrevious bool `json:"hasPrevious"`
}

// inspectT is the answer of POST …/inspect.
type inspectT struct {
	Inspection struct {
		ID     string `json:"id"`
		HiveID string `json:"hiveId"`
		Status string `json:"status"`
	} `json:"inspection"`
	Next *currentT `json:"next"`
}

func (e *env) batch(c *http.Cookie, id string) batchT {
	e.t.Helper()
	w := e.call(c, "GET", "/api/batch-inspections/"+id, nil)
	mustStatus(e.t, w, http.StatusOK)
	var b batchT
	decodeBody(e.t, w, &b)
	return b
}

func (e *env) newBatch(c *http.Cookie, apiary string, hives ...string) batchT {
	e.t.Helper()
	w := e.call(c, "POST", "/api/batch-inspections", map[string]any{"name": "Herbstrunde", "apiaryId": apiary, "hiveIds": hives})
	mustStatus(e.t, w, http.StatusCreated)
	var b batchT
	decodeBody(e.t, w, &b)
	return b
}

// message returns the message of an error answer.
func message(t *testing.T, w *httptest.ResponseRecorder) string {
	t.Helper()
	var body struct {
		Message string `json:"message"`
	}
	decodeBody(t, w, &body)
	return body.Message
}

// mustFail fails unless w has status and message.
func mustFail(t *testing.T, w *httptest.ResponseRecorder, status int, msg string) {
	t.Helper()
	mustStatus(t, w, status)
	if got := message(t, w); got != msg {
		t.Fatalf("message %q, want %q", got, msg)
	}
}

// batchFixture is Anna's apiary with the hives A, B and C; B has a brood
// box with 5 of 10 frames.
type batchFixture struct {
	*env
	c       *http.Cookie
	apiary  string
	a, b, h string
}

func newBatchFixture(t *testing.T) *batchFixture {
	t.Helper()
	f := &batchFixture{env: newEnv(t)}
	f.c = f.signIn(anna)
	var a, x idJSON
	decodeBody(t, f.call(f.c, "POST", "/api/apiaries", map[string]any{"name": "Garten am Bach"}), &a)
	f.apiary = a.ID
	for i, dst := range []*string{&f.a, &f.b, &f.h} {
		body := map[string]any{"name": fmt.Sprintf("Volk %c", 'A'+i), "apiaryId": a.ID, "positionRow": 0, "positionCol": i}
		if dst == &f.b {
			body["boxes"] = []any{box(0, 5, "BROOD", nil)}
		}
		w := f.call(f.c, "POST", "/api/hives", body)
		mustStatus(t, w, http.StatusCreated)
		decodeBody(t, w, &x)
		*dst = x.ID
	}
	return f
}

func TestGoldenBatches(t *testing.T) {
	f := newBatchFixture(t)
	w := f.call(f.c, "POST", "/api/batch-inspections", map[string]any{"name": "Herbstdurchsicht", "apiaryId": f.apiary,
		"hiveIds": []string{f.a, f.b, f.h}})
	mustStatus(t, w, http.StatusCreated)
	golden(t, "batch-create", w)
	var b batchT
	decodeBody(t, w, &b)
	f.now = f.now.Add(5 * time.Minute)
	mustStatus(t, f.call(f.c, "POST", "/api/batch-inspections/"+b.ID+"/start", nil), http.StatusCreated)
	w = f.call(f.c, "GET", "/api/batch-inspections/"+b.ID+"/current", nil)
	mustStatus(t, w, http.StatusOK)
	golden(t, "batch-current", w)
	f.now = f.now.Add(30 * time.Minute)
	w = f.call(f.c, "POST", "/api/batch-inspections/"+b.ID+"/inspect", map[string]any{"hiveId": f.a, "date": "2026-10-26T12:30:00.000Z",
		"notes": "ruhig", "observations": map[string]any{"strength": 8, "queenSeen": true}, "actions": []any{frame(1)}})
	mustStatus(t, w, http.StatusCreated)
	golden(t, "batch-inspect", w)
	w = f.call(f.c, "GET", "/api/batch-inspections/"+b.ID, nil)
	mustStatus(t, w, http.StatusOK)
	golden(t, "batch-get", w)
	f.newBatch(f.c, f.apiary, f.h)
	w = f.call(f.c, "GET", "/api/batch-inspections?apiaryId="+f.apiary, nil)
	mustStatus(t, w, http.StatusOK)
	golden(t, "batch-list", w)
}

// TestBatchFlow: the queue of three hives A, B and C with skip, a wrong
// hive, an inspection with frames, a cancelled hive and the end.
func TestBatchFlow(t *testing.T) {
	f := newBatchFixture(t)
	b := f.newBatch(f.c, f.apiary, f.a, f.b, f.h)
	if b.Status != "DRAFT" || b.StartedAt != nil || len(b.Hives) != 3 || b.Hives[0].HiveID != f.a || b.Hives[2].Order != 2 ||
		b.Progress.ElapsedMinutes != nil || b.Progress.Total != 3 || b.Progress.Pending != 3 {
		t.Fatalf("new batch: %+v", b)
	}
	path := "/api/batch-inspections/" + b.ID
	mustStatus(t, f.call(f.c, "POST", path+"/start", nil), http.StatusCreated)
	var cur currentT
	w := f.call(f.c, "GET", path+"/current", nil)
	mustStatus(t, w, http.StatusOK)
	decodeBody(t, w, &cur)
	if cur.BatchInspectionHive.HiveID != f.a || cur.Position != 1 || !cur.HasNext || cur.HasPrevious {
		t.Fatalf("current after the start: %+v", cur)
	}
	w = f.call(f.c, "POST", path+"/skip", nil)
	mustStatus(t, w, http.StatusCreated)
	decodeBody(t, w, &cur)
	if cur.BatchInspectionHive.HiveID != f.b || cur.Position != 1 || !cur.HasNext || cur.HasPrevious {
		t.Fatalf("current after the skip: %+v", cur)
	}
	b = f.batch(f.c, b.ID)
	if last := b.Hives[2]; last.HiveID != f.a || last.SkippedCount != 1 || last.Order != 3 || last.Status != "PENDING" {
		t.Fatalf("queue after the skip: %+v", b.Hives)
	}

	mustFail(t, f.call(f.c, "POST", path+"/inspect", map[string]any{"hiveId": f.a, "date": "2026-10-26T11:00:00.000Z"}),
		http.StatusBadRequest, "Inspection hive does not match current hive in batch")
	f.now = f.now.Add(30 * time.Minute)
	w = f.call(f.c, "POST", path+"/inspect", map[string]any{"hiveId": f.b, "date": "2026-10-26T12:15:00.000Z",
		"actions": []any{frame(2)}})
	mustStatus(t, w, http.StatusCreated)
	var res inspectT
	decodeBody(t, w, &res)
	if res.Inspection.HiveID != f.b || res.Inspection.Status != "COMPLETED" || res.Next == nil ||
		res.Next.BatchInspectionHive.HiveID != f.h || res.Next.Position != 2 || !res.Next.HasNext || !res.Next.HasPrevious {
		t.Fatalf("inspect of B: %s", w.Body.String())
	}
	var in struct {
		Status  string       `json:"status"`
		Actions []actionJSON `json:"actions"`
	}
	decodeBody(t, f.call(f.c, "GET", "/api/inspections/"+res.Inspection.ID, nil), &in)
	if in.Status != "COMPLETED" || len(in.Actions) != 1 || in.Actions[0].Type != "FRAME" || in.Actions[0].Details["quantity"] != 2.0 {
		t.Fatalf("inspection of B: %+v", in)
	}
	if got := f.frames(f.c, f.b); len(got) != 1 || got[0] != 7 {
		t.Fatalf("frames of B: %v", got)
	}
	b = f.batch(f.c, b.ID)
	if p := b.Progress; p.Completed != 1 || p.Pending != 2 || p.ElapsedMinutes == nil || *p.ElapsedMinutes != 30 ||
		p.AverageMinutesPerHive == nil || *p.AverageMinutesPerHive != 30 || p.EstimatedRemainingMinutes == nil || *p.EstimatedRemainingMinutes != 60 {
		t.Fatalf("progress after 30 minutes: %+v", p)
	}
	if h := b.Hives[0]; h.HiveID != f.b || h.Status != "COMPLETED" || h.InspectionID == nil || *h.InspectionID != res.Inspection.ID ||
		h.CompletedAt == nil || *h.CompletedAt != "2026-10-26T12:30:00.000Z" {
		t.Fatalf("entry of B: %+v", h)
	}

	w = f.call(f.c, "DELETE", path+"/hives/"+f.h, nil)
	mustStatus(t, w, http.StatusOK)
	decodeBody(t, w, &b)
	if b.Status != "IN_PROGRESS" || b.Hives[1].Status != "CANCELLED" || b.Progress.Cancelled != 1 {
		t.Fatalf("after cancelling C: %+v", b)
	}
	decodeBody(t, f.call(f.c, "GET", path+"/current", nil), &cur)
	if cur.BatchInspectionHive.HiveID != f.a || cur.Position != 3 || cur.HasNext || !cur.HasPrevious {
		t.Fatalf("current after cancelling C: %+v", cur)
	}
	f.now = f.now.Add(10 * time.Minute)
	w = f.call(f.c, "POST", path+"/inspect", map[string]any{"hiveId": f.a, "date": "2026-10-26T12:35:00.000Z"})
	mustStatus(t, w, http.StatusCreated)
	if !strings.Contains(w.Body.String(), `"next":null`) {
		t.Fatalf("inspect of the last hive: %s", w.Body.String())
	}
	b = f.batch(f.c, b.ID)
	if b.Status != "COMPLETED" || b.CompletedAt == nil || *b.CompletedAt != "2026-10-26T12:40:00.000Z" || b.Progress.Pending != 0 {
		t.Fatalf("batch at the end: %+v", b)
	}
	mustFail(t, f.call(f.c, "GET", path+"/current", nil), http.StatusBadRequest, "Batch inspection is not active or in draft status")
}

// TestBatchStates: every step outside its states is 400, and a failed
// inspection changes nothing.
func TestBatchStates(t *testing.T) {
	f := newBatchFixture(t)
	b := f.newBatch(f.c, f.apiary, f.a, f.b)
	path := "/api/batch-inspections/" + b.ID
	inspect := map[string]any{"hiveId": f.a, "date": "2026-10-26T11:00:00.000Z"}
	const notInProgress = "Batch inspection is not in progress"

	// DRAFT: no skip, no inspection; the current hive and changes work.
	mustFail(t, f.call(f.c, "POST", path+"/skip", nil), http.StatusBadRequest, notInProgress)
	mustFail(t, f.call(f.c, "POST", path+"/inspect", inspect), http.StatusBadRequest, notInProgress)
	mustStatus(t, f.call(f.c, "GET", path+"/current", nil), http.StatusOK)
	mustStatus(t, f.call(f.c, "PATCH", path, map[string]any{"name": "Neuer Name"}), http.StatusOK)
	w := f.call(f.c, "PATCH", path+"/reorder", map[string]any{"hiveOrders": []any{
		map[string]any{"hiveId": f.a, "order": 5}, map[string]any{"hiveId": f.b, "order": 1}}})
	mustStatus(t, w, http.StatusOK)
	decodeBody(t, w, &b)
	if b.Name != "Neuer Name" || b.Hives[0].HiveID != f.b || b.Hives[1].Order != 5 {
		t.Fatalf("after the changes: %+v", b)
	}

	// IN_PROGRESS: no more changes; a second start is a repeat (200).
	mustStatus(t, f.call(f.c, "POST", path+"/start", nil), http.StatusCreated)
	mustFail(t, f.call(f.c, "PATCH", path, map[string]any{"name": "x"}), http.StatusBadRequest,
		"Can only update batch inspection name when in DRAFT status")
	mustFail(t, f.call(f.c, "PATCH", path+"/reorder", map[string]any{"hiveOrders": []any{}}), http.StatusBadRequest,
		"Can only reorder hives when batch is in DRAFT status")
	mustStatus(t, f.call(f.c, "POST", path+"/start", nil), http.StatusOK)

	// A failed inspection leaves the entry pending and the boxes alone.
	bad := map[string]any{"hiveId": f.b, "date": "2026-10-26T11:00:00.000Z", "observations": map[string]any{"strength": 2000},
		"actions": []any{frame(3)}}
	mustStatus(t, f.call(f.c, "POST", path+"/inspect", bad), http.StatusBadRequest)
	if b = f.batch(f.c, b.ID); b.Hives[0].Status != "PENDING" || b.Hives[0].InspectionID != nil {
		t.Fatalf("after a failed inspection: %+v", b.Hives)
	}
	if got := f.frames(f.c, f.b); got[0] != 5 || f.count("inspections", "1 = 1") != 0 {
		t.Fatalf("boxes %v or inspections after a failed inspection", got)
	}

	// COMPLETED: cancelling all ends the batch; nothing goes after that.
	mustStatus(t, f.call(f.c, "DELETE", path+"/hives/"+f.a, nil), http.StatusOK)
	w = f.call(f.c, "DELETE", path+"/hives/"+f.b, nil)
	mustStatus(t, w, http.StatusOK)
	decodeBody(t, w, &b)
	if b.Status != "COMPLETED" || b.CompletedAt == nil || b.Progress.Cancelled != 2 {
		t.Fatalf("after cancelling all: %+v", b)
	}
	// Leaving out a hive left out already is a repeat, even now.
	mustStatus(t, f.call(f.c, "DELETE", path+"/hives/"+f.a, nil), http.StatusOK)
	mustFail(t, f.call(f.c, "POST", path+"/skip", nil), http.StatusBadRequest, notInProgress)
	mustFail(t, f.call(f.c, "POST", path+"/inspect", inspect), http.StatusBadRequest, notInProgress)
	mustFail(t, f.call(f.c, "PATCH", path, map[string]any{"name": "x"}), http.StatusBadRequest,
		"Can only update batch inspection name when in DRAFT status")
	mustFail(t, f.call(f.c, "POST", path+"/start", nil), http.StatusBadRequest, "Can only start batch inspection from DRAFT status")
	// Deleting works in any status.
	w = f.call(f.c, "DELETE", path, nil)
	mustStatus(t, w, http.StatusOK)
	if w.Body.String() != `{"message":"Batch inspection deleted successfully"}`+"\n" {
		t.Fatalf("delete: %s", w.Body.String())
	}
	mustFail(t, f.call(f.c, "GET", path, nil), http.StatusNotFound, "Batch inspection not found")

	// A DRAFT whose hives are all cancelled is completed too, as in
	// Stockkarte; one without pending hives has no current hive.
	b = f.newBatch(f.c, f.apiary, f.a)
	mustStatus(t, f.call(f.c, "DELETE", "/api/batch-inspections/"+b.ID+"/hives/"+f.a, nil), http.StatusOK)
	if b = f.batch(f.c, b.ID); b.Status != "COMPLETED" {
		t.Fatalf("draft without hives: %+v", b)
	}
	b = f.newBatch(f.c, f.apiary, f.a)
	mustStatus(t, f.call(f.c, "POST", "/api/batch-inspections/"+b.ID+"/start", nil), http.StatusCreated)
	mustStatus(t, f.call(f.c, "POST", "/api/batch-inspections/"+b.ID+"/skip", nil), http.StatusCreated)
	mustStatus(t, f.call(f.c, "POST", "/api/batch-inspections/"+b.ID+"/skip", ""), http.StatusCreated)
	// A body that is not JSON is still refused.
	r := httptest.NewRequest("POST", "/api/batch-inspections/"+b.ID+"/skip", strings.NewReader("x=1"))
	r.AddCookie(f.c)
	r.Header.Set("Origin", moduleURL)
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	mustStatus(t, f.do(r), http.StatusUnsupportedMediaType)
}

// TestBatchChunkedNoBody: a chunked body of unknown length counts as
// empty when it is, at routes without a body only; one byte without a
// Content-Type is refused, JSON goes through as before.
func TestBatchChunkedNoBody(t *testing.T) {
	f := newBatchFixture(t)
	b := f.newBatch(f.c, f.apiary, f.a, f.b)
	chunked := func(path, body, contentType string) int {
		t.Helper()
		r := httptest.NewRequest("POST", path, io.NopCloser(strings.NewReader(body)))
		r.ContentLength = -1
		r.TransferEncoding = []string{"chunked"}
		r.AddCookie(f.c)
		r.Header.Set("Origin", moduleURL)
		if contentType != "" {
			r.Header.Set("Content-Type", contentType)
		}
		return f.do(r).Code
	}
	path := "/api/batch-inspections/" + b.ID
	// 201 starts the DRAFT, 200 answers a batch started already.
	if got := chunked(path+"/start", "", ""); got != http.StatusCreated {
		t.Errorf("empty chunked start: %d", got)
	}
	if got := chunked(path+"/start", "x", ""); got != http.StatusUnsupportedMediaType {
		t.Errorf("chunked x without Content-Type: %d", got)
	}
	if got := chunked(path+"/start", "{}", "application/json"); got != http.StatusOK {
		t.Errorf("chunked JSON: %d", got)
	}
	if got := chunked(path+"/skip", "", ""); got != http.StatusCreated {
		t.Errorf("empty chunked skip: %d", got)
	}
	// A route that takes a body still needs JSON.
	if got := chunked("/api/batch-inspections", "", ""); got != http.StatusUnsupportedMediaType {
		t.Errorf("empty chunked create: %d", got)
	}
}

func TestBatchValidation(t *testing.T) {
	f := newBatchFixture(t)
	var other, foreign idJSON
	decodeBody(t, f.call(f.c, "POST", "/api/apiaries", map[string]any{"name": "Obstwiese"}), &other)
	decodeBody(t, f.call(f.c, "POST", "/api/hives", map[string]any{"name": "Fremdvolk", "apiaryId": other.ID}), &foreign)
	b := f.newBatch(f.c, f.apiary, f.a, f.b)
	many := make([]string, 201)
	for i := range many {
		many[i] = fmt.Sprintf("00000000-0000-4000-9000-%012d", i)
	}
	const secretName = "Geheimrunde"
	create := func(more map[string]any) map[string]any {
		body := map[string]any{"name": secretName, "apiaryId": f.apiary, "hiveIds": []string{f.a}}
		for k, v := range more {
			if v == nil {
				delete(body, k)
				continue
			}
			body[k] = v
		}
		return body
	}
	path := "/api/batch-inspections/" + b.ID
	order := func(hive string, order any) map[string]any {
		return map[string]any{"hiveOrders": []any{map[string]any{"hiveId": hive, "order": order}}}
	}
	for _, tc := range []struct {
		name, method, path string
		body               any
		want               string
	}{
		{"hive of another apiary", "POST", "", create(map[string]any{"hiveIds": []string{f.a, foreign.ID}}), "One or more hives do not belong to this apiary"},
		{"unknown hive", "POST", "", create(map[string]any{"hiveIds": []string{many[0]}}), "One or more hives do not belong to this apiary"},
		{"repeated hive", "POST", "", create(map[string]any{"hiveIds": []string{f.a, f.b, f.a}}), "hiveIds must not repeat a hive"},
		{"201 hives", "POST", "", create(map[string]any{"hiveIds": many}), "hiveIds must hold 1 to 200 hives"},
		{"no hives", "POST", "", create(map[string]any{"hiveIds": []string{}}), "hiveIds must hold 1 to 200 hives"},
		{"hive no UUID", "POST", "", create(map[string]any{"hiveIds": []string{"Volk A"}}), "hiveIds must be a UUID"},
		{"empty name", "POST", "", create(map[string]any{"name": ""}), "name must not be empty"},
		{"blank name", "POST", "", create(map[string]any{"name": "   "}), "name must not be empty"},
		{"name too long", "POST", "", create(map[string]any{"name": strings.Repeat("ä", 201)}), "name is too long"},
		{"no name", "POST", "", create(map[string]any{"name": nil}), "name is required"},
		{"no apiary", "POST", "", create(map[string]any{"apiaryId": nil}), "apiaryId is required"},
		{"apiary no UUID", "POST", "", create(map[string]any{"apiaryId": secretName}), "apiaryId must be a UUID"},
		{"unknown field", "POST", "", create(map[string]any{"owner": "x"}), `invalid JSON: json: unknown field "owner"`},
		{"rename empty", "PATCH", path, map[string]any{"name": ""}, "name must not be empty"},
		{"rename too long", "PATCH", path, map[string]any{"name": strings.Repeat("x", 201)}, "name is too long"},
		{"rename null", "PATCH", path, map[string]any{"name": nil}, "name must not be null"},
		{"rename unknown field", "PATCH", path, map[string]any{"status": "COMPLETED"}, `invalid JSON: json: unknown field "status"`},
		{"reorder unknown hive", "PATCH", path + "/reorder", order(f.h, 1), "One or more hives are not in this batch inspection"},
		{"reorder negative", "PATCH", path + "/reorder", order(f.a, -1), "hiveOrders[0].order must be a whole number from 0 to 1000000"},
		{"reorder fraction", "PATCH", path + "/reorder", order(f.a, 1.5), "hiveOrders[0].order must be a whole number from 0 to 1000000"},
		{"reorder too far", "PATCH", path + "/reorder", order(f.a, 1000001), "hiveOrders[0].order must be a whole number from 0 to 1000000"},
		{"reorder no hive", "PATCH", path + "/reorder", map[string]any{"hiveOrders": []any{map[string]any{"order": 1}}}, "hiveOrders[0].hiveId is required"},
		{"reorder unknown field", "PATCH", path + "/reorder", map[string]any{"hiveOrders": []any{map[string]any{"hiveId": f.a, "order": 1, "x": 1}}},
			`invalid JSON: json: unknown field "x"`},
		{"reorder without list", "PATCH", path + "/reorder", map[string]any{}, "hiveOrders is required"},
		{"inspect unknown field", "POST", path + "/inspect", map[string]any{"hiveId": f.a, "date": "2026-10-26T11:00:00.000Z", "x": 1},
			`invalid JSON: json: unknown field "x"`},
		{"inspect without date", "POST", path + "/inspect", map[string]any{"hiveId": f.a}, "date is required"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := tc.path
			if p == "" {
				p = "/api/batch-inspections"
			}
			w := f.call(f.c, tc.method, p, tc.body)
			mustFail(t, w, http.StatusBadRequest, tc.want)
			if strings.Contains(w.Body.String(), secretName) || strings.Contains(w.Body.String(), "ää") {
				t.Errorf("the answer names the value: %s", w.Body.String())
			}
		})
	}
	if b2 := f.batch(f.c, b.ID); b2.Name != "Herbstrunde" || b2.Hives[0].Order != 0 {
		t.Fatalf("batch changed: %+v", b2)
	}
	if n := f.count("batch_inspections", "1 = 1"); n != 1 {
		t.Fatalf("%d batches", n)
	}
}

// TestBatchCascade: what goes with an apiary, a hive, an inspection and
// a batch.
func TestBatchCascade(t *testing.T) {
	tables := []string{"batch_inspections", "batch_inspection_hives", "quick_checks"}
	setup := func(t *testing.T) (*batchFixture, batchT, string) {
		f := newBatchFixture(t)
		b := f.newBatch(f.c, f.apiary, f.a, f.b)
		mustStatus(t, f.call(f.c, "POST", "/api/batch-inspections/"+b.ID+"/start", nil), http.StatusCreated)
		w := f.call(f.c, "POST", "/api/batch-inspections/"+b.ID+"/inspect", map[string]any{"hiveId": f.a, "date": "2026-10-26T11:00:00.000Z"})
		mustStatus(t, w, http.StatusCreated)
		var res inspectT
		decodeBody(t, w, &res)
		for _, body := range []map[string]any{
			{"apiaryId": f.apiary, "hiveId": f.a, "tags": []string{"calm"}},
			{"apiaryId": f.apiary, "hiveId": f.b, "note": "ruhig"},
			{"apiaryId": f.apiary, "note": "Stand gemäht"},
		} {
			mustStatus(t, f.call(f.c, "POST", "/api/quick-checks", body), http.StatusCreated)
		}
		return f, b, res.Inspection.ID
	}
	t.Run("apiary", func(t *testing.T) {
		f, _, _ := setup(t)
		mustStatus(t, f.call(f.c, "DELETE", "/api/apiaries/"+f.apiary, nil), http.StatusOK)
		for _, table := range tables {
			if n := f.count(table, "1 = 1"); n != 0 {
				t.Errorf("%d rows in %s", n, table)
			}
		}
	})
	t.Run("hive", func(t *testing.T) {
		f, b, _ := setup(t)
		mustStatus(t, f.call(f.c, "DELETE", "/api/hives/"+f.a+"/permanent", nil), http.StatusNoContent)
		if f.count("batch_inspection_hives", "hive_id = ?", f.a) != 0 || f.count("quick_checks", "hive_id = ?", f.a) != 0 {
			t.Error("entries or quick checks of the hive left")
		}
		if f.count("batch_inspection_hives", "hive_id = ?", f.b) != 1 || f.count("quick_checks", "1 = 1") != 2 ||
			f.count("batch_inspections", "id = ?", b.ID) != 1 {
			t.Error("more went than the hive")
		}
	})
	t.Run("inspection", func(t *testing.T) {
		f, b, insp := setup(t)
		mustStatus(t, f.call(f.c, "DELETE", "/api/inspections/"+insp, nil), http.StatusOK)
		b = f.batch(f.c, b.ID)
		if h := b.Hives[0]; h.HiveID != f.a || h.Status != "COMPLETED" || h.InspectionID != nil {
			t.Errorf("entry after deleting its inspection: %+v", h)
		}
	})
	t.Run("batch", func(t *testing.T) {
		f, b, insp := setup(t)
		mustStatus(t, f.call(f.c, "DELETE", "/api/batch-inspections/"+b.ID, nil), http.StatusOK)
		if f.count("batch_inspections", "1 = 1") != 0 || f.count("batch_inspection_hives", "1 = 1") != 0 {
			t.Error("batch left")
		}
		mustStatus(t, f.call(f.c, "GET", "/api/inspections/"+insp, nil), http.StatusOK)
	})
}

// TestMoveHiveLeavesBatches: a hive that moves to another apiary takes
// its quick checks along and leaves the queues there.
func TestMoveHiveLeavesBatches(t *testing.T) {
	s := newShared(t)
	var c, y idJSON
	decodeBody(t, s.call(s.anna, "POST", "/api/apiaries", map[string]any{"name": "Obstwiese"}), &c)
	decodeBody(t, s.call(s.anna, "POST", "/api/hives", map[string]any{"name": "Volk 2", "apiaryId": s.a.ID}), &y)
	var q idJSON
	decodeBody(t, s.call(s.bernd, "POST", "/api/quick-checks", map[string]any{"apiaryId": s.a.ID, "hiveId": s.h.ID, "note": "ruhig"}), &q)
	both := s.newBatch(s.anna, s.a.ID, s.h.ID, y.ID)
	alone := s.newBatch(s.anna, s.a.ID, s.h.ID)
	mustStatus(t, s.call(s.anna, "POST", "/api/batch-inspections/"+both.ID+"/start", nil), http.StatusCreated)
	mustStatus(t, s.call(s.clara, "GET", "/api/quick-checks/"+q.ID, nil), http.StatusOK)

	mustStatus(t, s.call(s.anna, "PATCH", "/api/hives/"+s.h.ID, map[string]any{"apiaryId": c.ID}), http.StatusOK)
	// Clara views A only: the quick check of the hive is gone for her.
	mustStatus(t, s.call(s.clara, "GET", "/api/quick-checks/"+q.ID, nil), http.StatusNotFound)
	var list []idJSON
	decodeBody(t, s.call(s.clara, "GET", "/api/quick-checks", nil), &list)
	for _, x := range list {
		if x.ID == q.ID {
			t.Fatal("Clara still lists the quick check")
		}
	}
	var got struct {
		ApiaryID string `json:"apiaryId"`
	}
	decodeBody(t, s.call(s.anna, "GET", "/api/quick-checks/"+q.ID, nil), &got)
	if got.ApiaryID != c.ID {
		t.Fatalf("quick check in %s, want %s", got.ApiaryID, c.ID)
	}
	b := s.batch(s.anna, both.ID)
	if b.Status != "IN_PROGRESS" || b.Hives[0].HiveID != s.h.ID || b.Hives[0].Status != "CANCELLED" || b.Hives[1].Status != "PENDING" {
		t.Fatalf("batch with both hives: %+v", b)
	}
	if b = s.batch(s.anna, alone.ID); b.Status != "COMPLETED" || b.Hives[0].Status != "CANCELLED" {
		t.Fatalf("batch of the moved hive alone: %+v", b)
	}
	// The entry keeps hiveId, but the hive at another apiary is null
	// everywhere (2c-ii); the hive still there keeps its details.
	b = s.batch(s.anna, both.ID)
	if b.Hives[0].HiveID != s.h.ID || b.Hives[0].Hive != nil || b.Hives[1].Hive == nil || b.Hives[1].Hive.Name != "Volk 2" {
		t.Fatalf("hives after the move: %+v", b.Hives)
	}
	var listed []batchT
	decodeBody(t, s.call(s.clara, "GET", "/api/batch-inspections?apiaryId="+s.a.ID, nil), &listed)
	for _, x := range listed {
		for _, h := range x.Hives {
			if h.HiveID == s.h.ID && h.Hive != nil {
				t.Fatalf("the list shows the moved hive: %+v", x)
			}
		}
	}
	if w := s.call(s.clara, "GET", "/api/batch-inspections?apiaryId="+s.a.ID, nil); strings.Contains(w.Body.String(), `"Volk 1"`) {
		t.Fatalf("the list names the moved hive: %s", w.Body.String())
	}
	// current shows the entry of the hive that stayed, with its details.
	var cur currentT
	decodeBody(t, s.call(s.anna, "GET", "/api/batch-inspections/"+both.ID+"/current", nil), &cur)
	if cur.BatchInspectionHive.HiveID != y.ID || cur.BatchInspectionHive.Hive == nil {
		t.Fatalf("current after the move: %+v", cur)
	}
	// Back in A, nothing comes back to life; a batch of C keeps it.
	inC := s.newBatch(s.anna, c.ID, s.h.ID)
	mustStatus(t, s.call(s.anna, "PATCH", "/api/hives/"+s.h.ID, map[string]any{"notes": "umgezogen"}), http.StatusOK)
	if b = s.batch(s.anna, inC.ID); b.Hives[0].Status != "PENDING" {
		t.Fatalf("a change without move cancelled: %+v", b)
	}
}

// TestBatchIDOR: batches and quick checks of Dieter's apiary B are out of
// reach for Anna and Bernd, whatever they send: always 404.
func TestBatchIDOR(t *testing.T) {
	s := newShared(t)
	theirs := s.newBatch(s.dieter, s.b.ID, s.hb.ID)
	var q idJSON
	decodeBody(t, s.call(s.dieter, "POST", "/api/quick-checks", map[string]any{"apiaryId": s.b.ID, "hiveId": s.hb.ID, "tags": []string{"calm"}}), &q)
	path := "/api/batch-inspections/" + theirs.ID
	for _, c := range []*http.Cookie{s.anna, s.bernd} {
		for _, tc := range []struct {
			method, path string
			body         any
		}{
			{"GET", path, nil},
			{"PATCH", path, map[string]any{"name": "x"}},
			{"DELETE", path, nil},
			{"PATCH", path + "/reorder", map[string]any{"hiveOrders": []any{}}},
			{"POST", path + "/start", nil},
			{"GET", path + "/current", nil},
			{"POST", path + "/skip", nil},
			{"DELETE", path + "/hives/" + s.hb.ID, nil},
			{"POST", path + "/inspect", map[string]any{"hiveId": s.hb.ID, "date": "2026-10-26T11:00:00.000Z"}},
			{"POST", "/api/batch-inspections", map[string]any{"name": "x", "apiaryId": s.b.ID, "hiveIds": []string{s.hb.ID}}},
			{"GET", "/api/batch-inspections?apiaryId=" + s.b.ID, nil},
			{"GET", "/api/quick-checks/" + q.ID, nil},
			{"DELETE", "/api/quick-checks/" + q.ID, nil},
			{"POST", "/api/quick-checks", map[string]any{"apiaryId": s.b.ID, "note": "x"}},
			{"POST", "/api/quick-checks", map[string]any{"apiaryId": s.a.ID, "hiveId": s.hb.ID, "note": "x"}},
			{"GET", "/api/quick-checks?apiaryId=" + s.b.ID, nil},
			{"GET", "/api/today/round/" + s.b.ID, nil},
		} {
			mustStatus(t, s.call(c, tc.method, tc.path, tc.body), http.StatusNotFound)
		}
		for _, p := range []string{"/api/batch-inspections", "/api/quick-checks"} {
			r := httptest.NewRequest("GET", p, nil)
			r.AddCookie(c)
			r.Header.Set("X-Apiary-Id", s.b.ID)
			mustStatus(t, s.do(r), http.StatusNotFound)
		}
		// The lists of all apiaries leave B out.
		var list []idJSON
		decodeBody(t, s.call(c, "GET", "/api/batch-inspections", nil), &list)
		decodeBody(t, s.call(c, "GET", "/api/quick-checks", nil), &list)
		for _, x := range list {
			if x.ID == theirs.ID || x.ID == q.ID {
				t.Fatal("a list holds Dieter's data")
			}
		}
	}
	if b := s.batch(s.dieter, theirs.ID); b.Name != "Herbstrunde" || b.Status != "DRAFT" || b.Hives[0].Status != "PENDING" {
		t.Fatalf("Dieter's batch changed: %+v", b)
	}
	mustStatus(t, s.call(s.dieter, "GET", "/api/quick-checks/"+q.ID, nil), http.StatusOK)
	if n := s.count("quick_checks", "note = 'x'"); n != 0 {
		t.Fatalf("%d quick checks stored", n)
	}
}

// TestBatchInspectReplay: inspect with the id of the client is taken once;
// a repeat by the same person for the same entry answers 200 with what is
// stored, also after the end of the batch, and changes nothing.
func TestBatchInspectReplay(t *testing.T) {
	s := newShared(t)
	var y idJSON
	decodeBody(t, s.call(s.anna, "POST", "/api/hives", map[string]any{"name": "Volk 2", "apiaryId": s.a.ID}), &y)
	mustStatus(t, s.call(s.anna, "PUT", "/api/hives/"+s.h.ID+"/boxes", map[string]any{"boxes": []any{box(0, 10, "BROOD", nil)}}),
		http.StatusOK)
	b := s.newBatch(s.anna, s.a.ID, s.h.ID, y.ID)
	path := "/api/batch-inspections/" + b.ID
	mustStatus(t, s.call(s.anna, "POST", path+"/start", nil), http.StatusCreated)
	other := s.newBatch(s.anna, s.a.ID, s.h.ID)
	mustStatus(t, s.call(s.anna, "POST", "/api/batch-inspections/"+other.ID+"/start", nil), http.StatusCreated)
	const id, last, single = "7d0c6a8e-1f2b-4c3d-9e4f-5a6b7c8d9e0f", "9f2e8c0a-3b4d-4e5f-8a7b-8c9d0e1f2a3b", "8e1d7b9f-2a3c-4d5e-8f60-718293a4b5c6"
	body := func(id, hive string) map[string]any {
		return map[string]any{"id": id, "hiveId": hive, "date": "2026-10-25T10:00:00.000Z", "notes": "Geheimnotiz",
			"actions": []any{frame(2), action("NOTE", map[string]any{"content": "Windel"}, nil)}}
	}
	first := s.call(s.bernd, "POST", path+"/inspect", body(id, s.h.ID))
	mustStatus(t, first, http.StatusCreated)
	var res inspectT
	decodeBody(t, first, &res)
	if res.Inspection.ID != id || res.Next == nil || res.Next.BatchInspectionHive.HiveID != y.ID {
		t.Fatalf("first inspect: %s", first.Body.String())
	}
	done := s.batch(s.anna, b.ID).Hives[0].CompletedAt
	actions := s.count("actions", "inspection_id = ?", id)
	s.now = s.now.Add(10 * time.Minute)
	// An inspection of Bernd outside the batch, for the current hive.
	mustStatus(t, s.call(s.bernd, "POST", "/api/inspections", map[string]any{"id": single, "hiveId": y.ID, "date": "2026-10-25T10:00:00.000Z"}),
		http.StatusCreated)

	for _, tc := range []struct {
		name   string
		who    *http.Cookie
		path   string
		body   map[string]any
		status int
	}{
		{"repeat", s.bernd, path, body(id, s.h.ID), http.StatusOK},
		{"repeat with an upper-case id", s.bernd, path, body(strings.ToUpper(id), s.h.ID), http.StatusOK},
		{"repeat with other fields", s.bernd, path, func() map[string]any {
			x := body(id, s.h.ID)
			x["notes"], x["actions"] = "anders", []any{frame(5)}
			return x
		}(), http.StatusOK},
		{"another person", s.anna, path, body(id, s.h.ID), http.StatusConflict},
		{"another hive", s.bernd, path, body(id, y.ID), http.StatusConflict},
		{"another batch", s.bernd, "/api/batch-inspections/" + other.ID, body(id, s.h.ID), http.StatusConflict},
		{"id of POST /api/inspections", s.bernd, path, body(single, y.ID), http.StatusConflict},
		{"viewer", s.clara, path, body(id, s.h.ID), http.StatusForbidden},
		{"no access", s.dieter, path, body(id, s.h.ID), http.StatusNotFound},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := s.call(tc.who, "POST", tc.path+"/inspect", tc.body)
			mustStatus(t, w, tc.status)
			if tc.status == http.StatusOK {
				var got inspectT
				decodeBody(t, w, &got)
				if got.Inspection != res.Inspection || got.Next == nil || got.Next.BatchInspectionHive.HiveID != y.ID {
					t.Errorf("answer %s, want %s", w.Body.String(), first.Body.String())
				}
			}
			if tc.status != http.StatusOK && strings.Contains(w.Body.String(), "Geheimnotiz") {
				t.Errorf("the answer shows the inspection: %s", w.Body.String())
			}
		})
	}
	if n := s.count("inspections", "id = ? AND notes = 'Geheimnotiz'", id); n != 1 || s.count("inspections", "hive_id = ?", s.h.ID) != 2 {
		t.Fatal("a repeat changed or added an inspection")
	}
	if n := s.count("actions", "inspection_id = ?", id); n != actions || n != 2 {
		t.Fatalf("%d actions, want %d", n, actions)
	}
	if got := s.frames(s.anna, s.h.ID); len(got) != 1 || got[0] != 12 {
		t.Fatalf("frames after the repeats: %v", got)
	}
	after := s.batch(s.anna, b.ID)
	if h := after.Hives[0]; h.CompletedAt == nil || done == nil || *h.CompletedAt != *done || after.Progress.Completed != 1 {
		t.Fatalf("entry after the repeats: %+v", after)
	}

	// After the last hive the batch is COMPLETED; repeats still answer 200
	// with next null, not 400.
	w := s.call(s.bernd, "POST", path+"/inspect", body(last, y.ID))
	mustStatus(t, w, http.StatusCreated)
	if !strings.Contains(w.Body.String(), `"next":null`) {
		t.Fatalf("inspect of the last hive: %s", w.Body.String())
	}
	for _, x := range []struct{ id, hive string }{{last, y.ID}, {id, s.h.ID}} {
		w := s.call(s.bernd, "POST", path+"/inspect", body(x.id, x.hive))
		mustStatus(t, w, http.StatusOK)
		var got inspectT
		decodeBody(t, w, &got)
		if got.Inspection.ID != x.id || got.Next != nil {
			t.Fatalf("repeat after the end: %s", w.Body.String())
		}
	}
	mustStatus(t, s.call(s.clara, "POST", path+"/inspect", body(last, y.ID)), http.StatusForbidden)
	mustStatus(t, s.call(s.dieter, "POST", path+"/inspect", body(last, y.ID)), http.StatusNotFound)
	if b := s.batch(s.anna, b.ID); b.Status != "COMPLETED" || s.count("inspections", "hive_id = ?", y.ID) != 2 {
		t.Fatalf("batch after the repeats: %+v", b)
	}
}
