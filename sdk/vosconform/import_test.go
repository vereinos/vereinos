package vosconform

import (
	"fmt"
	"strings"
	"testing"
)

const importState = "c3RhdGUtMDEyMzQ1Njc4OQ"

const validImportRows = `{"contract":"vos-import-rows.v1","kind":"dogs","rights":["hunde.pflegen"],"columns":["chip","handler"],"rows":[{"row":2,"cells":["Geheim","pseudo-bert"]},{"row":3,"cells":["276",null]},{"row":5,"cells":["277",null]}]}`

// noImportValue fails if err holds something of a request or an answer.
func noImportValue(t *testing.T, err error) {
	t.Helper()
	for _, s := range []string{"Geheim", "pseudo-bert", "Nachricht", importState} {
		if err != nil && strings.Contains(err.Error(), s) {
			t.Errorf("error holds a value: %v", err)
		}
	}
}

func TestValidateImportRequest(t *testing.T) {
	withState := strings.Replace(validImportRows, `"rows"`, `"state":"`+importState+`","rows"`, 1)
	rows := func(n int) string {
		var b strings.Builder
		for i := range n {
			fmt.Fprintf(&b, `,{"row":%d,"cells":["a",null]}`, i+1)
		}
		start := strings.Index(validImportRows, `"rows":[`) + len(`"rows":[`)
		return validImportRows[:start] + strings.TrimPrefix(b.String(), ",") + `]}`
	}
	for _, tc := range []struct {
		name, from, to string
		save, valid    bool
	}{
		{"check", "", "", false, true},
		{"check with state", `"rows"`, `"state":"` + importState + `","rows"`, false, false},
		{"save without state", "", "", true, false},
		{"wrong contract", "rows.v1", "rows.v2", false, false},
		{"other kind", `"dogs"`, `"cats"`, false, false},
		{"no rights", `"rights":["hunde.pflegen"],`, ``, false, false},
		{"empty rights", `["hunde.pflegen"]`, `[]`, false, true},
		{"right twice", `["hunde.pflegen"]`, `["hunde.pflegen","hunde.pflegen"]`, false, false},
		{"no columns", `["chip","handler"]`, `[]`, false, false},
		{"column twice", `["chip","handler"]`, `["chip","chip"]`, false, false},
		{"invalid column", `["chip","handler"]`, `["chip","Geheim"]`, false, false},
		{"row number twice", `"row":3`, `"row":2`, false, false},
		{"row number 0", `"row":3`, `"row":0`, false, false},
		{"fractional row number", `"row":3`, `"row":3.5`, false, false},
		{"too few cells", `["276",null]`, `["276"]`, false, false},
		{"too many cells", `["276",null]`, `["276",null,null]`, false, false},
		{"number as cell", `["276",null]`, `[276,null]`, false, false},
		{"cell of 1000 characters", `"Geheim"`, `"` + strings.Repeat("ä", 1000) + `"`, false, true},
		{"cell of 1001 characters", `"Geheim"`, `"` + strings.Repeat("a", 1001) + `"`, false, false},
		{"extra field", `"kind"`, `"subject":"x","kind"`, false, false},
		{"not JSON", `{"contract"`, `{contract`, false, false},
		{"no rows", validImportRows, rows(0), false, false},
		{"5000 rows", validImportRows, rows(5000), false, true},
		{"5001 rows", validImportRows, rows(5001), false, false},
		{"over 4 MiB", validImportRows, validImportRows + strings.Repeat(" ", MaxImportRequest), false, false},
	} {
		body := strings.Replace(validImportRows, tc.from, tc.to, 1)
		req, err := ValidateImportRequest([]byte(body), "dogs", tc.save)
		if (err == nil) != tc.valid || (req != nil) != tc.valid {
			t.Errorf("%s: %v, want valid %v", tc.name, err, tc.valid)
		}
		noImportValue(t, err)
	}
	req, err := ValidateImportRequest([]byte(withState), "dogs", true)
	if err != nil || req.State != importState || req.Rows[1].Row != 3 || *req.Rows[0].Cells[0] != "Geheim" || req.Rows[1].Cells[1] != nil {
		t.Fatalf("save: %+v, %v", req, err)
	}
	if _, err := ValidateImportRequest([]byte(strings.Replace(withState, importState, "short", 1)), "dogs", true); err == nil {
		t.Error("a short state is accepted")
	}
}

