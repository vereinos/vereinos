// Package conformtest puts a module through every check of the contract
// of its endpoints /vos/export, /vos/erase and /vos/records in a Go test
// (sdk/pflicht-endpunkte.md), and of the optional ones in ClubExport,
// MCPTool, Setup and Ledger. It is apart from vosconform, so the core,
// which validates answers with vosconform, does not link package testing.
package conformtest

import (
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"maps"
	"mime"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/vereinos/vereinos/sdk/vosauth"
	// vosauthtest links package testing and test keys; that is fine here
	// because only tests import conformtest, which guard_test.go in
	// vosauthtest holds for every program that ships.
	"github.com/vereinos/vereinos/sdk/vosauth/vosauthtest"
	"github.com/vereinos/vereinos/sdk/vosconform"
)

// Call sends method and target (path with query, such as
// "/vos/export?subject=a") to the module with a valid call token for
// exactly that, and returns the answer. Run closes its body.
type Call func(method, target string) *http.Response

// Options describe the test data of the module for Run.
type Options struct {
	// ModuleID is the id of the manifest.
	ModuleID string
	// Subject has data in the module. Run erases it.
	Subject string
	// UnknownSubject has no data in the module.
	UnknownSubject string
	// MemberSubject, for a module that knows members without an account
	// (core.memberships.read or core.register.read), is the pseudonym of a
	// member with data in the module. Run then checks export, files, erase
	// and errors also with subject_kind=member, and erases it.
	MemberSubject string
	// UnknownMemberSubject is the pseudonym of a member without data; it
	// is required with MemberSubject.
	UnknownMemberSubject string
	// Retained is the answer /vos/erase must give for Subject: the record
	// ids whose data stays. Nil means none.
	Retained []string
	// RetainedData names, per record id, the keys of data in the export
	// that may still hold data after the erasure while /vos/erase names
	// that id in retained.
	RetainedData map[string][]string
	// RequireRecordsV2 refuses /vos/records in vos-records.v1. Without it
	// the answer must keep the contract it names, v1 or v2.
	RequireRecordsV2 bool
	// Raw, if set, sends method and target with exactly authorization as
	// Authorization header, none if it is empty. Run then first checks
	// that the module refuses calls without a token and with a forged one
	// before touching data.
	Raw func(method, target, authorization string) *http.Response
	// Issuer and Kid are those of the core in the test. The forged token
	// of the Raw check carries them, so that only its signature is wrong;
	// empty, it carries values of its own and may be refused earlier.
	Issuer, Kid string
	// Now is the clock of the module in the test, time.Now if nil. The
	// forged token is issued at it, so that a module with a clock of its
	// own does not refuse it for its time instead of its signature.
	Now func() time.Time
}

// overlong is longer than the 256 characters a subject may have.
var overlong = strings.Repeat("a", 300)

// Run puts the module through the checks of the contract
// (sdk/pflicht-endpunkte.md, "Formen der Antworten"): with opts.Raw the
// refusal of calls without a valid call token, then forms of records,
// export and erase, the same form for an unknown subject, errors for a
// wrong subject, method or path, an idempotent erasure that leaves only
// the retained data, and the files of the export. With
// opts.MemberSubject it does the same for members (checkMember). It
// erases opts.Subject and opts.MemberSubject on the way.
func Run(t *testing.T, call Call, opts Options) {
	t.Helper()
	if opts.Raw != nil {
		checkRefusals(t, opts, forger(t, opts))
		if ex := checkExport(t, call, opts, opts.Subject); len(ex.data) == 0 || isEmpty(ex.data) {
			t.Errorf("export after the refused calls: data is empty, a POST /vos/erase without a valid token erased it")
		}
	}
	ids := checkRecords(t, call, opts)
	known := checkExport(t, call, opts, opts.Subject)
	if len(known.data) == 0 || isEmpty(known.data) {
		t.Errorf("export of the subject with data: data is empty")
	}
	unknown := checkExport(t, call, opts, opts.UnknownSubject)
	if !isEmpty(unknown.data) || len(unknown.files) > 0 {
		t.Errorf("export of an unknown subject holds data")
	}
	if !slices.Equal(sortedKeys(known.envelope), sortedKeys(unknown.envelope)) || !slices.Equal(sortedKeys(known.data), sortedKeys(unknown.data)) {
		t.Errorf("export of an unknown subject has another form: envelope %v data %v, want envelope %v data %v",
			sortedKeys(unknown.envelope), sortedKeys(unknown.data), sortedKeys(known.envelope), sortedKeys(known.data))
	}
	checkFiles(t, call, opts, known.files)
	checkErrors(t, call, opts)

	first := checkErase(t, call, opts, opts.Subject)
	second := checkErase(t, call, opts, opts.Subject)
	if first.body != second.body {
		t.Errorf("second POST /vos/erase answers differently:\n%s\n%s", first.body, second.body)
	}
	want := slices.Sorted(slices.Values(opts.Retained))
	if want == nil {
		want = []string{}
	}
	if got := slices.Sorted(slices.Values(first.retained)); !slices.Equal(got, want) {
		t.Errorf("POST /vos/erase: retained = %v, want %v", got, want)
	}
	for _, id := range first.retained {
		if !slices.Contains(ids, id) {
			t.Errorf("POST /vos/erase: retained %q is not a record of /vos/records", id)
		}
	}
	after := checkExport(t, call, opts, opts.Subject)
	allowed := map[string]bool{}
	for _, id := range first.retained {
		for _, k := range opts.RetainedData[id] {
			allowed[k] = true
		}
	}
	for _, k := range sortedKeys(after.data) {
		if !isEmpty(after.data[k]) && !allowed[k] {
			t.Errorf("export after erase: data.%s still holds data", k)
		}
	}
	if len(after.files) > 0 && len(first.retained) == 0 {
		t.Errorf("export after erase still lists %d files", len(after.files))
	}
	if e := checkErase(t, call, opts, opts.UnknownSubject); len(e.retained) != 0 {
		t.Errorf("POST /vos/erase of an unknown subject: retained = %v, want []", e.retained)
	}
	if opts.MemberSubject != "" || opts.UnknownMemberSubject != "" {
		checkMember(t, call, opts)
	}
}

