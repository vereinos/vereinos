package conformtest

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"vereinos.org/vereinos/sdk/vosauth"
	"vereinos.org/vereinos/sdk/vosconform"
)

// ImportCall sends body with method and target to the module with a valid
// call token bound to it (vosauthtest.Key.CallTokenBody), or without body
// and claim if it is nil. It gives up when ctx is done and then returns
// nil. Import uses that to cut off calls, so the module should run behind
// a real server (httptest.NewServer): a recorder never cuts anything off.
type ImportCall func(ctx context.Context, method, target string, body []byte) *http.Response

// ImportOptions describe one list of provides.imports for Import.
type ImportOptions struct {
	// Manifest is the module.json of the module, Kind the list to check.
	Manifest []byte
	Kind     string
	// Subject is the pairwise subject of the importing account, Rights what
	// it holds; the right of the list must be among them.
	Subject string
	Rights  []string
	// NewRow returns a valid row, by field key, whose unique fields no
	// earlier row and no entry of the module had. Import asks for a few
	// hundred. Its other fields should differ from row to row, so Import can
	// tell whether an existing entry was changed.
	NewRow func() map[string]string
	// InvalidRow is a row with new unique fields the module must refuse.
	InvalidRow map[string]string
	// Count returns how many entries the list has in the module.
	Count func() int
	// Stored returns everything the module holds for the entry with the
	// unique fields of row, in any form that changes when the entry does.
	Stored func(row map[string]string) string
	// Raw sends the bytes sent with a valid call token bound to the bytes
	// signed, or with a token without vos_body_sha256 if signed is nil.
	Raw func(method, target string, signed, sent []byte) *http.Response
}

const (
	// importBatch is how many rows the calls with an unclear end have.
	importBatch = 20
	// importTries is how often such a call is checked and saved again until
	// the module answers saved.
	importTries = 20
)

// Import puts one list of provides.imports through the contract of
// POST /vos/import/{kind}/check and /save (sdk/pflicht-endpunkte.md):
// a check stores nothing; a save creates exactly the new rows, leaves
// existing entries alone and stores nothing with an invalid row, an old
// state, a missing right or a body the token does not protect; every error
// has its status and code; no answer names the subject or a member. Then
// it leaves saves with an unclear end: it throws an answer away, cuts calls
// off at different times and sends one twice at once. Each time all rows
// or none may be there, and checking and saving again must bring every row
// exactly once.
//
// Import leaves the rows it saved in the module. What it cannot see is
// whether the module gives up and rolls back after 30 seconds.
func Import(t *testing.T, call ImportCall, opts ImportOptions) {
	t.Helper()
	importList(t, call, opts)
}

// importRun is one run of Import.
type importRun struct {
	reporter
	call    ImportCall
	opts    ImportOptions
	module  string
	list    vosconform.ImportList
	columns []string
	// want is how many entries the list must have now.
	want int
	// secrets are the subject and the pseudonyms sent so far.
	secrets map[string]bool
}

type importRow = map[string]string

func importList(t reporter, call ImportCall, opts ImportOptions) {
	t.Helper()
	if opts.NewRow == nil || opts.InvalidRow == nil || opts.Count == nil || opts.Stored == nil || opts.Raw == nil {
		t.Errorf("ImportOptions: NewRow, InvalidRow, Count, Stored and Raw are required")
		return
	}
	module, list, err := vosconform.ParseImportList(opts.Manifest, opts.Kind)
	if err != nil {
		t.Errorf("ImportOptions: %v", err)
		return
	}
	if !slices.Contains(opts.Rights, list.Right) {
		t.Errorf("ImportOptions: Rights lack %q, the right of the list", list.Right)
		return
	}
	r := &importRun{reporter: t, call: call, opts: opts, module: module, list: list, secrets: map[string]bool{opts.Subject: true}}
	for _, f := range list.Fields {
		r.columns = append(r.columns, f.Key)
	}
	r.want = opts.Count()
	if !r.basics() {
		// The rest would only repeat the same failure in many forms.
		return
	}
	r.existing()
	r.refusedRows()
	r.oldState()
	r.rights()
	r.requests()
	r.protection()
	r.unclear()
}

// request builds a request for rows; the first row of a file is its header.
func (r *importRun) request(rows []importRow, state string) vosconform.ImportRequest {
	req := vosconform.ImportRequest{Contract: vosconform.ImportRows, Kind: r.opts.Kind, Rights: r.opts.Rights, Columns: r.columns, State: state}
	for i, row := range rows {
		cells := make([]*string, len(r.columns))
		for j, f := range r.list.Fields {
			if v, ok := row[f.Key]; ok {
				cells[j] = &v
				if f.Type == "member" {
					r.secrets[v] = true
				}
			}
		}
		req.Rows = append(req.Rows, vosconform.ImportRow{Row: i + 2, Cells: cells})
	}
	return req
}

