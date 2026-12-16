package conformtest

import (
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/vereinos/vereinos/sdk/vosauth"
	"github.com/vereinos/vereinos/sdk/vosconform"
)

// MaxClubExportPages is how many pages the core reads of one export, and
// so how many ClubExport follows.
const MaxClubExportPages = 200

// ClubExportOptions describe one kind of provides.exports for ClubExport.
type ClubExportOptions struct {
	// ModuleID is the id of the manifest.
	ModuleID string
	// Kind is the kind of provides.exports.
	Kind string
	// Columns are the keys of all columns of the kind, in the order of the
	// manifest.
	Columns []string
	// Subject sees at least one row of the kind.
	Subject string
	// UnknownSubject has no data in the module.
	UnknownSubject string
	// Raw, if set, sends method and target with exactly authorization as
	// Authorization header; ClubExport then first checks that the module
	// refuses a call without a token.
	Raw func(method, target, authorization string) *http.Response
}

// ClubExport puts the optional endpoint GET /vos/club-export/{kind} of a
// module with provides.exports through the checks of the contract
// (sdk/pflicht-endpunkte.md, vos-club-export.v1): every page of Subject
// with all columns, following next to the end, the same rows with the
// columns reversed and with one column only, no rows for UnknownSubject,
// and the errors for an unknown or doubled column, an unknown kind, a
// missing subject and another method. It changes no data.
func ClubExport(t *testing.T, call Call, opts ClubExportOptions) {
	t.Helper()
	clubExport(t, call, opts)
}

