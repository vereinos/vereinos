package vosconform

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode"
)

// The contracts of the optional endpoints POST /vos/import/{kind}/check
// and /save of a module with provides.imports.
const (
	ImportRows  = "vos-import-rows.v1"
	ImportCheck = "vos-import-check.v1"
	ImportSave  = "vos-import-save.v1"
)

// Limits of the import contracts beyond their schemas.
const (
	// MaxImportRequest is the most bytes of a request.
	MaxImportRequest = 4 << 20
	// MaxImportCheckAnswer and MaxImportSaveAnswer are the most bytes of an
	// answer.
	MaxImportCheckAnswer = 1 << 20
	MaxImportSaveAnswer  = 64 << 10
	// MaxImportRows is the most rows of a request.
	MaxImportRows = 5000
	// MaxImportErrors is the most errors an answer lists.
	MaxImportErrors = 500
)

// Values of ImportSaveAnswer.Status.
const (
	ImportSaved   = "saved"
	ImportChanged = "changed"
)

// ImportRequest is the body of both import endpoints (ImportRows).
type ImportRequest struct {
	Contract string      `json:"contract"`
	Kind     string      `json:"kind"`
	Rights   []string    `json:"rights"`
	Columns  []string    `json:"columns"`
	Rows     []ImportRow `json:"rows"`
	// State is only for save.
	State string `json:"state,omitempty"`
}

// ImportRow is one row of the file: its number there and a cell per
// column, nil for an empty one.
type ImportRow struct {
	Row   int       `json:"row"`
	Cells []*string `json:"cells"`
}

// ImportCheckAnswer is the answer of check (ImportCheck).
type ImportCheckAnswer struct {
	Contract string           `json:"contract"`
	Module   string           `json:"module"`
	Kind     string           `json:"kind"`
	New      int              `json:"new"`
	Existing []int            `json:"existing"`
	Failed   int              `json:"failed"`
	Errors   []ImportRowError `json:"errors"`
	// State is nil exactly when Failed is above 0.
	State *string `json:"state"`
}

// ImportRowError is one error of a row, in Column unless that is nil.
type ImportRowError struct {
	Row     int               `json:"row"`
	Column  *string           `json:"column"`
	Message map[string]string `json:"message"`
}

// ImportSaveAnswer is the answer of save (ImportSave).
type ImportSaveAnswer struct {
	Contract string `json:"contract"`
	Module   string `json:"module"`
	Kind     string `json:"kind"`
	Status   string `json:"status"`
	Created  int    `json:"created"`
	Existing int    `json:"existing"`
}

// ValidateImportRequest checks a request for kind, of save or of check: at
// most MaxImportRequest bytes, the schema of ImportRows, kind as in the
// path, state for save and only there, every column and row number once and
// a cell per column in every row. A module checks the columns against its
// list as well (ImportList.CheckColumns). Like Validate, its errors never
// hold a value of body.
func ValidateImportRequest(body []byte, kind string, save bool) (*ImportRequest, error) {
	if len(body) > MaxImportRequest {
		return nil, fmt.Errorf("%s: more than %d bytes", ImportRows, MaxImportRequest)
	}
	var req ImportRequest
	if err := decodeImport(ImportRows, body, &req); err != nil {
		return nil, err
	}
	switch {
	case req.Kind != kind:
		return nil, fmt.Errorf("%s: $.kind: not the kind of the path", ImportRows)
	case save && req.State == "":
		return nil, fmt.Errorf("%s: $: state missing", ImportRows)
	case !save && req.State != "":
		return nil, fmt.Errorf("%s: $.state: only for save", ImportRows)
	}
	seen := make(map[int]bool, len(req.Rows))
	for i, r := range req.Rows {
		if seen[r.Row] {
			return nil, fmt.Errorf("%s: $.rows[%d].row: appears twice", ImportRows, i)
		}
		seen[r.Row] = true
		if len(r.Cells) != len(req.Columns) {
			return nil, fmt.Errorf("%s: $.rows[%d]: %d cells, want %d", ImportRows, i, len(r.Cells), len(req.Columns))
		}
	}
	return &req, nil
}