func encode(req vosconform.ImportRequest) []byte {
	b, err := json.Marshal(req)
	if err != nil {
		panic(err)
	}
	return b
}

func (r *importRun) newRows(n int) []importRow {
	rows := make([]importRow, n)
	for i := range rows {
		rows[i] = r.opts.NewRow()
	}
	return rows
}

func importTarget(kind, step, query string) string {
	return "/vos/import/" + url.PathEscape(kind) + "/" + step + query
}

func (r *importRun) target(step string) string {
	return importTarget(r.opts.Kind, step, "?subject="+url.QueryEscape(r.opts.Subject))
}

// answer reads the answer of a call and holds it against the secrets.
func (r *importRun) answer(what string, resp *http.Response) (answer, bool) {
	r.Helper()
	a, ok := read(r, resp, what)
	for s := range r.secrets {
		// A shorter value could be part of any word.
		if len(s) >= 6 && strings.Contains(a.body, s) {
			r.Errorf("%s: the answer names the subject or the pseudonym of a member", what)
			break
		}
	}
	return a, ok
}

// stored wants exactly r.want entries.
func (r *importRun) stored(what string) bool {
	r.Helper()
	got := r.opts.Count()
	if got == r.want {
		return true
	}
	r.Errorf("%s: the list has %d entries, want %d", what, got, r.want)
	r.want = got
	return false
}

func (r *importRun) check(what string, rows []importRow) (*vosconform.ImportCheckAnswer, bool) {
	r.Helper()
	req := r.request(rows, "")
	a, ok := r.answer(what, r.call(context.Background(), http.MethodPost, r.target("check"), encode(req)))
	if !ok || !jsonAnswer(r, a, what, http.StatusOK, "") {
		return nil, false
	}
	res, err := vosconform.ValidateImportCheck([]byte(a.body), r.module, &req)
	if err != nil {
		r.Errorf("%s: %v", what, err)
		return nil, false
	}
	return res, true
}

// clean is check for rows that must have no error; it returns the state.
func (r *importRun) clean(what string, rows []importRow) (string, bool) {
	r.Helper()
	res, ok := r.check(what, rows)
	if !ok {
		return "", false
	}
	if res.Failed != 0 {
		r.Errorf("%s: %d rows failed, want 0", what, res.Failed)
		return "", false
	}
	return *res.State, true
}

func (r *importRun) save(what string, rows []importRow, state string) (*vosconform.ImportSaveAnswer, bool) {
	r.Helper()
	req := r.request(rows, state)
	a, ok := r.answer(what, r.call(context.Background(), http.MethodPost, r.target("save"), encode(req)))
	if !ok || !jsonAnswer(r, a, what, http.StatusOK, "") {
		return nil, false
	}
	res, err := vosconform.ValidateImportSave([]byte(a.body), r.module, &req)
	if err != nil {
		r.Errorf("%s: %v", what, err)
		return nil, false
	}
	return res, true
}

// wantSaved wants a save of rows with created new ones.
func (r *importRun) wantSaved(what string, rows []importRow, state string, created int) bool {
	r.Helper()
	res, ok := r.save(what, rows, state)
	if ok {
		r.want += created
		if res.Status != vosconform.ImportSaved || res.Created != created {
			r.Errorf("%s: status %q with %d created, want saved with %d", what, res.Status, res.Created, created)
			ok = false
		}
	}
	return r.stored(what) && ok
}

// wantChanged wants a save that stores nothing.
func (r *importRun) wantChanged(what string, rows []importRow, state string) {
	r.Helper()
	if res, ok := r.save(what, rows, state); ok && res.Status != vosconform.ImportChanged {
		r.Errorf("%s: status %q, want changed", what, res.Status)
	}
	r.stored(what)
}

// basics: a check stores nothing, a save creates the rows, and once more
// they exist.
func (r *importRun) basics() bool {
	r.Helper()
	rows := r.newRows(3)
	res, ok := r.check("check of new rows", rows)
	if !ok || !r.stored("check of new rows") {
		return false
	}
	if res.New != 3 {
		r.Errorf("check of new rows: new %d, existing %d, failed %d, want 3 new", res.New, len(res.Existing), res.Failed)
		return false
	}
	return r.wantSaved("save of new rows", rows, *res.State, 3)
}

