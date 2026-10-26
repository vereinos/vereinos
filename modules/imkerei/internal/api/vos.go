package api

import (
	"context"
	"net/http"
	"time"

	"codeberg.org/oerm/vereinos/modules/imkerei/internal/store"
)

// The endpoints /vos/* for the core. They run behind vosauth.CallGuard:
// nothing here is reached without a valid call token.

// maxSubjectLen bounds the subject of export and erase.
const maxSubjectLen = 256

// healthTimeout bounds the database check of /vos/health.
const healthTimeout = 2 * time.Second

func (s *server) health(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), healthTimeout)
	defer cancel()
	status, code := "ok", http.StatusOK
	if err := s.Store.Ping(ctx); err != nil {
		s.log.ErrorContext(r.Context(), "health: database does not answer", "err", err)
		status, code = "unavailable", http.StatusServiceUnavailable
	}
	writeJSON(w, code, map[string]string{"status": status, "version": s.Version})
}

// subject returns the one query parameter subject, or false after a 400.
func subject(w http.ResponseWriter, r *http.Request) (string, bool) {
	values := r.URL.Query()["subject"]
	if len(values) != 1 || values[0] == "" || len(values[0]) > maxSubjectLen {
		writeError(w, http.StatusBadRequest, "exactly one subject is required")
		return "", false
	}
	return values[0], true
}

type apiaryExportJSON struct {
	ID        string             `json:"id"`
	Name      string             `json:"name"`
	Location  *string            `json:"location"`
	Latitude  *float64           `json:"latitude"`
	Longitude *float64           `json:"longitude"`
	Settings  apiarySettingsJSON `json:"settings"`
	CreatedAt string             `json:"createdAt"`
	UpdatedAt string             `json:"updatedAt"`
	Hives     []hiveExportJSON   `json:"hives"`
}

type hiveExportJSON struct {
	ID               string             `json:"id"`
	Name             string             `json:"name"`
	Notes            string             `json:"notes"`
	InstallationDate *string            `json:"installationDate"`
	Status           string             `json:"status"`
	PositionRow      *int               `json:"positionRow"`
	PositionCol      *int               `json:"positionCol"`
	Settings         store.HiveSettings `json:"settings"`
	CreatedAt        string             `json:"createdAt"`
	UpdatedAt        string             `json:"updatedAt"`
}

// export is GET /vos/export?subject=: everything stored for the subject.
// An unknown subject gets the same form with an empty list.
func (s *server) export(w http.ResponseWriter, r *http.Request) {
	sub, ok := subject(w, r)
	if !ok {
		return
	}
	data, err := s.Store.Export(r.Context(), sub)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	out := struct {
		Module   string             `json:"module"`
		Apiaries []apiaryExportJSON `json:"apiaries"`
	}{Module: s.ModuleID, Apiaries: make([]apiaryExportJSON, 0, len(data))}
	for _, a := range data {
		e := apiaryExportJSON{
			ID: a.ID, Name: a.Name, Location: a.Location, Latitude: a.Latitude, Longitude: a.Longitude,
			Settings:  apiarySettingsJSON{InspectionType: a.InspectionType},
			CreatedAt: store.FormatTime(a.CreatedAt), UpdatedAt: store.FormatTime(a.UpdatedAt),
			Hives: make([]hiveExportJSON, 0, len(a.Hives)),
		}
		for _, h := range a.Hives {
			he := hiveExportJSON{
				ID: h.ID, Name: h.Name, Notes: h.Notes, Status: h.Status, PositionRow: h.PositionRow, PositionCol: h.PositionCol,
				Settings: h.Settings, CreatedAt: store.FormatTime(h.CreatedAt), UpdatedAt: store.FormatTime(h.UpdatedAt),
			}
			if h.InstallationDate != nil {
				d := store.FormatTime(*h.InstallationDate)
				he.InstallationDate = &d
			}
			e.Hives = append(e.Hives, he)
		}
		out.Apiaries = append(out.Apiaries, e)
	}
	writeJSON(w, http.StatusOK, out)
}

