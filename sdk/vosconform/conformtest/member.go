package conformtest

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"slices"

	"github.com/vereinos/vereinos/sdk/vosconform"
)

// memberKind is the subject_kind of a member (sdk/pflicht-endpunkte.md).
const memberKind = "member"

// memberQuery is the query of a call for the member pseudonym subject.
func memberQuery(subject string) string {
	return "?subject=" + url.QueryEscape(subject) + "&subject_kind=" + memberKind
}

// checkMember runs the checks of Run for members with
// opts.MemberSubject and opts.UnknownMemberSubject: export and erase
// with subject_kind=member report it back, the member has data and the
// unknown one none in the same form, the files of the export come with
// subject_kind=member, erase is idempotent and leaves only the retained
// data, and an unknown subject_kind is 400 invalid. A module that takes
// the pseudonym for the subject of an account fails: it has no data for
// it and does not report the kind.
func checkMember(t reporter, call Call, opts Options) {
	t.Helper()
	if opts.MemberSubject == "" || opts.UnknownMemberSubject == "" {
		t.Errorf("Options: MemberSubject and UnknownMemberSubject go together")
		return
	}
	known, ok := memberExport(t, call, opts, opts.MemberSubject)
	if !ok {
		return
	}
	if len(known.data) == 0 || isEmpty(known.data) {
		t.Errorf("export of the member with data: data is empty")
	}
	if unknown, ok := memberExport(t, call, opts, opts.UnknownMemberSubject); ok {
		if !isEmpty(unknown.data) || len(unknown.files) > 0 {
			t.Errorf("export of an unknown member holds data")
		}
		if !slices.Equal(sortedKeys(known.envelope), sortedKeys(unknown.envelope)) || !slices.Equal(sortedKeys(known.data), sortedKeys(unknown.data)) {
			t.Errorf("export of an unknown member has another form: envelope %v data %v, want envelope %v data %v",
				sortedKeys(unknown.envelope), sortedKeys(unknown.data), sortedKeys(known.envelope), sortedKeys(known.data))
		}
	}
	for _, f := range known.files {
		what := "GET /vos/export/files/" + f.ID + " of the member"
		a, ok := send(t, call, http.MethodGet, "/vos/export/files/"+url.PathEscape(f.ID)+memberQuery(opts.MemberSubject))
		sum := sha256.Sum256([]byte(a.body))
		if ok && (a.status != http.StatusOK || int64(len(a.body)) != f.Size || hex.EncodeToString(sum[:]) != f.SHA256) {
			t.Errorf("%s: status %d, %d bytes, want 200 with size and sha256 of the export", what, a.status, len(a.body))
		}
	}
	unknown := url.QueryEscape(opts.UnknownMemberSubject)
	for _, c := range []struct{ what, method, target string }{
		{"export with an unknown subject_kind", http.MethodGet, "/vos/export?subject=" + unknown + "&subject_kind=conformtest"},
		{"export with two subject_kind", http.MethodGet, "/vos/export?subject=" + unknown + "&subject_kind=member&subject_kind=member"},
		{"erase with an unknown subject_kind", http.MethodPost, "/vos/erase?subject=" + unknown + "&subject_kind=conformtest"},
	} {
		if a, ok := send(t, call, c.method, c.target); ok && jsonAnswer(t, a, c.what, http.StatusBadRequest, vosconform.Error) {
			var e struct {
				Error string `json:"error"`
			}
			if err := json.Unmarshal([]byte(a.body), &e); err != nil || e.Error != "invalid" {
				t.Errorf("%s: error %q, want %q", c.what, e.Error, "invalid")
			}
		}
	}

	first, ok := memberErase(t, call, opts, opts.MemberSubject)
	if !ok {
		return
	}
	if second, ok := memberErase(t, call, opts, opts.MemberSubject); ok && first.body != second.body {
		t.Errorf("second POST /vos/erase of the member answers differently:\n%s\n%s", first.body, second.body)
	}
	allowed := map[string]bool{}
	for _, id := range first.retained {
		for _, k := range opts.RetainedData[id] {
			allowed[k] = true
		}
	}
	if after, ok := memberExport(t, call, opts, opts.MemberSubject); ok {
		for _, k := range sortedKeys(after.data) {
			if !isEmpty(after.data[k]) && !allowed[k] {
				t.Errorf("export of the member after erase: data.%s still holds data", k)
			}
		}
	}
	if e, ok := memberErase(t, call, opts, opts.UnknownMemberSubject); ok && len(e.retained) != 0 {
		t.Errorf("POST /vos/erase of an unknown member: retained = %v, want []", e.retained)
	}
}

// send is do for a reporter: a missing or unreadable answer is a failure,
// not the end of the test.
func send(t reporter, call Call, method, target string) (answer, bool) {
	t.Helper()
	resp := call(method, target)
	if resp == nil {
		t.Errorf("%s %s: no answer", method, target)
		return answer{}, false
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Errorf("%s %s: %v", method, target, err)
		return answer{}, false
	}
	return answer{status: resp.StatusCode, header: resp.Header, body: string(body)}, true
}

// reportsMember checks module and subject_kind of an answer for a member.
func reportsMember(t reporter, what, body string, opts Options) bool {
	t.Helper()
	var doc struct {
		Module      string `json:"module"`
		SubjectKind string `json:"subject_kind"`
	}
	_ = json.Unmarshal([]byte(body), &doc)
	ok := true
	if doc.Module != opts.ModuleID {
		t.Errorf("%s: module %q, want %q", what, doc.Module, opts.ModuleID)
		ok = false
	}
	if doc.SubjectKind != memberKind {
		t.Errorf("%s: subject_kind %q, want %q", what, doc.SubjectKind, memberKind)
		ok = false
	}
	return ok
}

func memberExport(t reporter, call Call, opts Options, subject string) (export, bool) {
	t.Helper()
	const what = "GET /vos/export of a member"
	var ex export
	a, ok := send(t, call, http.MethodGet, "/vos/export"+memberQuery(subject))
	if !ok || !jsonAnswer(t, a, what, http.StatusOK, vosconform.Export) || !reportsMember(t, what, a.body, opts) {
		return ex, false
	}
	var doc struct {
		Data  map[string]any `json:"data"`
		Files []exportFile   `json:"files"`
	}
	_ = json.Unmarshal([]byte(a.body), &ex.envelope)
	_ = json.Unmarshal([]byte(a.body), &doc)
	ex.data, ex.files = doc.Data, doc.Files
	return ex, true
}

func memberErase(t reporter, call Call, opts Options, subject string) (erasure, bool) {
	t.Helper()
	const what = "POST /vos/erase of a member"
	a, ok := send(t, call, http.MethodPost, "/vos/erase"+memberQuery(subject))
	if !ok || !jsonAnswer(t, a, what, http.StatusOK, vosconform.Erase) || !reportsMember(t, what, a.body, opts) {
		return erasure{body: a.body}, false
	}
	var doc struct {
		Retained []string `json:"retained"`
	}
	_ = json.Unmarshal([]byte(a.body), &doc)
	return erasure{body: a.body, retained: doc.Retained}, true
}
