package api

import (
	"context"
	"mime"
	"net/http"

	"github.com/vereinos/vereinos/modules/beitraege/internal/printout"
	"github.com/vereinos/vereinos/modules/beitraege/internal/session"
	"github.com/vereinos/vereinos/modules/beitraege/internal/store"
)

// prenoticeStore is what the list of pre-notifications and the report
// for the auditors need (*store.Store).
type prenoticeStore interface {
	PrenoticeListFor(ctx context.Context, date, sub string, render func(store.PrenoticeListing) error, recollect ...string) error
	AuditReportSince(ctx context.Context, since string) (store.AuditReport, error)
}

// prenoticeList is POST /api/prenotices/list {collection_date?, format,
// lang, recollect_item_ids?}: one line per mandate of the collection on that day as a page to
// print (html) or for a serial letter (csv), each written to prenotices
// (LIST) in the same step. The log holds the number of lines only.
func (s *server) prenoticeList(w http.ResponseWriter, r *http.Request, sess *session.Session) {
	var in struct {
		CollectionDate   *string  `json:"collection_date"`
		Format           string   `json:"format"`
		Lang             string   `json:"lang"`
		RecollectItemIDs []string `json:"recollect_item_ids"`
	}
	if err := decode(r, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	if (in.Format != "html" && in.Format != "csv") || !printout.ValidLang(in.Lang) {
		s.fail(w, r, store.ErrInvalid)
		return
	}
	date := ""
	if in.CollectionDate != nil {
		if *in.CollectionDate == "" {
			s.fail(w, r, store.ErrInvalid)
			return
		}
		date = *in.CollectionDate
	}
	var out []byte
	var day string
	var lines int
	err := s.Store.PrenoticeListFor(r.Context(), date, sess.Sub, func(l store.PrenoticeListing) error {
		day, lines = l.CollectionDate, len(l.Lines)
		var err error
		if in.Format == "csv" {
			out, err = printout.PrenoticeCSV(in.Lang, l)
		} else {
			out, err = printout.PrenoticeList(in.Lang, l)
		}
		return err
	}, in.RecollectItemIDs...)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.log.InfoContext(r.Context(), "prenotice list", "rows", lines)
	if in.Format == "csv" {
		writeCSV(w, printout.FileName(in.Lang, "prenotice", day), out)
		return
	}
	writePage(w, out)
}

// auditReport is GET /api/audit-report?since=: the mandates and creditor
// data created or changed since then (without: since the latest
// collection neither discarded nor rejected).
func (s *server) auditReport(w http.ResponseWriter, r *http.Request, _ *session.Session) {
	since, ok := single(r, "since")
	if !ok {
		s.fail(w, r, store.ErrInvalid)
		return
	}
	out, err := s.Store.AuditReportSince(r.Context(), since)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.log.InfoContext(r.Context(), "audit report", "rows", len(out.Entries))
	writeJSON(w, http.StatusOK, out)
}

// auditReportCSV is GET /api/audit-report/csv?since=&lang=: the report as
// CSV.
func (s *server) auditReportCSV(w http.ResponseWriter, r *http.Request, _ *session.Session) {
	since, ok := single(r, "since")
	lang, langOK := single(r, "lang")
	if !ok || !langOK || !printout.ValidLang(lang) {
		s.fail(w, r, store.ErrInvalid)
		return
	}
	rep, err := s.Store.AuditReportSince(r.Context(), since)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	out, err := printout.AuditCSV(lang, rep)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.log.InfoContext(r.Context(), "audit report", "rows", len(rep.Entries))
	writeCSV(w, printout.FileName(lang, "audit", s.Store.Today().Format("2006-01-02")), out)
}

// single reads a query parameter given at most once.
func single(r *http.Request, name string) (string, bool) {
	v := r.URL.Query()[name]
	if len(v) > 1 {
		return "", false
	}
	if len(v) == 0 {
		return "", true
	}
	return v[0], true
}

// writeCSV answers a CSV file to download, not cached.
func writeCSV(w http.ResponseWriter, name string, file []byte) {
	h := w.Header()
	h.Set("Content-Type", "text/csv; charset=utf-8")
	h.Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": name}))
	h.Set("Content-Security-Policy", "default-src 'none'")
	h.Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(file)
}
