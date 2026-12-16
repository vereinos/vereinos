package api

import (
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strconv"

	"github.com/vereinos/vereinos/modules/finanzen/internal/importcsv"
	"github.com/vereinos/vereinos/modules/finanzen/internal/session"
	"github.com/vereinos/vereinos/modules/finanzen/internal/store"
)

// MaxImportBody bounds the body of the two POST routes of the import
// (F1c): a file of importcsv.MaxBytes in base64 with its mapping. Every
// other route keeps MaxBody.
const MaxImportBody = 3 << 19

// maxListedErrors bounds the errors an answer of the import lists;
// error_count has them all.
const maxListedErrors = 200

// noticeR16 names the notice the UI shows before taking an import over:
// the file stays the original record (Prüfpunkt R16).
const noticeR16 = "r16"

type previewInput struct {
	File        *[]byte            `json:"file"`
	Mapping     *importcsv.Mapping `json:"mapping"`
	EndBalances map[string]int64   `json:"end_balances"`
}

type commitInput struct {
	File        *[]byte            `json:"file"`
	Mapping     *importcsv.Mapping `json:"mapping"`
	EndBalances map[string]int64   `json:"end_balances"`
	Digest      *string            `json:"digest"`
}

// importDigest covers what an import depends on: the raw file, the
// mapping in its canonical JSON, the year and the stated balances. A
// commit with another digest than its preview is preview_stale.
func importDigest(fileSHA string, m importcsv.Mapping, year int, balances map[string]int64) string {
	if balances == nil {
		balances = map[string]int64{}
	}
	mapping, _ := json.Marshal(m)       // plain structs and maps: cannot fail
	stated, _ := json.Marshal(balances) // keys sorted by encoding/json
	h := sha256.New()
	for _, part := range [][]byte{[]byte("finanzen-import-v1"), []byte(fileSHA), []byte(strconv.Itoa(year)), mapping, stated} {
		h.Write(part)
		h.Write([]byte{0})
	}
	return hex.EncodeToString(h.Sum(nil))
}

// mappedFile is a request read and mapped, before the store.
type mappedFile struct {
	year    int
	fileSHA string
	digest  string
	mapping importcsv.Mapping
	result  importcsv.Result
}

// fileError answers 422 invalid_file with the code, the line, the field
// of the mapping and, for an error of a column, the header of the file
// (only to the person importing it).
func fileError(w http.ResponseWriter, fe *importcsv.FileError, header []string) {
	writeJSON(w, http.StatusUnprocessableEntity, struct {
		Error   string   `json:"error"`
		Code    string   `json:"code"`
		Line    int      `json:"line,omitempty"`
		Field   string   `json:"field,omitempty"`
		Columns []string `json:"columns,omitempty"`
	}{"invalid_file", fe.Code, fe.Line, fe.Field, header})
}

// readImport checks year, file and mapping and maps the file; on false
// the answer is written.
func (s *server) readImport(w http.ResponseWriter, r *http.Request, file *[]byte, m *importcsv.Mapping, balances map[string]int64,
	digest *string) (*mappedFile, bool) {
	year, ok := parseYear(r.PathValue("year"))
	if !ok {
		s.fail(w, r, store.ErrYearNotFound)
		return nil, false
	}
	if file == nil || m == nil {
		s.fail(w, r, store.ErrInvalid)
		return nil, false
	}
	if err := m.Normalize(); err != nil {
		s.fail(w, r, store.ErrInvalid)
		return nil, false
	}
	sum := sha256.Sum256(*file)
	p := &mappedFile{year: year, fileSHA: hex.EncodeToString(sum[:]), mapping: *m}
	p.digest = importDigest(p.fileSHA, *m, year, balances)
	if digest != nil && *digest != p.digest {
		apiError(w, http.StatusConflict, "preview_stale")
		return nil, false
	}
	t, err := importcsv.Read(*file, m.HeaderLine)
	var fe *importcsv.FileError
	if errors.As(err, &fe) {
		fileError(w, fe, nil)
		return nil, false
	}
	if err != nil {
		s.fail(w, r, err)
		return nil, false
	}
	if p.result, err = importcsv.Apply(t, *m, year, s.Store.Today()); errors.As(err, &fe) {
		fileError(w, fe, t.Header)
		return nil, false
	} else if err != nil {
		s.fail(w, r, err)
		return nil, false
	}
	return p, true
}

func (p *mappedFile) input(balances map[string]int64, commit bool) store.ImportInput {
	return store.ImportInput{Year: p.year, FileSHA256: p.fileSHA, Items: p.result.Items, Rows: p.result.Rows, Skipped: len(p.result.Skipped),
		Blocked: len(p.result.Errors) > 0, EndBalances: balances, Commit: commit}
}

// merged are the errors of the file and those of the store by line.
func merged(a, b []importcsv.RowError) []importcsv.RowError {
	out := append(append([]importcsv.RowError{}, a...), b...)
	slices.SortStableFunc(out, func(x, y importcsv.RowError) int { return cmp.Compare(x.Line, y.Line) })
	return out
}

func listed(errs []importcsv.RowError) []importcsv.RowError {
	return errs[:min(len(errs), maxListedErrors)]
}