func importRequest(t *testing.T) *ImportRequest {
	t.Helper()
	req, err := ValidateImportRequest([]byte(validImportRows), "dogs", false)
	if err != nil {
		t.Fatal(err)
	}
	return req
}

func TestValidateImportCheck(t *testing.T) {
	const (
		good   = `{"contract":"vos-import-check.v1","module":"hunde","kind":"dogs","new":2,"existing":[3],"failed":0,"errors":[],"state":"` + importState + `"}`
		failed = `{"contract":"vos-import-check.v1","module":"hunde","kind":"dogs","new":1,"existing":[3],"failed":1,"errors":[{"row":2,"column":"chip","message":{"de":"Nachricht","en":"Nachricht"}},{"row":2,"column":null,"message":{"de":"Nachricht","en":"Nachricht"}}],"state":null}`
	)
	for _, tc := range []struct {
		name, base, from, to string
		valid                bool
	}{
		{"no errors", good, "", "", true},
		{"errors", failed, "", "", true},
		{"wrong contract", good, "check.v1", "check.v2", false},
		{"other module", good, `"hunde"`, `"katzen"`, false},
		{"other kind", good, `"dogs"`, `"cats"`, false},
		{"wrong sum", good, `"new":2`, `"new":1`, false},
		{"negative number", good, `"new":2`, `"new":-1`, false},
		{"foreign row in existing", good, `[3]`, `[4]`, false},
		{"row twice in existing", strings.Replace(good, `"new":2`, `"new":1`, 1), `[3]`, `[3,3]`, false},
		{"no state", good, `"` + importState + `"`, `null`, false},
		{"short state", good, importState, "short", false},
		{"state with other characters", good, importState, "c3RhdGUtMDEyMzQ1Njc4+", false},
		{"state despite errors", failed, `"state":null`, `"state":"` + importState + `"`, false},
		{"foreign row in errors", failed, `"row":2`, `"row":4`, false},
		{"row in errors and existing", failed, `"row":2`, `"row":3`, false},
		{"foreign column", failed, `"column":"chip"`, `"column":"born"`, false},
		{"failed without errors", failed, failed[strings.Index(failed, `"errors"`):strings.Index(failed, `,"state"`)], `"errors":[]`, false},
		{"more rows in errors than failed", failed, `"row":2`, `"row":5`, false},
		{"message without en", failed, `,"en":"Nachricht"`, ``, false},
		{"message in another language", failed, `"en":"Nachricht"`, `"en":"Nachricht","fr":"x"`, false},
		{"empty message", failed, `"en":"Nachricht"`, `"en":""`, false},
		{"message of spaces", failed, `"en":"Nachricht"`, `"en":"  "`, false},
		{"control character in a message", failed, `"en":"Nachricht"`, `"en":"Nachricht\nx"`, false},
		{"format character in a message", failed, `"en":"Nachricht"`, `"en":"Nachricht\u202ex"`, false},
		{"message of 200 characters", failed, `"en":"Nachricht"`, `"en":"` + strings.Repeat("ä", 200) + `"`, true},
		{"message of 201 characters", failed, `"en":"Nachricht"`, `"en":"` + strings.Repeat("a", 201) + `"`, false},
		{"extra field", good, `"kind"`, `"rows":1,"kind"`, false},
		{"over 1 MiB", good, good, good + strings.Repeat(" ", MaxImportCheckAnswer), false},
	} {
		if tc.from != "" && !strings.Contains(tc.base, tc.from) {
			t.Fatalf("%s: the case changes nothing", tc.name)
		}
		a, err := ValidateImportCheck([]byte(strings.Replace(tc.base, tc.from, tc.to, 1)), "hunde", importRequest(t))
		if (err == nil) != tc.valid || (a != nil) != tc.valid {
			t.Errorf("%s: %v, want valid %v", tc.name, err, tc.valid)
		}
		noImportValue(t, err)
	}
}

