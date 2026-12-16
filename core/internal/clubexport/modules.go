package clubexport

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/vereinos/vereinos/core/internal/access"
	"github.com/vereinos/vereinos/core/internal/manifest"
	"github.com/vereinos/vereinos/core/internal/modcall"
	"github.com/vereinos/vereinos/sdk/vosconform"
)

// ActionModule is the audit action of a download of a module kind.
const ActionModule = "export.module"

// Limits of the download of a module kind, against a module that sends
// without end.
const (
	MaxModuleRows  = 100_000
	MaxModulePages = 200
)

// moduleFormats are the formats of every module kind: no vCard or
// iCalendar, the core does not know what the rows are.
var moduleFormats = []Format{FormatXLSX, FormatCSV, FormatJSON}

// Module is a registered module as the export knows it.
type Module struct {
	ID string
	// Name is the name of the module by language from its manifest.
	Name map[string]string
	// Upstream is where the core reaches the module, "" while it is not
	// active.
	Upstream string
	// Exports is provides.exports of its manifest.
	Exports []manifest.ExportKind
}

// Caller calls the endpoints /vos/* of a module (modcall.Client).
type Caller interface {
	Do(ctx context.Context, req modcall.Request) (*modcall.Response, error)
}

// Subjects returns the pairwise subject of an account for a module
// (oidc.Provider).
type Subjects interface {
	Subject(clientID, accountID string) string
}

// moduleKind is the kind of e from module m: key and path
// "<module>.<kind>", which no kind of the core has, since its paths have
// no dot.
func moduleKind(m Module, e manifest.ExportKind) Kind {
	key := m.ID + "." + e.Kind
	return Kind{
		Key: key, Path: key,
		Columns:     e.ColumnKeys(),
		Preselected: e.Preselected,
		Formats:     moduleFormats,
		Rights:      []access.Right{access.Right(e.Right)},
		Action:      ActionModule,
		JSONFormat:  "vereinos.module-export.v1", JSONKey: "rows",
		Module:     m.ID,
		moduleName: m.Name,
		export:     e,
		upstream:   m.Upstream,
	}
}

// moduleKinds returns the kinds of every registered module, sorted by
// module ID, each module's in the order of its manifest; none without
// Options.Modules.
func (s *Service) moduleKinds(ctx context.Context) ([]Kind, error) {
	if s.modules == nil {
		return nil, nil
	}
	mods, err := s.modules(ctx)
	if err != nil {
		return nil, err
	}
	mods = slices.Clone(mods)
	slices.SortStableFunc(mods, func(a, b Module) int { return cmp.Compare(a.ID, b.ID) })
	var out []Kind
	for _, m := range mods {
		if !manifest.ValidID(m.ID) {
			continue
		}
		for _, e := range m.Exports {
			if manifest.ExportKeyPattern.MatchString(e.Kind) {
				out = append(out, moduleKind(m, e))
			}
		}
	}
	return out, nil
}

// Resolver finds a kind by its key.
type Resolver func(key string) (Kind, bool)

// resolver finds the kinds of the core and those of the registered
// modules; a module kind that is gone is not found.
func (s *Service) resolver(ctx context.Context) (Resolver, error) {
	mods, err := s.moduleKinds(ctx)
	if err != nil {
		return nil, err
	}
	return func(key string) (Kind, bool) {
		if k, ok := KindOf(key); ok {
			return k, true
		}
		i := slices.IndexFunc(mods, func(k Kind) bool { return k.Key == key })
		if i < 0 {
			return Kind{}, false
		}
		return mods[i], true
	}, nil
}

// errModule means a page of a module kind could not be had; reason says
// why without the subject or a value of the page.
type errModule struct{ reason string }

func (e *errModule) Error() string { return "clubexport: module page: " + e.reason }

// Reasons of errModule, for the log.
const (
	reasonInactive    = "inactive"
	reasonUnreachable = "unreachable"
	reasonTooLarge    = "too_large"
	reasonStatus      = "status"
	reasonInvalid     = "invalid"
	reasonTooMany     = "too_many_rows"
	reasonTotal       = "wrong_total"
	reasonPages       = "too_many_pages"
	reasonCursor      = "repeated_cursor"
)

func reasonOf(err error) string {
	if e := (*errModule)(nil); errors.As(err, &e) {
		return e.reason
	}
	return "other"
}

// modulePage is a checked page of vos-club-export.v1. A cell is a string,
// a json.Number, a bool or nil.
type modulePage struct {
	Total int     `json:"total"`
	Rows  [][]any `json:"rows"`
	Next  *string `json:"next"`
}

