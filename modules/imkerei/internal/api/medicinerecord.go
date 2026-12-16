package api

import (
	"net/http"
	"strconv"
	"time"

	"github.com/vereinos/vereinos/modules/imkerei/internal/session"
	"github.com/vereinos/vereinos/modules/imkerei/internal/ui"
)

// firstRecordYear is the first year the record can be printed for.
const firstRecordYear = 2000

// recordYear reads {year}: four digits from firstRecordYear to the
// current year in the time zone of the club.
func (s *server) recordYear(r *http.Request) (int, error) {
	v := r.PathValue("year")
	current := s.Now().In(s.Store.Location()).Year()
	year, err := strconv.Atoi(v)
	if len(v) != 4 || err != nil || v[0] < '0' || v[0] > '9' || year < firstRecordYear || year > current {
		return 0, badRequest("year must be four digits from " + strconv.Itoa(firstRecordYear) + " to " + strconv.Itoa(current))
	}
	return year, nil
}

// medicineRecordOf gathers the record of year of the session with its
// keeper data, as the page and the CSV show it.
func (s *server) medicineRecordOf(r *http.Request, sess *session.Session) (ui.MedicineRecord, error) {
	year, err := s.recordYear(r)
	if err != nil {
		return ui.MedicineRecord{}, err
	}
	loc := s.Store.Location()
	from := time.Date(year, 1, 1, 0, 0, 0, 0, loc)
	to := from.AddDate(1, 0, 0).Add(-time.Millisecond) // MedicineRecords is inclusive
	actor, au := s.reader(r, sess)
	rec, err := s.Store.MedicineRecords(r.Context(), actor, from, to)
	if err != nil {
		return ui.MedicineRecord{}, err
	}
	keeper, err := s.Store.KeeperProfile(r.Context(), sess.Sub)
	if err != nil {
		return ui.MedicineRecord{}, err
	}
	out := ui.MedicineRecord{Year: year, Acquisitions: rec.Acquisitions, Created: s.Now(), Location: loc}
	if keeper != nil {
		out.Keeper = ui.Keeper{Name: keeper.Name, Address: keeper.Address, RegistrationNumber: keeper.RegistrationNumber}
	}
	for _, d := range rec.Administrations {
		out.Administrations = append(out.Administrations, ui.Administration{Administration: d, By: au.name(sess.Sub, d.AdministeredBy)})
	}
	return out, nil
}

// printMedicineRecord is GET /api/inventory/medicine-records/{year}/print:
// the record of the calendar year in the time zone of the club as a page
// to print.
func (s *server) printMedicineRecord(w http.ResponseWriter, r *http.Request, sess *session.Session) {
	rec, err := s.medicineRecordOf(r, sess)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if err := ui.RenderMedicineRecord(w, r, rec); err != nil {
		s.fail(w, r, err)
	}
}

// medicineRecordCSV is GET /api/inventory/medicine-records/{year}/csv: the
// entries of the record of the calendar year in the time zone of the club
// as CSV.
func (s *server) medicineRecordCSV(w http.ResponseWriter, r *http.Request, sess *session.Session) {
	rec, err := s.medicineRecordOf(r, sess)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if err := ui.WriteMedicineRecordCSV(w, r, rec); err != nil {
		s.fail(w, r, err)
	}
}
