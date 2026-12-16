package api

import (
	"bytes"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/vereinos/vereinos/modules/beitraege/internal/store"
	"github.com/vereinos/vereinos/sdk/vosconform/conformtest"
)

// collectable gives the club creditor data and Anna a mandate and an
// open charge of 2026, due long ago: a collection on the earliest day
// takes it, whatever today is.
func (e *env) collectable(admin *http.Cookie) store.Mandate {
	e.t.Helper()
	e.setPrefix(admin)
	e.setCreditor(admin)
	m := e.mandate(admin, mandateBody(ibanDE, anna, anna))
	e.exec(`INSERT INTO charges (id, member, fee_type_id, department_id, period, revision, due_on, base_cents, amount_cents, created_at, retain_until)
		VALUES ('charge-anna-2026', ?, ?, 'dep-1', '2026', 1, '2026-01-31', 12000, 12000, '2026-01-02T00:00:00.000Z', '2035-12-31')`, anna, feeA)
	return m
}

// newCollection previews the earliest collection and creates it,
// confirming a change of the creditor data; it returns the collection.
func (e *env) newCollection(c *http.Cookie) store.Collection {
	e.t.Helper()
	w := e.do(c, "POST", "/api/collections", e.createBody(c, ""))
	mustStatus(e.t, w, http.StatusCreated)
	return decodeBody[store.Collection](e.t, w)
}

// createBody is the body of POST /api/collections for date (the
// earliest day when ""), with the creditor change confirmed.
func (e *env) createBody(c *http.Cookie, date string) map[string]any {
	e.t.Helper()
	pv := e.collectionPreview(c, date)
	body := map[string]any{"collection_date": pv.CollectionDate}
	if pv.CreditorChange != nil {
		body["creditor_confirmed_at"] = pv.CreditorChange.ChangedAt
	}
	return body
}

func (e *env) collectionPreview(c *http.Cookie, date string) store.CollectionPreview {
	e.t.Helper()
	target := "/api/collections/preview"
	if date != "" {
		target += "?date=" + date
	}
	w := e.do(c, "GET", target, nil)
	mustStatus(e.t, w, http.StatusOK)
	return decodeBody[store.CollectionPreview](e.t, w)
}

// auditRows counts the rows of the audit log with action and detail
// ("" for none).
func (e *env) auditRows(action, detail string) int {
	e.t.Helper()
	e.exec(`SELECT 1`)
	var n int
	if err := e.db.QueryRow(`SELECT count(*) FROM audit WHERE action = ? AND coalesce(detail, '') = ?`, action, detail).Scan(&n); err != nil {
		e.t.Fatal(err)
	}
	return n
}

func collectionRoleCases() []roleCase {
	created := func(e *env, admin *http.Cookie) store.Collection {
		e.collectable(admin)
		return e.newCollection(admin)
	}
	return []roleCase{
		{"GET", "/api/collections/preview", func(e *env, admin *http.Cookie) (string, any) {
			e.collectable(admin)
			return "/api/collections/preview", nil
		}, 200},
		{"POST", "/api/collections", func(e *env, admin *http.Cookie) (string, any) {
			e.collectable(admin)
			return "/api/collections", e.createBody(admin, "")
		}, 201},
		{"GET", "/api/collections", func(e *env, admin *http.Cookie) (string, any) { created(e, admin); return "/api/collections", nil }, 200},
		{"GET", "/api/collections/{id}", func(e *env, admin *http.Cookie) (string, any) {
			return "/api/collections/" + created(e, admin).ID, nil
		}, 200},
		{"POST", "/api/collections/{id}/file", func(e *env, admin *http.Cookie) (string, any) {
			return "/api/collections/" + created(e, admin).ID + "/file", map[string]any{"confirm": true}
		}, 200},
		{"POST", "/api/collections/{id}/state", func(e *env, admin *http.Cookie) (string, any) {
			return "/api/collections/" + created(e, admin).ID + "/state", map[string]any{"to": "SUBMITTED"}
		}, 200},
		{"POST", "/api/collections/{id}/state", func(e *env, admin *http.Cookie) (string, any) {
			c := created(e, admin)
			mustStatus(e.t, e.do(admin, "POST", "/api/collections/"+c.ID+"/state", map[string]any{"to": "SUBMITTED"}), http.StatusOK)
			return "/api/collections/" + c.ID + "/state", map[string]any{"to": "REJECTED", "statement_checked": true}
		}, 200},
		// Before its day a collection cannot be booked: 409 after every
		// check of session, origin and right.
		{"POST", "/api/collections/{id}/state", func(e *env, admin *http.Cookie) (string, any) {
			c := created(e, admin)
			mustStatus(e.t, e.do(admin, "POST", "/api/collections/"+c.ID+"/state", map[string]any{"to": "SUBMITTED"}), http.StatusOK)
			return "/api/collections/" + c.ID + "/state", map[string]any{"to": "BOOKED"}
		}, 409},
		// Without a restore marker there is nothing to confirm: 400 after
		// every check of session, origin and right.
		{"POST", "/api/collections/restore-ack", func(*env, *http.Cookie) (string, any) {
			return "/api/collections/restore-ack", map[string]any{"restored_at": "2027-01-01T00:00:00Z"}
		}, 400},
		// An item of a collection not booked cannot be returned: 409
		// after every check of session, origin and right.
		{"POST", "/api/collection-items/{id}/return", func(e *env, admin *http.Cookie) (string, any) {
			return "/api/collection-items/" + created(e, admin).Items[0].ID + "/return", map[string]any{"returned_on": "2000-01-01", "reason": "AM04"}
		}, 409},
	}
}