type answer struct {
	status int
	header http.Header
	body   string
}

func do(t *testing.T, call Call, method, target string) answer {
	t.Helper()
	resp := call(method, target)
	if resp == nil {
		t.Fatalf("%s %s: no answer", method, target)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("%s %s: %v", method, target, err)
	}
	return answer{status: resp.StatusCode, header: resp.Header, body: string(body)}
}

// reporter is the part of *testing.T the checks of an answer use, so a
// test can watch them fail.
type reporter interface {
	Helper()
	Errorf(format string, args ...any)
}

// jsonAnswer checks status, the headers of the contract and the schema;
// an empty contract skips the schema.
func jsonAnswer(t reporter, a answer, what string, status int, contract string) bool {
	t.Helper()
	ok := true
	if a.status != status {
		t.Errorf("%s: status %d, want %d", what, a.status, status)
		ok = false
	}
	if mt, _, err := mime.ParseMediaType(a.header.Get("Content-Type")); err != nil || mt != "application/json" {
		t.Errorf("%s: Content-Type %q, want application/json", what, a.header.Get("Content-Type"))
		ok = false
	}
	for k, v := range map[string]string{"Cache-Control": "no-store", "X-Content-Type-Options": "nosniff"} {
		if got := a.header.Values(k); len(got) != 1 || got[0] != v {
			t.Errorf("%s: %s = %q, want %q", what, k, got, v)
			ok = false
		}
	}
	if contract == "" {
		return ok
	}
	if err := vosconform.Validate(contract, []byte(a.body)); err != nil {
		t.Errorf("%s: %v", what, err)
		ok = false
	}
	return ok
}

func checkRecords(t *testing.T, call Call, opts Options) []string {
	t.Helper()
	return recordIDs(t, do(t, call, http.MethodGet, "/vos/records"), opts)
}

// recordIDs checks an answer of /vos/records against the contract it
// names and returns its record ids.
func recordIDs(t reporter, a answer, opts Options) []string {
	t.Helper()
	const what = "GET /vos/records"
	contract, err := vosconform.RecordsContract([]byte(a.body))
	switch {
	case err != nil:
		t.Errorf("%s: %v", what, err)
		jsonAnswer(t, a, what, http.StatusOK, "")
		return nil
	case opts.RequireRecordsV2 && contract != vosconform.RecordsV2:
		t.Errorf("%s: contract %s, want %s", what, contract, vosconform.RecordsV2)
	}
	if !jsonAnswer(t, a, what, http.StatusOK, contract) {
		return nil
	}
	var doc struct {
		Module  string `json:"module"`
		Records []struct {
			ID string `json:"id"`
		} `json:"records"`
	}
	_ = json.Unmarshal([]byte(a.body), &doc)
	if doc.Module != opts.ModuleID {
		t.Errorf("%s: module %q, want %q", what, doc.Module, opts.ModuleID)
	}
	var ids []string
	for _, r := range doc.Records {
		ids = append(ids, r.ID)
	}
	return ids
}