// A full list of errors may leave out rows, a list with room may not, and
// 501 errors are too many.
func TestValidateImportCheckManyErrors(t *testing.T) {
	req := &ImportRequest{Kind: "dogs", Columns: []string{"chip"}}
	for i := range 600 {
		req.Rows = append(req.Rows, ImportRow{Row: i + 1, Cells: []*string{nil}})
	}
	for n, valid := range map[int]bool{499: false, 500: true, 501: false} {
		errs := make([]string, n)
		for i := range errs {
			errs[i] = fmt.Sprintf(`{"row":%d,"column":"chip","message":{"de":"a","en":"a"}}`, i+1)
		}
		body := `{"contract":"vos-import-check.v1","module":"hunde","kind":"dogs","new":0,"existing":[],"failed":600,"errors":[` + strings.Join(errs, ",") + `],"state":null}`
		if _, err := ValidateImportCheck([]byte(body), "hunde", req); (err == nil) != valid {
			t.Errorf("%d errors: %v, want valid %v", n, err, valid)
		}
	}
}

func TestValidateImportSave(t *testing.T) {
	const good = `{"contract":"vos-import-save.v1","module":"hunde","kind":"dogs","status":"saved","created":2,"existing":1}`
	for _, tc := range []struct {
		name, from, to string
		valid          bool
	}{
		{"saved", "", "", true},
		{"changed", `"saved","created":2,"existing":1`, `"changed","created":0,"existing":0`, true},
		{"wrong contract", "save.v1", "save.v2", false},
		{"other module", `"hunde"`, `"katzen"`, false},
		{"other kind", `"dogs"`, `"cats"`, false},
		{"wrong sum", `"created":2`, `"created":1`, false},
		{"changed with created", `"saved","created":2,"existing":1`, `"changed","created":2,"existing":1`, false},
		{"changed with existing", `"saved","created":2,"existing":1`, `"changed","created":0,"existing":3`, false},
		{"unknown status", `"saved"`, `"partly"`, false},
		{"created missing", `"created":2,`, ``, false},
		{"over 64 KiB", good, good + strings.Repeat(" ", MaxImportSaveAnswer), false},
	} {
		a, err := ValidateImportSave([]byte(strings.Replace(good, tc.from, tc.to, 1)), "hunde", importRequest(t))
		if (err == nil) != tc.valid || (a != nil) != tc.valid {
			t.Errorf("%s: %v, want valid %v", tc.name, err, tc.valid)
		}
		noImportValue(t, err)
	}
}

func TestImportList(t *testing.T) {
	manifest := []byte(`{"id":"hunde","provides":{"imports":[{"kind":"dogs","right":"hunde.pflegen","fields":[{"key":"chip","type":"text","required":true},{"key":"born","type":"date"}],"unique":["chip"]}]}}`)
	id, l, err := ParseImportList(manifest, "dogs")
	if err != nil || id != "hunde" || l.Right != "hunde.pflegen" {
		t.Fatalf("%q, %+v, %v", id, l, err)
	}
	for _, tc := range []struct {
		columns []string
		valid   bool
	}{
		{[]string{"chip"}, true},
		{[]string{"born", "chip"}, true},
		{[]string{"born"}, false},
		{[]string{"chip", "geheim"}, false},
	} {
		err := l.CheckColumns(tc.columns)
		if (err == nil) != tc.valid || (err != nil && strings.Contains(err.Error(), "geheim")) {
			t.Errorf("CheckColumns(%v) = %v", tc.columns, err)
		}
	}
	if _, _, err := ParseImportList(manifest, "cats"); err == nil {
		t.Error("unknown list found")
	}
	if _, _, err := ParseImportList([]byte(`{`), "dogs"); err == nil {
		t.Error("broken manifest accepted")
	}
}