// collectionEnv runs on Monday 2027-03-01 with IDs counted up, so the
// file is the same at every run. The club has creditor data, the
// mandates of mandateFamily and the charges of 2027 (12000 cents each,
// due 2027-01-31). mark is the restore marker file ("": none).
func collectionEnv(t *testing.T, mark string) (*env, *http.Cookie) {
	t.Helper()
	e, kasse, _ := collectionEnvClock(t, mark)
	return e, kasse
}

// collectionEnvClock is collectionEnv with its clock, for tests that
// move it on.
func collectionEnvClock(t *testing.T, mark string) (*env, *http.Cookie, *time.Time) {
	t.Helper()
	now := time.Date(2027, 3, 1, 10, 0, 0, 0, time.UTC)
	var mu sync.Mutex
	n := 0
	e := newEnv(t, store.Options{Now: func() time.Time { return now }, RestoredAtFile: mark, NewID: func() string {
		mu.Lock()
		defer mu.Unlock()
		n++
		return fmt.Sprintf("00000000-0000-4000-8000-%012d", n)
	}})
	kasse := e.signIn("sub-kasse", allRights...)
	e.setupRun(kasse)
	e.setCreditor(kasse)
	e.mandateFamily(kasse)
	if got := e.run(kasse, "2027"); got != 4 {
		t.Fatalf("charges %d", got)
	}
	return e, kasse, &now
}

// TestCollectionCreditorAPI: after PUT /api/settings/creditor the
// preview shows the change, and creating needs its time.
func TestCollectionCreditorAPI(t *testing.T) {
	e, kasse := collectionEnv(t, "")
	pv := e.collectionPreview(kasse, "")
	if pv.CreditorChange == nil || pv.CreditorChange.IBANMasked != "DE02 •••• 2051" || !pv.CreditorChange.Changed || pv.CreditorChange.ChangedAt == "" ||
		pv.NbOfTxs != 3 || pv.CtrlSumCents != 48000 || pv.EarliestDate != "2027-03-03" || *pv.CreditorIBAN != "DE02 •••• 2051" {
		t.Fatalf("preview %+v", pv)
	}
	for _, body := range []map[string]any{
		{"collection_date": "2027-03-03"},
		{"collection_date": "2027-03-03", "creditor_confirmed_at": "2027-03-01T09:59:59.999Z"},
		{"collection_date": "2027-03-03", "creditor_confirmed_at": nil},
	} {
		wantError(t, e.do(kasse, "POST", "/api/collections", body), http.StatusConflict, "creditor_unconfirmed")
	}
	for _, body := range []any{
		map[string]any{},
		map[string]any{"collection_date": "2027-03-02", "creditor_confirmed_at": pv.CreditorChange.ChangedAt},
		map[string]any{"collection_date": "2027-03-06", "creditor_confirmed_at": pv.CreditorChange.ChangedAt},
		map[string]any{"collection_date": 20270303},
		map[string]any{"collection_date": "2027-03-03", "extra": 1},
		`{"collection_date":"2027-03-03"} {}`,
	} {
		wantError(t, e.do(kasse, "POST", "/api/collections", body), http.StatusBadRequest, "invalid")
	}
	for _, q := range []string{"?date=2027-03-02", "?date=2027-03-07", "?date=2028-03-03", "?date=morgen", "?date=2027-03-03&date=2027-03-04"} {
		wantError(t, e.do(kasse, "GET", "/api/collections/preview"+q, nil), http.StatusBadRequest, "invalid")
	}
	w := e.do(kasse, "POST", "/api/collections", map[string]any{"collection_date": "2027-03-03", "creditor_confirmed_at": pv.CreditorChange.ChangedAt})
	mustStatus(t, w, http.StatusCreated)
	if e.auditRows("CREDITOR_CONFIRMED", "") != 1 || e.auditRows("STATE_CHANGED", "CREATED") != 1 {
		t.Fatal("audit rows missing")
	}
	if pv := e.collectionPreview(kasse, ""); pv.CreditorChange != nil || pv.NbOfTxs != 0 || len(pv.Skipped) != 4 {
		t.Fatalf("after the collection %+v", pv)
	}
}

