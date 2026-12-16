package api

import (
	"math"
	"net/http"
	"strconv"
	"time"

	"github.com/vereinos/vereinos/modules/imkerei/internal/session"
	"github.com/vereinos/vereinos/modules/imkerei/internal/store"
	"github.com/vereinos/vereinos/modules/imkerei/internal/ui"
)

// yearFiguresJSON are the figures of a year report; kg are rounded to
// grams.
type yearFiguresJSON struct {
	HoneyKg       float64 `json:"honeyKg"`
	FeedKg        float64 `json:"feedKg"`
	FeedUnweighed int     `json:"feedUnweighed"`
	Treatments    int     `json:"treatments"`
	Inspections   int     `json:"inspections"`
	Wintered      int     `json:"wintered"`
	Overwintered  int     `json:"overwintered"`
	Losses        int     `json:"losses"`
	Active        int     `json:"active"`
}

type yearHiveJSON struct {
	HiveID     string `json:"hiveId"`
	Name       string `json:"name"`
	ApiaryName string `json:"apiaryName"`
	yearFiguresJSON
}

type apiaryAmountJSON struct {
	ApiaryID *string  `json:"apiaryId"`
	Name     string   `json:"name"`
	Kg       *float64 `json:"kg,omitempty"`
	Count    *int     `json:"count,omitempty"`
}

// yearReportJSON is the year report; days are YYYY-MM-DD in the time
// zone of the club.
type yearReportJSON struct {
	Basis          string             `json:"basis"`
	Year           int                `json:"year"`
	From           string             `json:"from"`
	To             string             `json:"to"`
	WinterStart    string             `json:"winterStart"`
	WinterEnd      string             `json:"winterEnd"`
	Cutoff         string             `json:"cutoff"`
	Total          yearFiguresJSON    `json:"total"`
	HoneyByApiary  []apiaryAmountJSON `json:"honeyByApiary"`
	ActiveByApiary []apiaryAmountJSON `json:"activeByApiary"`
	Hives          []yearHiveJSON     `json:"hives"`
}

func grams(kg float64) float64 { return math.Round(kg*1000) / 1000 }

func yearFiguresOut(f store.YearFigures) yearFiguresJSON {
	return yearFiguresJSON{
		HoneyKg: grams(f.HoneyKg), FeedKg: grams(f.FeedKg), FeedUnweighed: f.FeedUnweighed, Treatments: f.Treatments,
		Inspections: f.Inspections, Wintered: f.Wintered, Overwintered: f.Overwintered, Losses: f.Losses, Active: f.Active,
	}
}

func yearReportOut(r store.YearReport, loc *time.Location) yearReportJSON {
	day := func(t time.Time) string { return t.In(loc).Format("2006-01-02") }
	out := yearReportJSON{
		Basis: r.Basis, Year: r.Year, From: day(r.From), To: day(r.To), WinterStart: day(r.WinterStart), WinterEnd: day(r.WinterEnd),
		Cutoff: day(r.Cutoff), Total: yearFiguresOut(r.Total), HoneyByApiary: []apiaryAmountJSON{}, ActiveByApiary: []apiaryAmountJSON{},
		Hives: make([]yearHiveJSON, 0, len(r.Hives)),
	}
	for _, a := range r.HoneyByApiary {
		kg := grams(a.Kg)
		out.HoneyByApiary = append(out.HoneyByApiary, apiaryAmountJSON{ApiaryID: a.ApiaryID, Name: a.Name, Kg: &kg})
	}
	for _, a := range r.ActiveByApiary {
		n := a.Count
		out.ActiveByApiary = append(out.ActiveByApiary, apiaryAmountJSON{ApiaryID: a.ApiaryID, Name: a.Name, Count: &n})
	}
	for _, h := range r.Hives {
		out.Hives = append(out.Hives, yearHiveJSON{HiveID: h.HiveID, Name: h.Name, ApiaryName: h.ApiaryName, yearFiguresJSON: yearFiguresOut(h.YearFigures)})
	}
	return out
}

// yearReportOf reads basis (calendar by default), year (four digits from
// firstRecordYear to the current year) and cutoff (YYYY-MM-DD, 1 January
// of year by default) and returns the year report of the own apiaries of
// the session: shares never count.
func (s *server) yearReportOf(r *http.Request, sess *session.Session) (store.YearReport, error) {
	q := r.URL.Query()
	basis := q.Get("basis")
	if basis == "" {
		basis = store.BasisCalendar
	}
	if basis != store.BasisCalendar && basis != store.BasisBeeYear {
		return store.YearReport{}, badRequest("basis must be calendar or beeyear")
	}
	loc := s.Store.Location()
	current := s.Now().In(loc).Year()
	v := q.Get("year")
	year, err := strconv.Atoi(v)
	if len(v) != 4 || err != nil || v[0] < '0' || v[0] > '9' || year < firstRecordYear || year > current {
		return store.YearReport{}, badRequest("year must be four digits from " + strconv.Itoa(firstRecordYear) + " to " + strconv.Itoa(current))
	}
	var cutoff time.Time
	if c := q.Get("cutoff"); c != "" {
		if len(c) != len("2006-01-02") {
			return store.YearReport{}, badRequest("cutoff must be a day (YYYY-MM-DD)")
		}
		if cutoff, err = parseLocalDay(c, loc); err != nil {
			return store.YearReport{}, badRequest("cutoff must be a day (YYYY-MM-DD)")
		}
	}
	p, err := store.NewYearPeriod(basis, year, cutoff, loc)
	if err != nil {
		return store.YearReport{}, err
	}
	return s.Store.YearReport(r.Context(), store.Owner(sess.Sub), p)
}

// yearReport is GET /api/reports/year.
func (s *server) yearReport(w http.ResponseWriter, r *http.Request, sess *session.Session) {
	rep, err := s.yearReportOf(r, sess)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, yearReportOut(rep, s.Store.Location()))
}

// printYearReport is GET /api/reports/year/print: the report as a page
// to print.
func (s *server) printYearReport(w http.ResponseWriter, r *http.Request, sess *session.Session) {
	rep, err := s.yearReportOf(r, sess)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if err := ui.RenderYearReport(w, r, ui.YearReport{YearReport: rep, Created: s.Now(), Location: s.Store.Location()}); err != nil {
		s.fail(w, r, err)
	}
}

// yearReportCSV is GET /api/reports/year/csv.
func (s *server) yearReportCSV(w http.ResponseWriter, r *http.Request, sess *session.Session) {
	rep, err := s.yearReportOf(r, sess)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if err := ui.WriteYearReportCSV(w, r, ui.YearReport{YearReport: rep, Created: s.Now(), Location: s.Store.Location()}); err != nil {
		s.fail(w, r, err)
	}
}