// existing: an entry with the same unique fields stays as it is, whatever
// the other cells say.
func (r *importRun) existing() {
	r.Helper()
	old := r.opts.NewRow()
	state, ok := r.clean("check of one row", []importRow{old})
	if !ok || !r.wantSaved("save of one row", []importRow{old}, state, 1) {
		return
	}
	before := r.opts.Stored(old)
	if before == "" {
		r.Errorf("ImportOptions: Stored returns nothing for a saved row")
	}
	other := maps.Clone(old)
	for k, v := range r.opts.NewRow() {
		if !slices.Contains(r.list.Unique, k) {
			other[k] = v
		}
	}
	if maps.Equal(old, other) && len(r.list.Fields) > len(r.list.Unique) {
		r.Errorf("ImportOptions: NewRow returns the same values besides the unique fields every time; Import cannot see whether an existing entry is changed")
	}
	const what = "check of an existing and a new row"
	rows := []importRow{other, r.opts.NewRow()}
	res, ok := r.check(what, rows)
	if !ok {
		return
	}
	if res.New != 1 || !slices.Equal(res.Existing, []int{2}) {
		r.Errorf("%s: new %d, existing rows %v, failed %d, want 1 new and row 2 existing, whatever its other cells", what, res.New, res.Existing, res.Failed)
		return
	}
	r.wantSaved("save of an existing and a new row", rows, *res.State, 1)
	if r.opts.Stored(old) != before {
		r.Errorf("save of an existing and a new row: the existing entry was changed")
	}
}

// refusedRows: an invalid row and a unique value used twice are errors of
// their row, and a save with such a row stores nothing.
func (r *importRun) refusedRows() {
	r.Helper()
	good := r.opts.NewRow()
	state, ok := r.clean("check of one row", []importRow{good})
	if !ok {
		return
	}
	for _, c := range []struct {
		what string
		bad  importRow
	}{
		{"with an invalid row", r.opts.InvalidRow},
		{"with the unique fields twice", good},
	} {
		rows := []importRow{good, c.bad}
		res, ok := r.check("check "+c.what, rows)
		if !ok {
			continue
		}
		if res.New != 1 || res.Failed != 1 || res.Errors[0].Row != 3 {
			r.Errorf("check %s: new %d, failed %d, want 1 new and an error in the later row", c.what, res.New, res.Failed)
		}
		r.stored("check " + c.what)
		r.wantChanged("save "+c.what+" and the state of the valid row", rows, state)
	}
}

// oldState: a state counts only for the rows and the entries it was
// answered for.
func (r *importRun) oldState() {
	r.Helper()
	rows := r.newRows(2)
	old, ok := r.clean("check of two rows", rows)
	if !ok {
		return
	}
	r.wantChanged("save of other rows than checked", r.newRows(2), old)
	r.wantChanged("save of fewer rows than checked", rows[:1], old)
	first, ok := r.clean("check of the first row", rows[:1])
	if !ok || !r.wantSaved("save of the first row", rows[:1], first, 1) {
		return
	}
	r.wantChanged("save with the state from before another save", rows, old)
	r.wantChanged("save with a state that never was", rows, strings.Repeat("A", 22))
}

// refusal wants an error answer and nothing stored.
func (r *importRun) refusal(what string, resp *http.Response, status int, code string) {
	r.Helper()
	if a, ok := r.answer(what, resp); ok && jsonAnswer(r, a, what, status, vosconform.Error) {
		var e struct {
			Error string `json:"error"`
		}
		if err := json.Unmarshal([]byte(a.body), &e); err != nil || e.Error != code {
			r.Errorf("%s: error %q, want %q", what, e.Error, code)
		}
		if status == http.StatusMethodNotAllowed && !strings.Contains(strings.Join(a.header.Values("Allow"), ","), http.MethodPost) {
			r.Errorf("%s: Allow %q, want POST in it", what, a.header.Values("Allow"))
		}
	}
	r.stored(what)
}

// rights: without the right of the list both calls are 403, although the
// account may have held it at the check.
func (r *importRun) rights() {
	r.Helper()
	rows := r.newRows(1)
	state, ok := r.clean("check of one row", rows)
	if !ok {
		return
	}
	for step, state := range map[string]string{"check": "", "save": state} {
		req := r.request(rows, state)
		req.Rights = slices.DeleteFunc(slices.Clone(req.Rights), func(right string) bool { return right == r.list.Right })
		if req.Rights == nil {
			req.Rights = []string{}
		}
		r.refusal(step+" without the right of the list", r.call(context.Background(), http.MethodPost, r.target(step), encode(req)), http.StatusForbidden, "forbidden")
	}
}