type export struct {
	envelope map[string]any
	data     map[string]any
	files    []exportFile
}

type exportFile struct {
	ID     string `json:"id"`
	Size   int64  `json:"size"`
	SHA256 string `json:"sha256"`
}

func exportTarget(subject string) string {
	return "/vos/export?subject=" + url.QueryEscape(subject)
}

func checkExport(t *testing.T, call Call, opts Options, subject string) export {
	t.Helper()
	a := do(t, call, http.MethodGet, exportTarget(subject))
	var ex export
	if !jsonAnswer(t, a, "GET /vos/export", http.StatusOK, vosconform.Export) {
		return ex
	}
	var doc struct {
		Module      string         `json:"module"`
		SubjectKind string         `json:"subject_kind"`
		Data        map[string]any `json:"data"`
		Files       []exportFile   `json:"files"`
	}
	_ = json.Unmarshal([]byte(a.body), &ex.envelope)
	_ = json.Unmarshal([]byte(a.body), &doc)
	if doc.Module != opts.ModuleID {
		t.Errorf("GET /vos/export: module %q, want %q", doc.Module, opts.ModuleID)
	}
	if doc.SubjectKind == memberKind {
		t.Errorf("GET /vos/export of an account: subject_kind %q", doc.SubjectKind)
	}
	ex.data, ex.files = doc.Data, doc.Files
	return ex
}

// checkFiles fetches every file of the export and checks it against its
// size and hash; the same id for the unknown subject must be 404.
func checkFiles(t *testing.T, call Call, opts Options, files []exportFile) {
	t.Helper()
	target := func(id, subject string) string {
		return "/vos/export/files/" + url.PathEscape(id) + "?subject=" + url.QueryEscape(subject)
	}
	for _, f := range files {
		a := do(t, call, http.MethodGet, target(f.ID, opts.Subject))
		sum := sha256.Sum256([]byte(a.body))
		if a.status != http.StatusOK || int64(len(a.body)) != f.Size || hex.EncodeToString(sum[:]) != f.SHA256 {
			t.Errorf("GET /vos/export/files/%s: status %d, %d bytes, want 200 with size and sha256 of the export", f.ID, a.status, len(a.body))
		}
		if a.header.Get("Cache-Control") != "no-store" {
			t.Errorf("GET /vos/export/files/%s: Cache-Control %q, want no-store", f.ID, a.header.Get("Cache-Control"))
		}
		a = do(t, call, http.MethodGet, target(f.ID, opts.UnknownSubject))
		if jsonAnswer(t, a, "file of the export for another subject", http.StatusNotFound, vosconform.Error) {
			wantCode(t, a, "file of the export for another subject", "not_found")
		}
	}
}

func wantCode(t *testing.T, a answer, what, code string) {
	t.Helper()
	var e struct {
		Error string `json:"error"`
	}
	if err := json.Unmarshal([]byte(a.body), &e); err != nil || e.Error != code {
		t.Errorf("%s: error %q, want %q", what, e.Error, code)
	}
}

func checkErrors(t *testing.T, call Call, opts Options) {
	t.Helper()
	unknown := url.QueryEscape(opts.UnknownSubject)
	cases := []struct {
		what, method, target string
		status               int
		code, allow          string
	}{
		{"export without subject", http.MethodGet, "/vos/export", http.StatusBadRequest, "subject_required", ""},
		{"export with an empty subject", http.MethodGet, "/vos/export?subject=", http.StatusBadRequest, "subject_required", ""},
		{"export with two subjects", http.MethodGet, "/vos/export?subject=" + unknown + "&subject=" + unknown, http.StatusBadRequest, "subject_required", ""},
		{"export with 300 characters of subject", http.MethodGet, "/vos/export?subject=" + overlong, http.StatusBadRequest, "subject_required", ""},
		{"erase without subject", http.MethodPost, "/vos/erase", http.StatusBadRequest, "subject_required", ""},
		{"erase with two subjects", http.MethodPost, "/vos/erase?subject=" + unknown + "&subject=" + unknown, http.StatusBadRequest, "subject_required", ""},
		{"erase with 300 characters of subject", http.MethodPost, "/vos/erase?subject=" + overlong, http.StatusBadRequest, "subject_required", ""},
		{"GET /vos/erase", http.MethodGet, "/vos/erase?subject=" + unknown, http.StatusMethodNotAllowed, "method_not_allowed", http.MethodPost},
		{"POST /vos/export", http.MethodPost, "/vos/export?subject=" + unknown, http.StatusMethodNotAllowed, "method_not_allowed", http.MethodGet},
		{"POST /vos/records", http.MethodPost, "/vos/records", http.StatusMethodNotAllowed, "method_not_allowed", http.MethodGet},
		{"unknown path", http.MethodGet, "/vos/unbekannt", http.StatusNotFound, "not_found", ""},
	}
	for _, c := range cases {
		a := do(t, call, c.method, c.target)
		if !jsonAnswer(t, a, c.what, c.status, vosconform.Error) {
			continue
		}
		wantCode(t, a, c.what, c.code)
		if c.allow == "" {
			continue
		}
		var allowed []string
		for _, v := range a.header.Values("Allow") {
			for m := range strings.SplitSeq(v, ",") {
				allowed = append(allowed, strings.TrimSpace(m))
			}
		}
		if !slices.Contains(allowed, c.allow) {
			t.Errorf("%s: Allow %q, want %s in it", c.what, a.header.Values("Allow"), c.allow)
		}
	}
}

