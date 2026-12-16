package api

import (
	"mime"
	"net/http"

	"github.com/vereinos/vereinos/modules/finanzen/internal/limits"
	"github.com/vereinos/vereinos/modules/finanzen/internal/printout"
	"github.com/vereinos/vereinos/modules/finanzen/internal/session"
	"github.com/vereinos/vereinos/modules/finanzen/internal/store"
)

// The notes of every overview; the UI words them (finanzen.overview.*).
var overviewNotes = []string{"no_tax_advice", "no_depreciation", "vat_not_in_module"}

// overviewView is GET /api/years/{year}/overview.
type overviewView struct {
	store.Overview
	Lights []limits.Light `json:"lights"`
	Notes  []string       `json:"notes"`
}

// overview reads the overview of the year in the path: a year outside
// 2000–9999 is 400 invalid, one that is no fiscal year 404
// year_not_found. It answers the error itself and returns false then.
func (s *server) overview(w http.ResponseWriter, r *http.Request) (store.Overview, bool) {
	year, ok := parseYear(r.PathValue("year"))
	if !ok || year < store.FirstYear {
		s.fail(w, r, store.ErrInvalid)
		return store.Overview{}, false
	}
	o, err := s.Store.Overview(r.Context(), year)
	if err != nil {
		s.fail(w, r, err)
		return store.Overview{}, false
	}
	return o, true
}

func (s *server) getOverview(w http.ResponseWriter, r *http.Request, _ *session.Session, _ scope) {
	o, ok := s.overview(w, r)
	if !ok {
		return
	}
	writeJSON(w, http.StatusOK, overviewView{Overview: o, Lights: lightsOf(o), Notes: overviewNotes})
}

// lightsOf are the lights of o, the same for the JSON and the page to
// print.
func lightsOf(o store.Overview) []limits.Light {
	var prior *limits.Sums
	if o.Prior != nil {
		prior = &o.Prior.Basis
	}
	return limits.Lights(o.Year, o.Basis, o.Settings, prior)
}

// getReport answers the cash report to print.
func (s *server) getReport(w http.ResponseWriter, r *http.Request, _ *session.Session, _ scope) {
	o, ok := s.overview(w, r)
	if !ok {
		return
	}
	page, err := printout.Report(o, s.clubName(r.Context()))
	s.writePage(w, r, page, err)
}

// getOverviewPage answers the overview of the year to print, headed like
// the cash report.
func (s *server) getOverviewPage(w http.ResponseWriter, r *http.Request, _ *session.Session, _ scope) {
	o, ok := s.overview(w, r)
	if !ok {
		return
	}
	page, err := printout.OverviewPage(o, lightsOf(o), s.clubName(r.Context()))
	s.writePage(w, r, page, err)
}

// writePage answers a page of printout: no script, not cached, no
// referrer.
func (s *server) writePage(w http.ResponseWriter, r *http.Request, page []byte, err error) {
	if err != nil {
		s.fail(w, r, err)
		return
	}
	h := w.Header()
	h.Set("Content-Type", "text/html; charset=utf-8")
	h.Set("Content-Security-Policy", printout.CSP)
	h.Set("Referrer-Policy", "no-referrer")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(page)
}

// getOverviewCSV answers the overview as CSV file to download.
func (s *server) getOverviewCSV(w http.ResponseWriter, r *http.Request, _ *session.Session, _ scope) {
	o, ok := s.overview(w, r)
	if !ok {
		return
	}
	file, err := printout.OverviewCSV(o)
	s.writeCSV(w, r, printout.CSVName(o.Year), file, err)
}

// getBudgetCSV answers Soll und Ist of the year as CSV file to download;
// a year without an adopted budget is 404 not_found.
func (s *server) getBudgetCSV(w http.ResponseWriter, r *http.Request, _ *session.Session, _ scope) {
	o, ok := s.overview(w, r)
	if !ok {
		return
	}
	if o.Budget == nil {
		s.fail(w, r, store.ErrNotFound)
		return
	}
	file, err := printout.BudgetCSV(o)
	s.writeCSV(w, r, printout.BudgetCSVName(o.Year), file, err)
}

// writeCSV answers a CSV file to download as name.
func (s *server) writeCSV(w http.ResponseWriter, r *http.Request, name string, file []byte, err error) {
	if err != nil {
		s.fail(w, r, err)
		return
	}
	h := w.Header()
	h.Set("Content-Type", "text/csv; charset=utf-8")
	h.Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": name}))
	h.Set("Content-Security-Policy", "default-src 'none'")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(file)
}