// ValidateImportCheck checks the answer of module to a check of req: at
// most MaxImportCheckAnswer bytes, the schema of ImportCheck, module and
// kind as asked, every row of req counted exactly once, errors only for
// failed rows and columns of req, messages without control or format
// characters, and a state exactly when no row failed. Its errors never hold
// a value of body or req.
func ValidateImportCheck(body []byte, module string, req *ImportRequest) (*ImportCheckAnswer, error) {
	fail := func(format string, args ...any) (*ImportCheckAnswer, error) {
		return nil, fmt.Errorf(ImportCheck+": "+format, args...)
	}
	if len(body) > MaxImportCheckAnswer {
		return fail("more than %d bytes", MaxImportCheckAnswer)
	}
	var a ImportCheckAnswer
	if err := decodeImport(ImportCheck, body, &a); err != nil {
		return nil, err
	}
	switch {
	case a.Module != module:
		return fail("$.module: not the module asked")
	case a.Kind != req.Kind:
		return fail("$.kind: not the kind asked")
	case a.New+len(a.Existing)+a.Failed != len(req.Rows):
		return fail("$: new, existing and failed do not add up to the %d rows", len(req.Rows))
	case (a.State == nil) != (a.Failed > 0):
		return fail("$.state: must be null exactly when rows failed")
	}
	const existing, failed = 1, 2
	rows := make(map[int]int, len(req.Rows))
	for _, r := range req.Rows {
		rows[r.Row] = 0
	}
	for i, n := range a.Existing {
		switch state, known := rows[n]; {
		case !known:
			return fail("$.existing[%d]: not a row of the request", i)
		case state == existing:
			return fail("$.existing[%d]: appears twice", i)
		}
		rows[n] = existing
	}
	distinct := 0
	for i, e := range a.Errors {
		switch state, known := rows[e.Row]; {
		case !known:
			return fail("$.errors[%d].row: not a row of the request", i)
		case state == existing:
			return fail("$.errors[%d].row: also in existing", i)
		case state == 0:
			distinct++
			rows[e.Row] = failed
		}
		if e.Column != nil && !slices.Contains(req.Columns, *e.Column) {
			return fail("$.errors[%d].column: not a column of the request", i)
		}
		for _, lang := range []string{"de", "en"} {
			if m := e.Message[lang]; strings.TrimSpace(m) == "" || strings.ContainsFunc(m, unprintable) {
				return fail("$.errors[%d].message.%s: only spaces, or control or format characters", i, lang)
			}
		}
	}
	// A full list may leave out errors of further rows.
	if distinct > a.Failed || (distinct < a.Failed && len(a.Errors) < MaxImportErrors) {
		return fail("$.errors: names %d rows, failed is %d", distinct, a.Failed)
	}
	return &a, nil
}

// ValidateImportSave checks the answer of module to a save of req: at most
// MaxImportSaveAnswer bytes, the schema of ImportSave, module and kind as
// asked, and created + existing all rows for saved, both 0 for changed.
func ValidateImportSave(body []byte, module string, req *ImportRequest) (*ImportSaveAnswer, error) {
	fail := func(format string, args ...any) (*ImportSaveAnswer, error) {
		return nil, fmt.Errorf(ImportSave+": "+format, args...)
	}
	if len(body) > MaxImportSaveAnswer {
		return fail("more than %d bytes", MaxImportSaveAnswer)
	}
	var a ImportSaveAnswer
	if err := decodeImport(ImportSave, body, &a); err != nil {
		return nil, err
	}
	switch {
	case a.Module != module:
		return fail("$.module: not the module asked")
	case a.Kind != req.Kind:
		return fail("$.kind: not the kind asked")
	case a.Status == ImportSaved && a.Created+a.Existing != len(req.Rows):
		return fail("$: created and existing do not add up to the %d rows", len(req.Rows))
	case a.Status == ImportChanged && (a.Created != 0 || a.Existing != 0):
		return fail("$: changed stores nothing, created and existing must be 0")
	}
	return &a, nil
}

// decodeImport validates body against contract and decodes it into v. A
// failure of the second step gets no detail: it could quote body.
func decodeImport(contract string, body []byte, v any) error {
	if err := Validate(contract, body); err != nil {
		return err
	}
	if json.Unmarshal(body, v) != nil {
		return fmt.Errorf("%s: not decodable", contract)
	}
	return nil
}

func unprintable(r rune) bool { return unicode.IsControl(r) || unicode.Is(unicode.Cf, r) }

// ImportList is what a list of provides.imports says about a request.
type ImportList struct {
	Kind   string            `json:"kind"`
	Right  string            `json:"right"`
	Fields []ImportListField `json:"fields"`
	Unique []string          `json:"unique"`
}

// ImportListField is one field of an ImportList.
type ImportListField struct {
	Key      string `json:"key"`
	Type     string `json:"type"`
	Required bool   `json:"required"`
}

// ParseImportList takes the list kind out of a manifest (module.json) and
// returns it with the id of the module. It does not check the manifest;
// vos module validate does.
func ParseImportList(manifest []byte, kind string) (module string, list ImportList, err error) {
	var m struct {
		ID       string `json:"id"`
		Provides struct {
			Imports []ImportList `json:"imports"`
		} `json:"provides"`
	}
	if err := json.Unmarshal(manifest, &m); err != nil {
		return "", ImportList{}, fmt.Errorf("vosconform: manifest: %w", err)
	}
	i := slices.IndexFunc(m.Provides.Imports, func(l ImportList) bool { return l.Kind == kind })
	if i < 0 {
		return "", ImportList{}, fmt.Errorf("vosconform: manifest: no list %q in provides.imports", kind)
	}
	return m.ID, m.Provides.Imports[i], nil
}

// CheckColumns checks the columns of a request against l: only fields of
// l, and all required ones.
func (l ImportList) CheckColumns(columns []string) error {
	for i, c := range columns {
		if !slices.ContainsFunc(l.Fields, func(f ImportListField) bool { return f.Key == c }) {
			return fmt.Errorf("%s: $.columns[%d]: not a field of the list", ImportRows, i)
		}
	}
	for _, f := range l.Fields {
		if f.Required && !slices.Contains(columns, f.Key) {
			return errors.New(ImportRows + ": $.columns: a required field is missing")
		}
	}
	return nil
}