// forger returns call tokens for method and target that are well formed
// and carry opts.Issuer and opts.Kid, issued at opts.Now, but are signed
// by a key of their own.
func forger(t *testing.T, opts Options) func(method, target string) string {
	key := vosauthtest.NewKey(t, cmp.Or(opts.Kid, "conformtest-forged"))
	issuer := cmp.Or(opts.Issuer, "https://conformtest.invalid")
	now := opts.Now
	if now == nil {
		now = time.Now
	}
	return func(method, target string) string {
		return key.CallToken(t, issuer, opts.ModuleID, method, target, now())
	}
}

// checkRefusals sends each call of the contract without a token and with
// a forged one (opts.Raw) and wants the one refusal of vosauth.Reject.
func checkRefusals(t reporter, opts Options, forge func(method, target string) string) {
	t.Helper()
	subject := url.QueryEscape(opts.Subject)
	for _, c := range []struct{ method, target string }{
		{http.MethodGet, "/vos/health"},
		{http.MethodGet, "/vos/records"},
		{http.MethodGet, "/vos/export?subject=" + subject},
		{http.MethodPost, "/vos/erase?subject=" + subject},
	} {
		forged := forge(c.method, c.target)
		for _, a := range []struct{ what, authorization string }{
			{"without a token", ""},
			{"with a forged token", "Bearer " + forged},
		} {
			what := c.method + " " + c.target + " " + a.what
			resp := opts.Raw(c.method, c.target, a.authorization)
			if resp == nil {
				t.Errorf("%s: no answer", what)
				continue
			}
			body, err := io.ReadAll(resp.Body)
			resp.Body.Close()
			if err != nil {
				t.Errorf("%s: %v", what, err)
				continue
			}
			if resp.StatusCode != http.StatusUnauthorized || resp.Header.Get("WWW-Authenticate") != "Bearer" || string(body) != vosauth.RejectBody {
				t.Errorf("%s: status %d, WWW-Authenticate %q, body %q, want 401, Bearer and %q",
					what, resp.StatusCode, resp.Header.Get("WWW-Authenticate"), body, vosauth.RejectBody)
			}
		}
	}
}

type erasure struct {
	body     string
	retained []string
}

func checkErase(t *testing.T, call Call, opts Options, subject string) erasure {
	t.Helper()
	a := do(t, call, http.MethodPost, "/vos/erase?subject="+url.QueryEscape(subject))
	e := erasure{body: a.body}
	if !jsonAnswer(t, a, "POST /vos/erase", http.StatusOK, vosconform.Erase) {
		return e
	}
	var doc struct {
		Module      string   `json:"module"`
		SubjectKind string   `json:"subject_kind"`
		Retained    []string `json:"retained"`
	}
	_ = json.Unmarshal([]byte(a.body), &doc)
	if doc.Module != opts.ModuleID {
		t.Errorf("POST /vos/erase: module %q, want %q", doc.Module, opts.ModuleID)
	}
	if doc.SubjectKind == memberKind {
		t.Errorf("POST /vos/erase of an account: subject_kind %q", doc.SubjectKind)
	}
	e.retained = doc.Retained
	return e
}

// isEmpty tells whether v holds no data: null, false, 0, "", an empty
// list, or an object of such values only (the skeleton of an export).
func isEmpty(v any) bool {
	switch v := v.(type) {
	case nil:
		return true
	case bool:
		return !v
	case float64:
		return v == 0
	case string:
		return v == ""
	case []any:
		return len(v) == 0
	case map[string]any:
		for _, e := range v {
			if !isEmpty(e) {
				return false
			}
		}
		return true
	}
	return false
}

func sortedKeys[V any](m map[string]V) []string {
	return slices.Sorted(maps.Keys(m))
}
