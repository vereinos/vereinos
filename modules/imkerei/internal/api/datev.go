package api

import (
	"bytes"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/vereinos/vereinos/modules/imkerei/internal/datev"
	"github.com/vereinos/vereinos/modules/imkerei/internal/session"
	"github.com/vereinos/vereinos/modules/imkerei/internal/store"
)

// HeaderSkipped tells how many sales without payment (gift, own use) the
// DATEV file leaves out.
const HeaderSkipped = "X-Imkerei-Skipped"

type datevAccountsJSON struct {
	Cash      string `json:"cash"`
	Bank      string `json:"bank"`
	Revenue0  string `json:"revenue0"`
	Revenue7  string `json:"revenue7"`
	Revenue19 string `json:"revenue19"`
}

func datevAccountsOut(a store.DatevAccounts) datevAccountsJSON {
	return datevAccountsJSON{a.Cash, a.Bank, a.Revenue0, a.Revenue7, a.Revenue19}
}

// datevSettingsJSON is the DATEV settings of a keeper with the defaults of
// her chart.
type datevSettingsJSON struct {
	Chart         string            `json:"chart"`
	Accounts      datevAccountsJSON `json:"accounts"`
	Defaults      datevAccountsJSON `json:"defaults"`
	AdvisorNumber *int              `json:"advisorNumber"`
	ClientNumber  *int              `json:"clientNumber"`
	Confirmed     bool              `json:"confirmed"`
	UpdatedAt     *string           `json:"updatedAt"`
}

func datevSettingsOut(x store.DatevSettings) datevSettingsJSON {
	return datevSettingsJSON{
		Chart: x.Chart, Accounts: datevAccountsOut(x.Accounts), Defaults: datevAccountsOut(store.DatevDefaults(x.Chart)),
		AdvisorNumber: x.AdvisorNumber, ClientNumber: x.ClientNumber, Confirmed: x.Confirmed, UpdatedAt: optTime(x.UpdatedAt),
	}
}

// getDatevSettings is GET /api/sales/datev/settings.
func (s *server) getDatevSettings(w http.ResponseWriter, r *http.Request, sess *session.Session) {
	x, err := s.Store.DatevSettings(r.Context(), s.actor(r, sess))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, datevSettingsOut(x))
}

// putDatevSettings is PUT /api/sales/datev/settings: chart and confirmed
// are required; accounts missing keep theirs, advisorNumber and
// clientNumber missing or null are empty. A new chart puts the accounts
// back to its defaults (the store).
func (s *server) putDatevSettings(w http.ResponseWriter, r *http.Request, sess *session.Session) {
	var in struct {
		Chart    *string `json:"chart"`
		Accounts *struct {
			Cash      *string `json:"cash"`
			Bank      *string `json:"bank"`
			Revenue0  *string `json:"revenue0"`
			Revenue7  *string `json:"revenue7"`
			Revenue19 *string `json:"revenue19"`
		} `json:"accounts"`
		AdvisorNumber *int  `json:"advisorNumber"`
		ClientNumber  *int  `json:"clientNumber"`
		Confirmed     *bool `json:"confirmed"`
	}
	if err := decode(r, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	if in.Chart == nil || in.Confirmed == nil {
		s.fail(w, r, badRequest("chart and confirmed are required"))
		return
	}
	actor := s.actor(r, sess)
	x, err := s.Store.DatevSettings(r.Context(), actor)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	x.Chart, x.Confirmed, x.AdvisorNumber, x.ClientNumber = *in.Chart, *in.Confirmed, in.AdvisorNumber, in.ClientNumber
	if a := in.Accounts; a != nil {
		for _, f := range []struct {
			src *string
			dst *string
		}{{a.Cash, &x.Accounts.Cash}, {a.Bank, &x.Accounts.Bank}, {a.Revenue0, &x.Accounts.Revenue0}, {a.Revenue7, &x.Accounts.Revenue7},
			{a.Revenue19, &x.Accounts.Revenue19}} {
			if f.src != nil {
				*f.dst = strings.TrimSpace(*f.src)
			}
		}
	}
	x, err = s.Store.PutDatevSettings(r.Context(), actor, x)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, datevSettingsOut(x))
}

// datevRatesOut is the 400 of sales with a tax rate the export has no
// account for: the UI names their receipts.
type datevRatesOut struct {
	apiError
	Receipts []string `json:"receipts"`
}

// salesDatev is GET /api/sales/datev?from=&to=: the sales of the period
// as DATEV booking batch. The period lies in one calendar year: DATEV
// takes one batch per fiscal year, which is taken to be the calendar year.
func (s *server) salesDatev(w http.ResponseWriter, r *http.Request, sess *session.Session) {
	from, to, err := s.salePeriod(r)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	loc := s.Store.Location()
	lf, lt := from.In(loc), to.In(loc)
	if lf.Year() != lt.Year() {
		s.fail(w, r, badRequest("the period of the DATEV export must lie in one calendar year"))
		return
	}
	actor := s.actor(r, sess)
	settings, err := s.Store.DatevSettings(r.Context(), actor)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	list, _, err := s.Store.Sales(r.Context(), actor, &from, &to, 0)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	bookings, skipped, err := datev.Bookings(list, settings.Accounts, loc)
	var rates *datev.RateError
	if errors.As(err, &rates) {
		writeJSON(w, http.StatusBadRequest, datevRatesOut{
			apiError: apiError{StatusCode: http.StatusBadRequest, Message: rates.Error(), Error: http.StatusText(http.StatusBadRequest)},
			Receipts: rates.Receipts,
		})
		return
	}
	if err != nil {
		s.fail(w, r, err)
		return
	}
	h := datev.Header{
		Created: s.Now().In(loc), AdvisorNumber: settings.AdvisorNumber, ClientNumber: settings.ClientNumber,
		FiscalYearStart: time.Date(lf.Year(), 1, 1, 0, 0, 0, 0, loc), From: lf, To: lt, Chart: strings.TrimPrefix(settings.Chart, "SKR"),
	}
	var buf bytes.Buffer
	if err := datev.Write(&buf, h, bookings); err != nil {
		s.fail(w, r, err)
		return
	}
	hd := w.Header()
	hd.Set("Content-Type", "text/csv; charset=windows-1252")
	hd.Set("Content-Disposition", `attachment; filename="EXTF_Buchungsstapel_`+lf.Format(time.DateOnly)+"_"+lt.Format(time.DateOnly)+`.csv"`)
	hd.Set(HeaderSkipped, strconv.Itoa(skipped))
	hd.Set("X-Content-Type-Options", "nosniff")
	hd.Set("Content-Security-Policy", "default-src 'none'")
	hd.Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(buf.Bytes())
}