// TestCollectionCreditorMissing: without creditor data no collection.
func TestCollectionCreditorMissing(t *testing.T) {
	e := newEnv(t)
	kasse := e.signIn("sub-kasse", allRights...)
	pv := e.collectionPreview(kasse, "")
	if pv.CreditorIBAN != nil || pv.CreditorChange != nil || pv.NbOfTxs != 0 {
		t.Fatalf("preview %+v", pv)
	}
	wantError(t, e.do(kasse, "POST", "/api/collections", map[string]any{"collection_date": pv.CollectionDate}), http.StatusConflict, "creditor_missing")
}

// TestCollectionDownload: the file is that of the golden case, with the
// headers of a download; FILE_DOWNLOADED comes first.
func TestCollectionDownload(t *testing.T) {
	e, kasse := collectionEnv(t, "")
	c := e.newCollection(kasse)
	target := "/api/collections/" + c.ID + "/file"
	wantError(t, e.do(kasse, "POST", target, map[string]any{}), http.StatusBadRequest, "invalid")
	wantError(t, e.do(kasse, "POST", target, map[string]any{"confirm": false}), http.StatusBadRequest, "invalid")
	wantError(t, e.do(kasse, "POST", "/api/collections/nope/file", map[string]any{"confirm": true}), http.StatusNotFound, "not_found")
	w := e.do(kasse, "POST", target, map[string]any{"confirm": true})
	mustStatus(t, w, http.StatusOK)
	h := w.Header()
	if h.Get("Content-Type") != "application/xml" || h.Get("Content-Disposition") != `attachment; filename=pain008-2027-03-03-00000000.xml` ||
		h.Get("Cache-Control") != "no-store" || h.Get("X-Content-Type-Options") != "nosniff" {
		t.Fatalf("headers %v", h)
	}
	golden := filepath.Join("testdata", "collection.xml")
	if *update {
		if err := os.WriteFile(golden, w.Body.Bytes(), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(golden)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(w.Body.Bytes(), want) {
		t.Fatalf("file differs from %s (go test -run TestCollectionDownload -update):\n%s", golden, w.Body.String())
	}
	if e.auditRows("FILE_DOWNLOADED", "") != 1 {
		t.Fatal("no FILE_DOWNLOADED")
	}
	// The detail shows the start of the hash of exactly this file.
	got := decodeBody[store.Collection](t, e.do(kasse, "GET", "/api/collections/"+c.ID, nil))
	if got.FileHash != c.FileHash || got.FileHashHint != store.FileHashHint || len(got.Items) != 3 || got.Items[0].IBAN != "••••3000" ||
		got.Items[0].MandateReference != "VFL-1" || got.Items[0].AmountCents != 24000 || got.CreditorIBAN != "••••2051" {
		t.Fatalf("detail %+v", got)
	}

	// The audit log fails: no file.
	e.exec(`CREATE TRIGGER audit_fails BEFORE INSERT ON audit BEGIN SELECT RAISE(ABORT, 'disk full'); END`)
	w = e.do(kasse, "POST", target, map[string]any{"confirm": true})
	if w.Code != http.StatusInternalServerError || strings.Contains(w.Body.String(), "Document") {
		t.Fatalf("without audit: %d %s", w.Code, w.Body.String())
	}
	e.exec(`DROP TRIGGER audit_fails`)

	// A new IBAN at a mandate: the file would differ.
	vfl2 := decodeBody[[]store.Mandate](t, e.do(kasse, "GET", "/api/mandates", nil))[1]
	mustStatus(t, e.do(kasse, "PATCH", "/api/mandates/"+vfl2.ID, map[string]any{"iban": makeIBAN("AT", "1234567890123456")}), http.StatusOK)
	wantError(t, e.do(kasse, "POST", target, map[string]any{"confirm": true}), http.StatusConflict, "file_changed")

	// Submitted: no download any more.
	mustStatus(t, e.do(kasse, "POST", "/api/collections/"+c.ID+"/state", map[string]any{"to": "SUBMITTED"}), http.StatusOK)
	wantError(t, e.do(kasse, "POST", target, map[string]any{"confirm": true}), http.StatusConflict, "invalid_state")
}

// TestCollectionCreditorChangedBeforeDownload: new creditor data after
// creating a collection change the file (409 file_changed), and the next
// collection asks to confirm them again.
func TestCollectionCreditorChangedBeforeDownload(t *testing.T) {
	e, kasse, now := collectionEnvClock(t, "")
	c := e.newCollection(kasse)
	*now = now.Add(time.Minute)
	mustStatus(t, e.do(kasse, "PUT", "/api/settings/creditor", creditorBody(makeCreditorID("DE", "ZZZ", "05555555555"))), http.StatusOK)
	w := e.do(kasse, "POST", "/api/collections/"+c.ID+"/file", map[string]any{"confirm": true})
	wantError(t, w, http.StatusConflict, "file_changed")
	if strings.Contains(w.Body.String(), "Document") || w.Header().Get("Content-Disposition") != "" {
		t.Fatalf("file after the creditor change: %s", w.Body.String())
	}
	if e.auditRows("FILE_DOWNLOADED", "") != 0 {
		t.Fatal("FILE_DOWNLOADED without a file")
	}
	mustStatus(t, e.do(kasse, "POST", "/api/collections/"+c.ID+"/state", map[string]any{"to": "DISCARDED"}), http.StatusOK)
	*now = now.Add(time.Minute)
	pv := e.collectionPreview(kasse, "")
	if pv.CreditorChange == nil || !pv.CreditorChange.Changed {
		t.Fatalf("follow-up preview without the change: %+v", pv.CreditorChange)
	}
	wantError(t, e.do(kasse, "POST", "/api/collections", map[string]any{"collection_date": pv.CollectionDate}), http.StatusConflict, "creditor_unconfirmed")
	mustStatus(t, e.do(kasse, "POST", "/api/collections", e.createBody(kasse, "")), http.StatusCreated)
}

// TestCollectionKeyChanged: another data key gives 409 key_changed and
// no file.
func TestCollectionKeyChanged(t *testing.T) {
	e, kasse := collectionEnv(t, "")
	c := e.newCollection(kasse)
	e.close()
	other := newEnvAt(t, e.path, dataKey(t, 2))
	k := other.signIn("sub-kasse", allRights...)
	w := other.do(k, "POST", "/api/collections/"+c.ID+"/file", map[string]any{"confirm": true})
	wantError(t, w, http.StatusConflict, "key_changed")
	if strings.Contains(w.Body.String(), "Document") || w.Header().Get("Content-Disposition") != "" {
		t.Fatalf("file with the wrong key: %s", w.Body.String())
	}
	wantError(t, other.do(k, "POST", "/api/collections", map[string]any{"collection_date": "2027-03-03"}), http.StatusConflict, "key_changed")
	none := newEnvAt(t, filepath.Join(t.TempDir(), "x.db"), nil)
	k = none.signIn("sub-kasse", allRights...)
	wantError(t, none.do(k, "POST", "/api/collections/"+c.ID+"/file", map[string]any{"confirm": true}), http.StatusServiceUnavailable, "key_unavailable")
}

// TestCollectionStates: CREATED → SUBMITTED and CREATED → DISCARDED,
// each with STATE_CHANGED; the same state again is 200 without a row,
// every other change is invalid_transition; discarded charges are open
// again, charges in a collection cannot be cancelled.
func TestCollectionStates(t *testing.T) {
	e, kasse := collectionEnv(t, "")
	c := e.newCollection(kasse)
	state := func(id, to string) *httptest.ResponseRecorder {
		return e.do(kasse, "POST", "/api/collections/"+id+"/state", map[string]any{"to": to, "statement_checked": true})
	}
	wantError(t, e.do(kasse, "POST", "/api/charges/"+e.current(kasse, anna, "2027").ID+"/cancel", map[string]any{}), http.StatusConflict, "charge_in_collection")
	wantError(t, e.do(kasse, "POST", "/api/charges/"+e.current(kasse, ben, "2027").ID+"/correct", map[string]any{"amount_cents": 1}),
		http.StatusConflict, "charge_in_collection")
	for _, to := range []string{"CREATED", "BOOKED", "REJECTED"} {
		wantError(t, state(c.ID, to), http.StatusConflict, "invalid_transition")
	}
	wantError(t, state(c.ID, "PAID"), http.StatusBadRequest, "invalid")
	wantError(t, e.do(kasse, "POST", "/api/collections/"+c.ID+"/state", map[string]any{}), http.StatusBadRequest, "invalid")
	wantError(t, state("nope", "SUBMITTED"), http.StatusNotFound, "not_found")
	w := state(c.ID, "DISCARDED")
	mustStatus(t, w, http.StatusOK)
	if got := decodeBody[store.Collection](t, w); got.State != "DISCARDED" {
		t.Fatalf("state %s", got.State)
	}
	for _, to := range []string{"SUBMITTED", "BOOKED", "REJECTED", "CREATED"} {
		wantError(t, state(c.ID, to), http.StatusConflict, "invalid_transition")
	}
	mustStatus(t, state(c.ID, "DISCARDED"), http.StatusOK)
	// The charges are open again.
	mustStatus(t, e.do(kasse, "POST", "/api/charges/"+e.current(kasse, anna, "2027").ID+"/cancel", map[string]any{}), http.StatusCreated)
	c2 := e.newCollection(kasse)
	if c2.NbOfTxs != 3 || c2.CtrlSumCents != 36000 {
		t.Fatalf("second %+v", c2)
	}
	mustStatus(t, state(c2.ID, "SUBMITTED"), http.StatusOK)
	for _, to := range []string{"DISCARDED", "CREATED"} {
		wantError(t, state(c2.ID, to), http.StatusConflict, "invalid_transition")
	}
	mustStatus(t, state(c2.ID, "SUBMITTED"), http.StatusOK)
	if e.auditRows("STATE_CHANGED", "CREATED_DISCARDED") != 1 || e.auditRows("STATE_CHANGED", "CREATED_SUBMITTED") != 1 ||
		e.auditRows("STATE_CHANGED", "CREATED") != 2 {
		t.Fatal("STATE_CHANGED rows")
	}
	list := decodeBody[[]store.Collection](t, e.do(kasse, "GET", "/api/collections", nil))
	if len(list) != 2 || list[0].State != "SUBMITTED" || list[1].State != "DISCARDED" || list[0].Items != nil {
		t.Fatalf("list %+v", list)
	}
	wantError(t, e.do(kasse, "GET", "/api/collections/nope", nil), http.StatusNotFound, "not_found")
}

// TestCollectionRestore: the restore marker of the supervisor locks
// creating, downloading and changing states until its time is
// confirmed.
func TestCollectionRestore(t *testing.T) {
	mark := filepath.Join(t.TempDir(), "restored_at")
	write := func(s string) {
		if err := os.WriteFile(mark, []byte(s), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("")
	e, kasse := collectionEnv(t, mark)
	c := e.newCollection(kasse)
	settings := func() store.RestoreStatus {
		return decodeBody[struct {
			Restore store.RestoreStatus `json:"restore"`
		}](t, e.do(kasse, "GET", "/api/settings", nil)).Restore
	}
	check := func(locked bool) {
		t.Helper()
		if st := settings(); st.Locked != locked {
			t.Fatalf("settings %+v, want locked %v", st, locked)
		}
		if pv := e.collectionPreview(kasse, ""); pv.RestoreLocked != locked {
			t.Fatalf("preview locked %v", pv.RestoreLocked)
		}
		for _, r := range []struct {
			target string
			body   any
		}{
			{"/api/collections", map[string]any{"collection_date": "2027-03-04"}},
			{"/api/collections/" + c.ID + "/file", map[string]any{"confirm": true}},
			{"/api/collections/" + c.ID + "/state", map[string]any{"to": "CREATED"}},
		} {
			w := e.do(kasse, "POST", r.target, r.body)
			if locked {
				wantError(t, w, http.StatusConflict, "restore_unconfirmed")
			} else if w.Code == http.StatusConflict && strings.Contains(w.Body.String(), "restore_unconfirmed") {
				t.Fatalf("%s locked", r.target)
			}
		}
	}
	check(false)
	write("2027-02-28T03:00:00Z\n")
	check(true)
	if st := settings(); st.RestoredAt == nil || *st.RestoredAt != "2027-02-28T03:00:00Z" || st.AcknowledgedAt != nil {
		t.Fatalf("settings %+v", st)
	}
	for _, body := range []any{map[string]any{"restored_at": "2027-02-28T03:00:01Z"}, map[string]any{}, map[string]any{"restored_at": "x"}} {
		wantError(t, e.do(kasse, "POST", "/api/collections/restore-ack", body), http.StatusBadRequest, "invalid")
	}
	w := e.do(kasse, "POST", "/api/collections/restore-ack", map[string]any{"restored_at": "2027-02-28T03:00:00Z"})
	mustStatus(t, w, http.StatusOK)
	if st := decodeBody[store.RestoreStatus](t, w); st.Locked || st.AcknowledgedAt == nil {
		t.Fatalf("ack %+v", st)
	}
	if e.auditRows("RESTORE_ACK", "") != 1 {
		t.Fatal("no RESTORE_ACK")
	}
	check(false)
	write("2027-03-01T05:00:00Z")
	check(true)
	write("Müll")
	check(true)
	if st := settings(); st.RestoredAt != nil || !st.Locked {
		t.Fatalf("garbage %+v", st)
	}
}

// TestCollectionLogs: the routes of collections log no IBAN (not even a
// part), no name, reference, pseudonym, amount, ID, hash or file.
func TestCollectionLogs(t *testing.T) {
	mark := filepath.Join(t.TempDir(), "restored_at")
	if err := os.WriteFile(mark, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	e, kasse := collectionEnv(t, mark)
	pv := e.collectionPreview(kasse, "")
	e.collectionPreview(kasse, "2027-03-05")
	wantError(t, e.do(kasse, "GET", "/api/collections/preview?date=kaputt", nil), http.StatusBadRequest, "invalid")
	c := e.newCollection(kasse)
	w := e.do(kasse, "POST", "/api/collections/"+c.ID+"/file", map[string]any{"confirm": true})
	mustStatus(t, w, http.StatusOK)
	file := w.Body.String()
	mustStatus(t, e.do(kasse, "GET", "/api/collections", nil), http.StatusOK)
	mustStatus(t, e.do(kasse, "GET", "/api/collections/"+c.ID, nil), http.StatusOK)
	wantError(t, e.do(kasse, "POST", "/api/collections", e.createBody(kasse, "2027-03-04")), http.StatusBadRequest, "invalid")
	if err := os.WriteFile(mark, []byte("2027-02-28T03:00:00Z"), 0o600); err != nil {
		t.Fatal(err)
	}
	wantError(t, e.do(kasse, "POST", "/api/collections/"+c.ID+"/state", map[string]any{"to": "SUBMITTED"}), http.StatusConflict, "restore_unconfirmed")
	mustStatus(t, e.do(kasse, "POST", "/api/collections/restore-ack", map[string]any{"restored_at": "2027-02-28T03:00:00Z"}), http.StatusOK)
	mustStatus(t, e.do(kasse, "GET", "/api/settings", nil), http.StatusOK)
	e.exec(`CREATE TRIGGER audit_fails BEFORE INSERT ON audit BEGIN SELECT RAISE(ABORT, 'disk full'); END`)
	mustStatus(t, e.do(kasse, "POST", "/api/collections/"+c.ID+"/file", map[string]any{"confirm": true}), http.StatusInternalServerError)
	e.exec(`DROP TRIGGER audit_fails`)
	mustStatus(t, e.do(kasse, "POST", "/api/collections/"+c.ID+"/state", map[string]any{"to": "SUBMITTED"}), http.StatusOK)
	mustStatus(t, e.vosCall("GET", "/vos/export?subject="+ben+"&subject_kind=member"), http.StatusOK)
	mustStatus(t, e.vosCall("GET", "/vos/export?subject=sub-kasse"), http.StatusOK)
	mustStatus(t, e.vosCall("POST", "/vos/erase?subject="+ben+"&subject_kind=member"), http.StatusOK)
	mustStatus(t, e.vosCall("POST", "/vos/erase?subject=sub-kasse"), http.StatusOK)

	logs := e.logs.String()
	if !strings.Contains(logs, `"route":"/api/collections/{id}/file"`) || !strings.Contains(logs, `"transactions":3`) {
		t.Fatalf("expected lines missing:\n%s", logs)
	}
	var hash, msgID string
	e.exec(`SELECT 1`)
	if err := e.db.QueryRow(`SELECT file_sha256, msg_id FROM collections WHERE id = ?`, c.ID).Scan(&hash, &msgID); err != nil {
		t.Fatal(err)
	}
	secrets := []string{hash[:12], hash[12:24], msgID, c.ID, "Hildegard", "Kontoinhaberin", "VFL-", "TSV", "Beispielstadt",
		anna, ben, cleo, dora, "sub-kasse", "48000", "24000", "12000", "480.00", "<?xml", "Mitgliedsbeitrag", "2051", creditorDE}
	for _, iban := range []string{ibanDE, ibanAT, "DE02120300000000202051"} {
		secrets = append(secrets, iban, iban[4:], iban[:12], iban[8:16], iban[len(iban)-4:], iban[len(iban)-8:])
	}
	for _, it := range pv.Items {
		secrets = append(secrets, it.MandateReference)
	}
	for _, line := range strings.Split(file, "\n") {
		if l := strings.TrimSpace(line); len(l) > 20 {
			secrets = append(secrets, l)
		}
	}
	for _, s := range secrets {
		if strings.Contains(logs, s) {
			t.Errorf("log holds %q", s)
		}
	}
}

// TestCollectionConformance: with a collection the endpoints /vos/* stay
// conform; the erased member's collection items stay as receipts.
func TestCollectionConformance(t *testing.T) {
	e, kasse := collectionEnv(t, "")
	e.newCollection(kasse)
	call := func(method, target string) *http.Response {
		return e.vosCall(method, target).Result()
	}
	raw := func(method, target, authorization string) *http.Response {
		r := httptest.NewRequest(method, target, nil)
		if authorization != "" {
			r.Header.Set("Authorization", authorization)
		}
		return e.serve(r).Result()
	}
	conformtest.Run(t, call, conformtest.Options{
		ModuleID: moduleID, Subject: "sub-kasse", UnknownSubject: "never-seen",
		MemberSubject: ben, UnknownMemberSubject: stranger,
		Retained: []string{"audit"},
		RetainedData: map[string][]string{"charges": {"charges"}, "member_holds": {"held_since"}, "audit": {"audit"},
			"collection_items": {"collection_items"}},
		RequireRecordsV2: true, Raw: raw, Issuer: issuer, Kid: e.core.Key().Kid,
	})
}

// TestCollectionExport: the member export lists the shares of the
// member's charges with reference and ••••last4; the account export
// names the collections it created.
func TestCollectionExport(t *testing.T) {
	e, kasse := collectionEnv(t, "")
	c := e.newCollection(kasse)
	ex, _ := e.memberExport(ben)
	if len(ex.CollectionItems) != 1 || ex.CollectionItems[0].MandateReference != "VFL-1" || ex.CollectionItems[0].IBAN != "••••3000" ||
		ex.CollectionItems[0].AmountCents != 12000 || ex.CollectionItems[0].State != "CREATED" {
		t.Fatalf("member export %+v", ex.CollectionItems)
	}
	w := e.vosCall("GET", "/vos/export?subject=sub-kasse")
	mustStatus(t, w, http.StatusOK)
	acc := decodeBody[exportDoc[store.AccountExport]](t, w).Data
	if len(acc.CollectionsWritten) != 1 || acc.CollectionsWritten[0].ID != c.ID || !acc.CollectionsWritten[0].Created {
		t.Fatalf("account export %+v", acc.CollectionsWritten)
	}
	mustStatus(t, e.vosCall("POST", "/vos/erase?subject=sub-kasse"), http.StatusOK)
	var subs int
	e.exec(`SELECT 1`)
	if err := e.db.QueryRow(`SELECT count(*) FROM collections WHERE created_by_sub IS NOT NULL OR state_by_sub IS NOT NULL`).Scan(&subs); err != nil || subs != 0 {
		t.Fatalf("subs %d %v", subs, err)
	}
}

// TestCollectionBooking: BOOKED from the day of collection on, with
// booked_cents in the detail; REJECTED only with statement_checked:
// true. Neither logs personal data, amounts or identifiers.
func TestCollectionBooking(t *testing.T) {
	e, kasse, now := collectionEnvClock(t, "")
	c := e.newCollection(kasse)
	target := "/api/collections/" + c.ID + "/state"
	mustStatus(t, e.do(kasse, "POST", target, map[string]any{"to": "SUBMITTED"}), http.StatusOK)
	wantError(t, e.do(kasse, "POST", target, map[string]any{"to": "BOOKED"}), http.StatusConflict, "not_due")
	*now = time.Date(2027, 3, 3, 7, 0, 0, 0, time.UTC)
	for range 2 {
		w := e.do(kasse, "POST", target, map[string]any{"to": "BOOKED"})
		mustStatus(t, w, http.StatusOK)
		if got := decodeBody[store.Collection](t, w); got.State != "BOOKED" {
			t.Fatalf("state %s", got.State)
		}
	}
	got := decodeBody[store.Collection](t, e.do(kasse, "GET", "/api/collections/"+c.ID, nil))
	if got.BookedCents == nil || *got.BookedCents != 48000 || got.State != "BOOKED" {
		t.Fatalf("detail %+v", got)
	}
	if list := decodeBody[[]store.Collection](t, e.do(kasse, "GET", "/api/collections", nil)); list[0].BookedCents != nil {
		t.Fatalf("list %+v", list)
	}
	if e.auditRows("STATE_CHANGED", "SUBMITTED_BOOKED") != 1 {
		t.Fatal("STATE_CHANGED SUBMITTED_BOOKED")
	}
	wantError(t, e.do(kasse, "POST", target, map[string]any{"to": "REJECTED", "statement_checked": true}), http.StatusConflict, "invalid_transition")
	// The charges are paid: their detail lists the DEBIT.
	detail := decodeBody[store.ChargeDetail](t, e.do(kasse, "GET", "/api/charges/"+e.current(kasse, anna, "2027").ID, nil))
	if len(detail.Payments) != 1 || detail.Payments[0].Method != "DEBIT" || detail.Payments[0].CollectionItemID == nil {
		t.Fatalf("payments %+v", detail.Payments)
	}
	wantError(t, e.do(kasse, "POST", "/api/payments", map[string]any{"charge_id": detail.ID, "amount_cents": 100, "paid_on": "2027-03-03",
		"method": "DEBIT"}), http.StatusBadRequest, "invalid")
	ex, _ := e.memberExport(anna)
	if len(ex.Payments) != 1 || ex.Payments[0].Method != "DEBIT" {
		t.Fatalf("member export %+v", ex.Payments)
	}

	r, rk, _ := collectionEnvClock(t, "")
	rc := r.newCollection(rk)
	rTarget := "/api/collections/" + rc.ID + "/state"
	mustStatus(t, r.do(rk, "POST", rTarget, map[string]any{"to": "SUBMITTED"}), http.StatusOK)
	for _, body := range []map[string]any{{"to": "REJECTED"}, {"to": "REJECTED", "statement_checked": false}, {"to": "REJECTED", "statement_checked": "ja"}} {
		wantError(t, r.do(rk, "POST", rTarget, body), http.StatusBadRequest, "invalid")
	}
	for range 2 {
		mustStatus(t, r.do(rk, "POST", rTarget, map[string]any{"to": "REJECTED", "statement_checked": true}), http.StatusOK)
	}
	if r.auditRows("STATE_CHANGED", "SUBMITTED_REJECTED") != 1 {
		t.Fatal("STATE_CHANGED SUBMITTED_REJECTED")
	}
	if pv := r.collectionPreview(rk, ""); pv.NbOfTxs != 3 || pv.CtrlSumCents != 48000 {
		t.Fatalf("open again %+v", pv)
	}

	logs := e.logs.String() + r.logs.String()
	if !strings.Contains(logs, `"state":"BOOKED"`) || !strings.Contains(logs, `"state":"REJECTED"`) {
		t.Fatalf("expected lines missing:\n%s", logs)
	}
	secrets := []string{c.ID, rc.ID, "Hildegard", "Kontoinhaberin", "VFL-", anna, ben, cleo, dora, "sub-kasse", "48000", "24000", "12000", "480.00",
		creditorDE, "2027-03-03"}
	for _, iban := range []string{ibanDE, ibanAT, "DE02120300000000202051"} {
		secrets = append(secrets, iban, iban[4:], iban[:12], iban[len(iban)-4:])
	}
	for _, it := range c.Items {
		secrets = append(secrets, it.ID, it.MandateReference)
	}
	for _, sec := range secrets {
		if strings.Contains(logs, sec) {
			t.Errorf("log holds %q", sec)
		}
	}
}
