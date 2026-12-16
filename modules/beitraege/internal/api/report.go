package api

import (
	"net/http"
	"strings"

	"github.com/vereinos/vereinos/modules/beitraege/internal/printout"
	"github.com/vereinos/vereinos/modules/beitraege/internal/session"
	"github.com/vereinos/vereinos/modules/beitraege/internal/store"
)

// invalidField answers 400 invalid with the query parameter at fault.
func invalidField(w http.ResponseWriter, field string) {
	writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid", "field": field})
}

// departmentReport reads within and, with lang, the language of a file,
// and returns the report named and sorted with the names of the core.
// Without the core (and its cache) the names stay null: the sums do not
// depend on them.
func (s *server) departmentReport(w http.ResponseWriter, r *http.Request, withLang bool) (store.DepartmentReport, string, bool) {
	within, ok := single(r, "within")
	if !ok || !validPeriod(within) {
		invalidField(w, "within")
		return store.DepartmentReport{}, "", false
	}
	lang := ""
	if withLang {
		if lang, ok = single(r, "lang"); !ok || !printout.ValidLang(lang) {
			invalidField(w, "lang")
			return store.DepartmentReport{}, "", false
		}
	}
	rep, err := s.Store.DepartmentReport(r.Context(), within)
	if err != nil {
		s.fail(w, r, err)
		return store.DepartmentReport{}, "", false
	}
	if s.Directory != nil {
		if fts, err := s.Directory.FeeTypes(r.Context()); err == nil {
			deps, names := map[string]string{}, map[string]string{}
			for _, ft := range fts {
				names[ft.ID] = ft.Name
				if ft.DepartmentName != "" {
					deps[ft.DepartmentID] = ft.DepartmentName
				}
			}
			rep.Label(deps, names)
		} else {
			s.log.WarnContext(r.Context(), "department report without names", "route", r.Pattern)
		}
	}
	s.log.InfoContext(r.Context(), "department report", "departments", len(rep.Departments))
	return rep, lang, true
}

// getDepartmentReport is GET /api/department-report?within=: Soll, Ist
// and open per department and fee type of the keys of that period, with
// the sum of each department and of all. Sums and counts only.
func (s *server) getDepartmentReport(w http.ResponseWriter, r *http.Request, _ *session.Session) {
	if rep, _, ok := s.departmentReport(w, r, false); ok {
		writeJSON(w, http.StatusOK, rep)
	}
}

// departmentReportCSV is GET /api/department-report/csv?within=&lang=.
func (s *server) departmentReportCSV(w http.ResponseWriter, r *http.Request, _ *session.Session) {
	rep, lang, ok := s.departmentReport(w, r, true)
	if !ok {
		return
	}
	out, err := printout.DepartmentReportCSV(lang, rep)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeCSV(w, printout.FileName(lang, "department-report", rep.Within), out)
}

// departmentReportPrint is GET /api/department-report/print?within=&lang=:
// the report as a page to print, headed by the name of the club at the
// core (none when it does not answer).
func (s *server) departmentReportPrint(w http.ResponseWriter, r *http.Request, _ *session.Session) {
	rep, lang, ok := s.departmentReport(w, r, true)
	if !ok {
		return
	}
	club := ""
	if s.Directory != nil {
		club = strings.TrimSpace(s.Directory.ClubName(r.Context()))
	}
	out, err := printout.DepartmentReportPage(lang, rep, club, s.Store.Today())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writePage(w, out)
}