// requests: requests that do not keep the contract.
func (r *importRun) requests() {
	r.Helper()
	rows := r.newRows(2)
	state, ok := r.clean("check of two rows", rows)
	if !ok {
		return
	}
	const unknown = "conformtest_unknown"
	for step, state := range map[string]string{"check": "", "save": state} {
		valid := func(change func(*vosconform.ImportRequest)) []byte {
			req := r.request(rows, state)
			req.Columns = slices.Clone(req.Columns)
			change(&req)
			return encode(req)
		}
		same := func(*vosconform.ImportRequest) {}
		subject := url.QueryEscape(r.opts.Subject)
		for _, c := range []struct {
			what, method, target string
			body                 []byte
			status               int
			code                 string
		}{
			{"of an unknown list", http.MethodPost, importTarget(unknown, step, "?subject="+subject), valid(func(q *vosconform.ImportRequest) { q.Kind = unknown }), http.StatusNotFound, "not_found"},
			{"with GET", http.MethodGet, r.target(step), nil, http.StatusMethodNotAllowed, "method_not_allowed"},
			{"without subject", http.MethodPost, importTarget(r.opts.Kind, step, ""), valid(same), http.StatusBadRequest, "subject_required"},
			{"with an empty subject", http.MethodPost, importTarget(r.opts.Kind, step, "?subject="), valid(same), http.StatusBadRequest, "subject_required"},
			{"with two subjects", http.MethodPost, importTarget(r.opts.Kind, step, "?subject="+subject+"&subject="+subject), valid(same), http.StatusBadRequest, "subject_required"},
			{"with 300 characters of subject", http.MethodPost, importTarget(r.opts.Kind, step, "?subject="+overlong), valid(same), http.StatusBadRequest, "subject_required"},
			{"without content", http.MethodPost, r.target(step), []byte{}, http.StatusBadRequest, "invalid"},
			{"with content that is no JSON", http.MethodPost, r.target(step), []byte("{"), http.StatusBadRequest, "invalid"},
			{"with another contract", http.MethodPost, r.target(step), valid(func(q *vosconform.ImportRequest) { q.Contract = "vos-import-rows.v0" }), http.StatusBadRequest, "invalid"},
			{"with another list in the content", http.MethodPost, r.target(step), valid(func(q *vosconform.ImportRequest) { q.Kind = unknown }), http.StatusBadRequest, "invalid"},
			{"with an unknown column", http.MethodPost, r.target(step), valid(func(q *vosconform.ImportRequest) { addColumn(q, unknown) }), http.StatusBadRequest, "invalid"},
			{"with a column twice", http.MethodPost, r.target(step), valid(func(q *vosconform.ImportRequest) { addColumn(q, q.Columns[0]) }), http.StatusBadRequest, "invalid"},
			{"without a required column", http.MethodPost, r.target(step), valid(func(q *vosconform.ImportRequest) { q.Columns[slices.Index(q.Columns, r.list.Unique[0])] = unknown }), http.StatusBadRequest, "invalid"},
			{"with a row number twice", http.MethodPost, r.target(step), valid(func(q *vosconform.ImportRequest) { q.Rows[1].Row = q.Rows[0].Row }), http.StatusBadRequest, "invalid"},
			{"with a cell missing", http.MethodPost, r.target(step), valid(func(q *vosconform.ImportRequest) { q.Rows[1].Cells = q.Rows[1].Cells[1:] }), http.StatusBadRequest, "invalid"},
			{"with the state of the other call", http.MethodPost, r.target(step), valid(func(q *vosconform.ImportRequest) {
				if q.State == "" {
					q.State = strings.Repeat("A", 22)
				} else {
					q.State = ""
				}
			}), http.StatusBadRequest, "invalid"},
		} {
			r.refusal(step+" "+c.what, r.call(context.Background(), c.method, c.target, c.body), c.status, c.code)
		}
	}
	// A required column that is just not there, not replaced by another.
	if len(r.columns) > 1 {
		req := r.request(rows, "")
		i := slices.Index(req.Columns, r.list.Unique[0])
		req.Columns = slices.Delete(slices.Clone(req.Columns), i, i+1)
		for j := range req.Rows {
			req.Rows[j].Cells = slices.Delete(req.Rows[j].Cells, i, i+1)
		}
		r.refusal("check with one required column less", r.call(context.Background(), http.MethodPost, r.target("check"), encode(req)), http.StatusBadRequest, "invalid")
	}
}

