package api

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/vereinos/vereinos/modules/imkerei/internal/session"
	"github.com/vereinos/vereinos/modules/imkerei/internal/store"
	"github.com/vereinos/vereinos/modules/imkerei/internal/ui"
)

// Limits of the label page.
const (
	maxLabels         = 1000
	maxLabelOriginLen = 60
	maxLabelExtraLen  = 80
)

// labelNumber reads query parameter name as a whole number from 0 to max;
// def if it is missing.
func labelNumber(q map[string][]string, name string, def, max int) (int, error) {
	v := ""
	if list := q[name]; len(list) > 0 {
		v = list[0]
	}
	if v == "" {
		return def, nil
	}
	n, err := strconv.Atoi(v)
	if err != nil || n < 0 || n > max || strings.TrimLeft(v, "0123456789") != "" {
		return 0, badRequest(name + " must be a whole number from 0 to " + strconv.Itoa(max))
	}
	return n, nil
}

// honeyLabels is GET /api/honey/lots/{id}/labels?filling=&format=&count=
// &skip=&origin=&extra=: the labels of a filling of the lot on A4 label
// sheets, as a page to print. Origin and extra line come from the URL
// only and are not stored.
func (s *server) honeyLabels(w http.ResponseWriter, r *http.Request, sess *session.Session) {
	q := r.URL.Query()
	format := ui.LabelFormats[0]
	if v := q.Get("format"); v != "" {
		f, ok := ui.FindLabelFormat(v)
		if !ok {
			s.fail(w, r, badRequest("format is not known"))
			return
		}
		format = f
	}
	fillingID := q.Get("filling")
	if fillingID == "" {
		s.fail(w, r, badRequest("filling is required"))
		return
	}
	fillingID, err := uuidField("filling", fillingID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	skip, err := labelNumber(q, "skip", 0, format.PerSheet()-1)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	labels := ui.HoneyLabels{Format: format, Skip: skip, Location: s.Store.Location()}
	if list, ok := q["origin"]; ok {
		origin, err := keeperValue("origin", &list[0], maxLabelOriginLen, false)
		if err != nil {
			s.fail(w, r, err)
			return
		}
		labels.Origin = new(string)
		if origin != nil {
			labels.Origin = origin
		}
	}
	extraV := q.Get("extra")
	extra, err := keeperValue("extra", &extraV, maxLabelExtraLen, false)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if extra != nil {
		labels.Extra = *extra
	}
	l, err := s.Store.HoneyLot(r.Context(), s.actor(r, sess), r.PathValue("id"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	var filling *store.HoneyFilling
	for i := range l.Fillings {
		if l.Fillings[i].ID == fillingID {
			filling = &l.Fillings[i]
		}
	}
	if filling == nil {
		s.fail(w, r, store.ErrNotFound)
		return
	}
	if labels.Count, err = labelNumber(q, "count", min(filling.JarCount, maxLabels), maxLabels); err != nil {
		s.fail(w, r, err)
		return
	}
	keeper, err := s.Store.KeeperProfile(r.Context(), sess.Sub)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if keeper != nil {
		labels.Keeper = ui.Keeper{Name: keeper.Name, Address: keeper.Address}
	}
	labels.HoneyType, labels.LotNumber, labels.FillWeightG, labels.BestBefore = l.HoneyType, l.LotNumber, filling.FillWeightG, filling.BestBefore
	labels.Unconfirmed = l.NeedsAck()
	if err := ui.RenderHoneyLabels(w, r, labels); err != nil {
		s.fail(w, r, err)
	}
}

// honeyTraceOf gathers the trace of lot {id} of the session as the page
// and the CSV show it.
func (s *server) honeyTraceOf(r *http.Request, sess *session.Session) (ui.HoneyTrace, error) {
	t, err := s.Store.Trace(r.Context(), s.actor(r, sess), r.PathValue("id"))
	if err != nil {
		return ui.HoneyTrace{}, err
	}
	return ui.HoneyTrace{LotTrace: t, WindowDays: store.TraceWindowDays, Created: s.Now(), Location: s.Store.Location()}, nil
}

// printHoneyTrace is GET /api/honey/lots/{id}/trace/print: the trace as a
// page to print.
func (s *server) printHoneyTrace(w http.ResponseWriter, r *http.Request, sess *session.Session) {
	t, err := s.honeyTraceOf(r, sess)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if err := ui.RenderHoneyTrace(w, r, t); err != nil {
		s.fail(w, r, err)
	}
}

// honeyTraceCSV is GET /api/honey/lots/{id}/trace/csv: the trace as CSV.
func (s *server) honeyTraceCSV(w http.ResponseWriter, r *http.Request, sess *session.Session) {
	t, err := s.honeyTraceOf(r, sess)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if err := ui.WriteHoneyTraceCSV(w, r, t); err != nil {
		s.fail(w, r, err)
	}
}