type importPreview struct {
	Digest          string                `json:"digest"`
	FileSHA256      string                `json:"file_sha256"`
	Columns         []string              `json:"columns"`
	Values          importcsv.Values      `json:"values"`
	Items           []importcsv.Item      `json:"items"`
	Skipped         []importcsv.Skipped   `json:"skipped"`
	Errors          []importcsv.RowError  `json:"errors"`
	ErrorCount      int                   `json:"error_count"`
	Accounts        []store.ImportAccount `json:"accounts"`
	AlreadyImported *store.ImportRef      `json:"already_imported"`
	Ready           bool                  `json:"ready"`
	Notice          string                `json:"notice"`
}

// previewImport is POST /api/years/{year}/imports/preview: the file
// mapped and checked as the commit would book it, in a transaction that
// is always rolled back.
func (s *server) previewImport(w http.ResponseWriter, r *http.Request, sess *session.Session, _ scope) {
	var in previewInput
	if err := decode(r, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	p, ok := s.readImport(w, r, in.File, in.Mapping, in.EndBalances, nil)
	if !ok {
		return
	}
	out, err := s.Store.Import(r.Context(), p.input(in.EndBalances, false), sess.Sub)
	if err != nil {
		s.importFail(w, r, p, err)
		return
	}
	errs := merged(p.result.Errors, out.Errors)
	ready := len(errs) == 0 && out.Already == nil && len(out.Items) > 0
	for _, a := range out.Accounts {
		if a.DifferenceCents != nil && *a.DifferenceCents != 0 {
			ready = false
		}
	}
	writeJSON(w, http.StatusOK, importPreview{Digest: p.digest, FileSHA256: p.fileSHA, Columns: p.result.Columns, Values: p.result.Values,
		Items: out.Items, Skipped: p.result.Skipped, Errors: listed(errs), ErrorCount: len(errs), Accounts: out.Accounts,
		AlreadyImported: out.Already, Ready: ready, Notice: noticeR16})
}

// commitImport is POST /api/years/{year}/imports: the file mapped and
// checked afresh and booked all or nothing, only with the digest of the
// preview and every balance met.
func (s *server) commitImport(w http.ResponseWriter, r *http.Request, sess *session.Session, _ scope) {
	var in commitInput
	if err := decode(r, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	if in.Digest == nil || in.EndBalances == nil {
		s.fail(w, r, store.ErrInvalid)
		return
	}
	p, ok := s.readImport(w, r, in.File, in.Mapping, in.EndBalances, in.Digest)
	if !ok {
		return
	}
	out, err := s.Store.Import(r.Context(), p.input(in.EndBalances, true), sess.Sub)
	if err != nil {
		s.importFail(w, r, p, err)
		return
	}
	s.log.InfoContext(r.Context(), "import done", "year", p.year, "entries", out.Entries, "transfers", out.Transfers)
	writeJSON(w, http.StatusCreated, struct {
		ImportID  string `json:"import_id"`
		Entries   int    `json:"entries"`
		Transfers int    `json:"transfers"`
		Skipped   int    `json:"skipped"`
	}{out.ImportID, out.Entries, out.Transfers, len(p.result.Skipped)})
}

// importFail answers an error of store.Import.
func (s *server) importFail(w http.ResponseWriter, r *http.Request, p *mappedFile, err error) {
	var already *store.AlreadyImportedError
	var bad *store.ImportInvalidError
	var mismatch *store.EndBalanceMismatchError
	switch {
	case errors.As(err, &already):
		writeJSON(w, http.StatusConflict, struct {
			Error     string `json:"error"`
			ImportID  string `json:"import_id"`
			CreatedAt string `json:"created_at"`
		}{"already_imported", already.ImportID, already.CreatedAt})
	case errors.As(err, &bad):
		errs := merged(p.result.Errors, bad.Errors)
		writeJSON(w, http.StatusUnprocessableEntity, struct {
			Error      string               `json:"error"`
			Errors     []importcsv.RowError `json:"errors"`
			ErrorCount int                  `json:"error_count"`
		}{"import_invalid", listed(errs), len(errs)})
	case errors.As(err, &mismatch):
		writeJSON(w, http.StatusUnprocessableEntity, struct {
			Error    string                `json:"error"`
			Accounts []store.ImportAccount `json:"accounts"`
		}{"end_balance_mismatch", mismatch.Accounts})
	case errors.Is(err, store.ErrImportBusy):
		w.Header().Set("Retry-After", "5")
		apiError(w, http.StatusTooManyRequests, "import_busy")
	case errors.Is(err, store.ErrImportTimeout):
		s.log.WarnContext(r.Context(), "import timed out", "route", r.Pattern)
		apiError(w, http.StatusServiceUnavailable, "import_timeout")
	case errors.Is(err, store.ErrYearNotOpen):
		apiError(w, http.StatusConflict, "year_not_open")
	default:
		s.fail(w, r, err)
	}
}

// listImports is GET /api/years/{year}/imports, without sub.
func (s *server) listImports(w http.ResponseWriter, r *http.Request, _ *session.Session, _ scope) {
	year, ok := parseYear(r.PathValue("year"))
	if !ok {
		s.fail(w, r, store.ErrYearNotFound)
		return
	}
	list, err := s.Store.Imports(r.Context(), year)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, struct {
		Imports []store.ImportRow `json:"imports"`
	}{list})
}