func addColumn(q *vosconform.ImportRequest, key string) {
	q.Columns = append(q.Columns, key)
	for i := range q.Rows {
		q.Rows[i].Cells = append(q.Rows[i].Cells, nil)
	}
}

// protection: a body the token does not bind never counts. Without the
// claim the module sees no body, which is 400; one that checks the claim
// itself may answer 401.
func (r *importRun) protection() {
	r.Helper()
	rows := r.newRows(2)
	state, ok := r.clean("check of two rows", rows)
	if !ok {
		return
	}
	for step, state := range map[string]string{"check": "", "save": state} {
		body := encode(r.request(rows, state))
		what := step + " without vos_body_sha256"
		if a, ok := r.answer(what, r.opts.Raw(http.MethodPost, r.target(step), nil, body)); ok && a.status != http.StatusBadRequest && a.status != http.StatusUnauthorized {
			r.Errorf("%s: status %d, want 400 or 401", what, a.status)
		}
		r.stored(what)
		for _, c := range []struct {
			what   string
			signed []byte
		}{
			{"of another content", encode(r.request(rows[:1], state))},
			{"of no content", []byte{}},
			{"of a content one byte longer", append(slices.Clone(body), ' ')},
		} {
			what := step + " with the vos_body_sha256 " + c.what
			if a, ok := r.answer(what, r.opts.Raw(http.MethodPost, r.target(step), c.signed, body)); ok &&
				(a.status != http.StatusUnauthorized || a.header.Get("WWW-Authenticate") != "Bearer" || a.body != vosauth.RejectBody) {
				r.Errorf("%s: status %d, want 401 with the one refusal", what, a.status)
			}
			r.stored(what)
		}
	}
}

// unclear: saves whose end the core does not learn.
func (r *importRun) unclear() {
	r.Helper()
	post := func(ctx context.Context, body []byte) *http.Response {
		return r.call(ctx, http.MethodPost, r.target("save"), body)
	}
	// How long a save takes, so the calls below end in its midst.
	rows := r.newRows(importBatch)
	state, ok := r.clean("check of many rows", rows)
	if !ok {
		return
	}
	start := time.Now()
	if !r.wantSaved("save of many rows", rows, state, len(rows)) {
		return
	}
	took := time.Since(start)

	r.leave("save whose answer is lost", func(body []byte) {
		if resp := post(context.Background(), body); resp != nil {
			resp.Body.Close()
		}
	})
	for i := range 9 {
		after := took * time.Duration(i) / 8
		r.leave(fmt.Sprintf("save cut off after %d/8 of its time", i), func(body []byte) {
			ctx, cancel := context.WithTimeout(context.Background(), after)
			defer cancel()
			if resp := post(ctx, body); resp != nil {
				resp.Body.Close()
			}
		})
	}
	for range 3 {
		r.leave("save sent twice at once", func(body []byte) {
			var wg sync.WaitGroup
			for range 2 {
				wg.Go(func() {
					if resp := post(context.Background(), body); resp != nil {
						_, _ = io.Copy(io.Discard, resp.Body)
						resp.Body.Close()
					}
				})
			}
			wg.Wait()
		})
	}
	// A call cut off above must not store its rows later on.
	time.Sleep(took)
	r.stored("after all saves with an unclear end")
}

// leave checks new rows, runs send with the body of their save, wants all
// or none of them stored, and checks and saves them again until the module
// says saved: then each must be there once.
func (r *importRun) leave(what string, send func(body []byte)) {
	r.Helper()
	rows := r.newRows(importBatch)
	state, ok := r.clean(what+": check before", rows)
	if !ok {
		return
	}
	send(encode(r.request(rows, state)))
	for range importTries {
		if got := r.opts.Count(); got != r.want && got != r.want+len(rows) {
			r.Errorf("%s: %d of %d rows are stored, want all or none", what, got-r.want, len(rows))
			r.want = got
			return
		}
		res, ok := r.check(what+": check again", rows)
		if !ok {
			return
		}
		if res.Failed != 0 || (res.New != 0 && len(res.Existing) != 0) {
			r.Errorf("%s: the check afterwards says new %d, existing %d, failed %d, want all new or all existing", what, res.New, len(res.Existing), res.Failed)
			return
		}
		saved, ok := r.save(what+": save again", rows, *res.State)
		if !ok {
			return
		}
		if saved.Status == vosconform.ImportSaved {
			r.want += len(rows)
			r.stored(what + ": after checking and saving again")
			return
		}
		// The first call was still at work; its end changed the state.
		time.Sleep(20 * time.Millisecond)
	}
	r.Errorf("%s: %d times checked and saved again, the module always says changed", what, importTries)
}