// erase is POST /vos/erase?subject=: deletes every apiary of the subject
// with its hives and ends the subject's sessions. It is idempotent and
// always answers the same.
func (s *server) erase(w http.ResponseWriter, r *http.Request) {
	sub, ok := subject(w, r)
	if !ok {
		return
	}
	// Sessions go first: an open tab must not write new data after the
	// rows are gone.
	if s.Sessions != nil {
		s.Sessions.DropSubject(sub)
	}
	if err := s.Store.Erase(r.Context(), sub); err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

// text in German and English.
type i18n struct {
	De string `json:"de"`
	En string `json:"en"`
}

// record is one processing of personal data, the contribution of the
// module to the record of processing activities (Art. 30 GDPR).
type record struct {
	ID string `json:"id"`
	// Storage is where the data lives: a table of the database, or
	// "memory" for data that is never written.
	Storage    string `json:"storage"`
	Purpose    i18n   `json:"purpose"`
	Categories i18n   `json:"data_categories"`
	Subjects   i18n   `json:"data_subjects"`
	LegalBasis i18n   `json:"legal_basis"`
	Retention  i18n   `json:"retention"`
	Recipients i18n   `json:"recipients"`
}

var (
	members = i18n{
		De: "Mitglieder des Vereins, die Bienen halten",
		En: "Members of the club who keep bees",
	}
	beekeeping = i18n{
		De: "Bestandsführung der eigenen Bienenhaltung",
		En: "Keeping records of one's own beekeeping",
	}
	contract = i18n{
		De: "Art. 6 Abs. 1 lit. b und f DSGVO (Leistung des Vereins für seine Mitglieder)",
		En: "Art. 6(1)(b) and (f) GDPR (service of the club for its members)",
	}
	untilDeleted = i18n{
		De: "Bis die Halterin oder der Halter die Daten löscht oder der Kern sie beim Austritt löscht (/vos/erase, Art. 17 DSGVO)",
		En: "Until the keeper deletes them or the core erases them when the member leaves (/vos/erase, Art. 17 GDPR)",
	}
	ownerOnly = i18n{
		De: "Nur die Halterin oder der Halter selbst; Auskunft über den Kern (/vos/export)",
		En: "Only the keeper; access requests through the core (/vos/export)",
	}
	processing = []record{
		{
			ID: "apiaries", Storage: "apiaries", Purpose: beekeeping, Subjects: members, LegalBasis: contract, Retention: untilDeleted, Recipients: ownerOnly,
			Categories: i18n{
				De: "Pseudonyme Kennung der Halterin oder des Halters (je Modul), Name und Ort des Stands, Koordinaten (oft der Wohnort), Einstellungen, Zeitstempel",
				En: "Pseudonymous identifier of the keeper (per module), name and place of the apiary, coordinates (often the home address), settings, timestamps",
			},
		},
		{
			ID: "hives", Storage: "hives", Purpose: beekeeping, Subjects: members, LegalBasis: contract, Retention: untilDeleted, Recipients: ownerOnly,
			Categories: i18n{
				De: "Völker eines Stands: Name, Notizen (Freitext), Aufstellungsdatum, Status, Position, Einstellungen, Zeitstempel",
				En: "Hives of an apiary: name, notes (free text), installation date, status, position, settings, timestamps",
			},
		},
		{
			ID: "sessions", Storage: "memory", Subjects: members, LegalBasis: contract,
			Purpose: i18n{
				De: "Anmeldung über den Kern (OIDC) und Prüfung der Rechte",
				En: "Sign-in through the core (OIDC) and checking rights",
			},
			Categories: i18n{
				De: "Pseudonyme Kennung, Anzeigename und Rechte des Kontos, nur im Arbeitsspeicher",
				En: "Pseudonymous identifier, display name and rights of the account, in memory only",
			},
			Retention: i18n{
				De: "Höchstens 60 Minuten, bei Abmeldung, Löschung (Austritt) oder Neustart sofort",
				En: "At most 60 minutes, at once on sign-out, erasure (leaving the club) or restart",
			},
			Recipients: i18n{De: "Niemand", En: "Nobody"},
		},
	}
)

// records is GET /vos/records.
func (s *server) records(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, struct {
		Module  string   `json:"module"`
		Records []record `json:"records"`
	}{s.ModuleID, processing})
}