func clubExport(t reporter, call Call, opts ClubExportOptions) {
	t.Helper()
	if len(opts.Columns) == 0 {
		t.Errorf("ClubExportOptions: no columns")
		return
	}
	target := func(subject string, columns []string, cursor string) string {
		s := "/vos/club-export/" + url.PathEscape(opts.Kind) + "?subject=" + url.QueryEscape(subject) + "&columns=" + url.QueryEscape(strings.Join(columns, ","))
		if cursor != "" {
			s += "&cursor=" + url.QueryEscape(cursor)
		}
		return s
	}
	if opts.Raw != nil {
		what := "GET /vos/club-export without a token"
		resp := opts.Raw(http.MethodGet, target(opts.Subject, opts.Columns, ""), "")
		if a, ok := read(t, resp, what); ok && (a.status != http.StatusUnauthorized || a.body != vosauth.RejectBody) {
			t.Errorf("%s: status %d, want 401 with %q", what, a.status, vosauth.RejectBody)
		}
	}
	page := func(subject string, columns []string, cursor string) (clubPage, bool) {
		t.Helper()
		what := "GET /vos/club-export/" + opts.Kind
		a, ok := read(t, call(http.MethodGet, target(subject, columns, cursor)), what)
		if !ok || !jsonAnswer(t, a, what, http.StatusOK, "") {
			return clubPage{}, false
		}
		if err := vosconform.ValidateClubExport([]byte(a.body), opts.ModuleID, opts.Kind, len(columns)); err != nil {
			t.Errorf("%s: %v", what, err)
			return clubPage{}, false
		}
		var p clubPage
		_ = json.Unmarshal([]byte(a.body), &p)
		return p, true
	}

	first, ok := page(opts.Subject, opts.Columns, "")
	if !ok {
		return
	}
	rows := slices.Clone(first.Rows)
	seen := map[string]bool{}
	for p, n := first, 1; p.Next != nil; n++ {
		switch {
		case n >= MaxClubExportPages:
			t.Errorf("GET /vos/club-export/%s: more than %d pages", opts.Kind, MaxClubExportPages)
			return
		case seen[*p.Next]:
			t.Errorf("GET /vos/club-export/%s: page %d repeats a cursor", opts.Kind, n+1)
			return
		}
		seen[*p.Next] = true
		if p, ok = page(opts.Subject, opts.Columns, *p.Next); !ok {
			return
		}
		rows = append(rows, p.Rows...)
	}
	if len(rows) == 0 {
		t.Errorf("GET /vos/club-export/%s of the subject with data: no rows", opts.Kind)
	}
	if len(rows) != first.Total {
		t.Errorf("GET /vos/club-export/%s: %d rows over all pages, total %d", opts.Kind, len(rows), first.Total)
	}

	// Only the columns asked for, in the order asked for.
	reversed := slices.Clone(opts.Columns)
	slices.Reverse(reversed)
	if back, ok := page(opts.Subject, reversed, ""); ok {
		if len(back.Rows) != len(first.Rows) {
			t.Errorf("GET /vos/club-export/%s with the columns reversed: %d rows, want %d", opts.Kind, len(back.Rows), len(first.Rows))
		} else {
			for i, row := range back.Rows {
				r := slices.Clone(row)
				slices.Reverse(r)
				if !reflect.DeepEqual(r, first.Rows[i]) {
					t.Errorf("GET /vos/club-export/%s with the columns reversed: row %d holds other cells", opts.Kind, i)
					break
				}
			}
		}
	}
	last := opts.Columns[len(opts.Columns)-1:]
	if one, ok := page(opts.Subject, last, ""); ok && len(one.Rows) != len(first.Rows) {
		t.Errorf("GET /vos/club-export/%s with one column: %d rows, want %d", opts.Kind, len(one.Rows), len(first.Rows))
	}

	if none, ok := page(opts.UnknownSubject, opts.Columns, ""); ok && (none.Total != 0 || len(none.Rows) != 0 || none.Next != nil) {
		t.Errorf("GET /vos/club-export/%s of an unknown subject: total %d, %d rows, want 0, none and no next", opts.Kind, none.Total, len(none.Rows))
	}

	unknown := url.QueryEscape(opts.UnknownSubject)
	cols := url.QueryEscape(strings.Join(opts.Columns, ","))
	kind := "/vos/club-export/" + url.PathEscape(opts.Kind)
	for _, c := range []struct {
		what, method, target string
		status               int
		code, allow          string
	}{
		{"club export with an unknown column", http.MethodGet, kind + "?subject=" + unknown + "&columns=" + url.QueryEscape(opts.Columns[0]+",conformtest_unknown"), http.StatusBadRequest, "invalid", ""},
		{"club export with a column twice", http.MethodGet, kind + "?subject=" + unknown + "&columns=" + url.QueryEscape(opts.Columns[0]+","+opts.Columns[0]), http.StatusBadRequest, "invalid", ""},
		{"club export of an unknown kind", http.MethodGet, "/vos/club-export/conformtest_unknown?subject=" + unknown + "&columns=" + cols, http.StatusNotFound, "not_found", ""},
		{"club export without subject", http.MethodGet, kind + "?columns=" + cols, http.StatusBadRequest, "subject_required", ""},
		{"POST /vos/club-export", http.MethodPost, kind + "?subject=" + unknown + "&columns=" + cols, http.StatusMethodNotAllowed, "method_not_allowed", http.MethodGet},
	} {
		a, ok := read(t, call(c.method, c.target), c.what)
		if !ok || !jsonAnswer(t, a, c.what, c.status, vosconform.Error) {
			continue
		}
		var e struct {
			Error string `json:"error"`
		}
		if err := json.Unmarshal([]byte(a.body), &e); err != nil || e.Error != c.code {
			t.Errorf("%s: error %q, want %q", c.what, e.Error, c.code)
		}
		if c.allow != "" && !strings.Contains(strings.Join(a.header.Values("Allow"), ","), c.allow) {
			t.Errorf("%s: Allow %q, want %s in it", c.what, a.header.Values("Allow"), c.allow)
		}
	}
}

// clubPage is the part of a page of vos-club-export.v1 ClubExport compares.
type clubPage struct {
	Total int     `json:"total"`
	Rows  [][]any `json:"rows"`
	Next  *string `json:"next"`
}

// read reads the answer of a call and closes its body.
func read(t reporter, resp *http.Response, what string) (answer, bool) {
	t.Helper()
	if resp == nil {
		t.Errorf("%s: no answer", what)
		return answer{}, false
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Errorf("%s: %v", what, err)
		return answer{}, false
	}
	return answer{status: resp.StatusCode, header: resp.Header, body: string(body)}, true
}