// fetchPage asks the module of req for the page at cursor ("" for the
// first) and checks it: status 200, the contract with module, kind and as
// many cells per row as columns. The subject goes into the request
// target only, which never reaches a log.
func (s *Service) fetchPage(ctx context.Context, req Request, cursor string) (modulePage, error) {
	k := req.Kind
	if s.caller == nil || k.upstream == "" {
		return modulePage{}, &errModule{reasonInactive}
	}
	res, err := s.caller.Do(ctx, modcall.Request{
		Module: k.Module, Upstream: k.upstream, Method: http.MethodGet,
		Target:  modcall.ClubExportTarget(k.export.Kind, req.subject, req.Columns, cursor),
		MaxBody: modcall.MaxClubExportPage,
	})
	switch {
	case errors.Is(err, modcall.ErrTooLarge):
		return modulePage{}, &errModule{reasonTooLarge}
	case err != nil:
		return modulePage{}, &errModule{reasonUnreachable}
	case res.Status != http.StatusOK:
		return modulePage{}, &errModule{reasonStatus}
	}
	if err := vosconform.ValidateClubExport(res.Body, k.Module, k.export.Kind, len(req.Columns)); err != nil {
		return modulePage{}, &errModule{reasonInvalid}
	}
	dec := json.NewDecoder(bytes.NewReader(res.Body))
	dec.UseNumber()
	var p modulePage
	if err := dec.Decode(&p); err != nil {
		return modulePage{}, &errModule{reasonInvalid}
	}
	return p, nil
}

// checkFirst checks the total of the first page, which the audit entry
// takes as count: at most MaxModuleRows, not fewer than the rows of the
// page, and as many as them when there is no next page.
func checkFirst(p modulePage) error {
	switch {
	case p.Total > MaxModuleRows:
		return &errModule{reasonTooMany}
	case len(p.Rows) > p.Total, p.Next == nil && len(p.Rows) != p.Total:
		return &errModule{reasonTotal}
	}
	return nil
}

// moduleRows hands the rows of req to emit page by page, starting with
// req.first, until a page has no next. More rows than the total of the
// first page (at most MaxModuleRows), more than MaxModulePages pages or a
// cursor a second time end it with an error. After each further page it
// calls req.onPage, if set.
func (s *Service) moduleRows(ctx context.Context, req Request, emit func(row) error) (string, error) {
	index := make(map[string]int, len(req.Columns))
	for i, c := range req.Columns {
		index[c] = i
	}
	p := req.first
	seen := map[string]bool{}
	n := 0
	for pages := 1; ; pages++ {
		for _, cells := range p.Rows {
			if n++; n > req.first.Total {
				return stageRead, &errModule{reasonTotal}
			}
			if err := emit(moduleRow{index: index, cells: cells}); err != nil {
				return stageWrite, err
			}
		}
		switch {
		case p.Next == nil:
			return "", nil
		case pages >= MaxModulePages:
			return stageRead, &errModule{reasonPages}
		case seen[*p.Next]:
			return stageRead, &errModule{reasonCursor}
		}
		seen[*p.Next] = true
		var err error
		if p, err = s.fetchPage(ctx, req, *p.Next); err != nil {
			return stageRead, err
		}
		if req.onPage != nil {
			req.onPage()
		}
	}
}

// moduleRow is a row of a module kind: cells in the order of the chosen
// columns.
type moduleRow struct {
	index map[string]int
	cells []any
}

func (r moduleRow) cell(col string) any {
	i, ok := r.index[col]
	if !ok {
		return nil
	}
	return r.cells[i]
}

// text is a string as it is, a number as JSON wrote it, a bool as true or
// false and null as an empty cell.
func (r moduleRow) text(col string) string {
	switch v := r.cell(col).(type) {
	case string:
		return v
	case json.Number:
		return v.String()
	case bool:
		return strconv.FormatBool(v)
	}
	return ""
}

func (r moduleRow) json(col string) any { return r.cell(col) }

// number tells whether the cell of col is a JSON number: such a cell
// cannot be a formula, so CSV leaves a leading "-" alone.
func (r moduleRow) number(col string) bool {
	_, ok := r.cell(col).(json.Number)
	return ok
}

// sheetName is the name of the sheet of an XLSX file: the key of the
// kind, cut to the 31 characters a spreadsheet allows. Keys are ASCII.
func sheetName(k Kind) string {
	if len(k.Key) > 31 {
		return k.Key[:31]
	}
	return k.Key
}

// isModuleKey tells whether key can name a module kind.
func isModuleKey(key string) bool { return strings.Contains(key, ".") }
