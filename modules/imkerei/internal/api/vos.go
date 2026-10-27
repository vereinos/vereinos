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
	// Members are the shares of the apiary, without the subjects of the
	// helpers: they are data of others.
	Members []shareExportJSON `json:"members"`
	// BatchInspections and QuickChecks are those of the apiary, oldest
	// first.
	BatchInspections []batchExportJSON      `json:"batchInspections"`
	QuickChecks      []quickCheckExportJSON `json:"quickChecks"`
}

// batchExportJSON is a batch inspection with its queue as stored.
type batchExportJSON struct {
	ID          string                `json:"id"`
	Name        string                `json:"name"`
	Status      string                `json:"status"`
	StartedAt   *string               `json:"startedAt"`
	CompletedAt *string               `json:"completedAt"`
	CreatedAt   string                `json:"createdAt"`
	UpdatedAt   string                `json:"updatedAt"`
	Hives       []batchHiveExportJSON `json:"hives"`
}

type batchHiveExportJSON struct {
	ID           string  `json:"id"`
	HiveID       string  `json:"hiveId"`
	Order        int     `json:"order"`
	Status       string  `json:"status"`
	InspectionID *string `json:"inspectionId"`
	CompletedAt  *string `json:"completedAt"`
	SkippedCount int     `json:"skippedCount"`
}

// quickCheckExportJSON is a quick check with every stored field; instead
// of the subject of its creator it tells whether the subject of the
// export created it.
type quickCheckExportJSON struct {
	ID               string   `json:"id"`
	HiveID           *string  `json:"hiveId"`
	Date             string   `json:"date"`
	Note             *string  `json:"note"`
	Tags             []string `json:"tags"`
	CreatedBySubject bool     `json:"createdBySubject"`
	CreatedAt        string   `json:"createdAt"`
	UpdatedAt        string   `json:"updatedAt"`
}

// authoredQuickCheckJSON is a quick check the subject created at an
// apiary of someone else: the link only, the content belongs to the
// keeper.
type authoredQuickCheckJSON struct {
	ID       string  `json:"id"`
	ApiaryID string  `json:"apiaryId"`
	HiveID   *string `json:"hiveId"`
	Date     string  `json:"date"`
}

func batchExportOut(b store.Batch) batchExportJSON {
	j := batchOut(b)
	out := batchExportJSON{
		ID: j.ID, Name: j.Name, Status: j.Status, StartedAt: j.StartedAt, CompletedAt: j.CompletedAt, CreatedAt: j.CreatedAt,
		UpdatedAt: j.UpdatedAt, Hives: make([]batchHiveExportJSON, 0, len(j.Hives)),
	}
	for _, h := range j.Hives {
		out.Hives = append(out.Hives, batchHiveExportJSON{
			ID: h.ID, HiveID: h.HiveID, Order: h.Order, Status: h.Status, InspectionID: h.InspectionID,
			CompletedAt: h.CompletedAt, SkippedCount: h.SkippedCount,
		})
	}
	return out
}

type shareExportJSON struct {
	Role     string `json:"role"`
	Status   string `json:"status"`
	JoinedAt string `json:"joinedAt"`
}

// membershipExportJSON is a share of an apiary of someone else with the
// subject. missingSince is set while the subject is not in the directory.
type membershipExportJSON struct {
	ApiaryID     string  `json:"apiaryId"`
	Role         string  `json:"role"`
	Status       string  `json:"status"`
	JoinedAt     string  `json:"joinedAt"`
	MissingSince *string `json:"missingSince"`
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
	// ParentHiveID is the mother the hive was split from.
	ParentHiveID *string   `json:"parentHiveId"`
	CreatedAt    string    `json:"createdAt"`
	UpdatedAt    string    `json:"updatedAt"`
	Boxes        []boxJSON `json:"boxes"`
	// Inspections are the stockkarte of the hive, oldest first.
	Inspections []inspectionExportJSON `json:"inspections"`
	// Actions are all actions of the hive, those at inspections too,
	// oldest first.
	Actions []actionExportJSON `json:"actions"`
}

// actionExportJSON is an action with every stored field, its details as
// stored (not converted). Instead of the subject of its creator it tells
// whether the subject of the export created it.
type actionExportJSON struct {
	ID               string  `json:"id"`
	InspectionID     *string `json:"inspectionId"`
	Date             string  `json:"date"`
	Type             string  `json:"type"`
	Notes            *string `json:"notes"`
	Details          any     `json:"details"`
	CreatedBySubject bool    `json:"createdBySubject"`
	CreatedAt        string  `json:"createdAt"`
	UpdatedAt        string  `json:"updatedAt"`
}

// authoredActionJSON is an action the subject created at an apiary of
// someone else: the link only, the content belongs to the keeper.
type authoredActionJSON struct {
	ID           string  `json:"id"`
	ApiaryID     string  `json:"apiaryId"`
	HiveID       string  `json:"hiveId"`
	InspectionID *string `json:"inspectionId"`
	Date         string  `json:"date"`
	Type         string  `json:"type"`
}

// inspectionExportJSON is an inspection with every stored field. Instead
// of the subject of its creator it tells whether the subject of the export
// created it: other creators are data of others.
type inspectionExportJSON struct {
	ID                string           `json:"id"`
	Date              string           `json:"date"`
	IsAllDay          bool             `json:"isAllDay"`
	Temperature       *float64         `json:"temperature"`
	WeatherConditions *string          `json:"weatherConditions"`
	Notes             *string          `json:"notes"`
	Status            string           `json:"status"`
	Observations      observationsJSON `json:"observations"`
	Score             scoreInput       `json:"score"`
	CreatedBySubject  bool             `json:"createdBySubject"`
	CreatedAt         string           `json:"createdAt"`
	UpdatedAt         string           `json:"updatedAt"`
}

// authoredJSON is an inspection the subject created at an apiary of
// someone else: the link only, the content belongs to the keeper.
type authoredJSON struct {
	ID       string `json:"id"`
	ApiaryID string `json:"apiaryId"`
	HiveID   string `json:"hiveId"`
	Date     string `json:"date"`
	Status   string `json:"status"`
}

// export is GET /vos/export?subject=: everything stored for the subject,
// its own apiaries with hives, boxes, inspections, actions, batch
// inspections and quick checks, its shares of apiaries of others and the
// inspections, actions and quick checks it created there.
// An unknown subject gets the same form with empty lists.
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
		Module              string                   `json:"module"`
		Apiaries            []apiaryExportJSON       `json:"apiaries"`
		Memberships         []membershipExportJSON   `json:"memberships"`
		AuthoredInspections []authoredJSON           `json:"authoredInspections"`
		AuthoredActions     []authoredActionJSON     `json:"authoredActions"`
		AuthoredQuickChecks []authoredQuickCheckJSON `json:"authoredQuickChecks"`
		// AuthorMissingSince is set while the subject, as the creator of
		// inspections, actions or quick checks at apiaries of others, is
		// not in the directory.
		AuthorMissingSince *string `json:"authorMissingSince"`
	}{
		Module:              s.ModuleID,
		Apiaries:            make([]apiaryExportJSON, 0, len(data.Apiaries)),
		Memberships:         make([]membershipExportJSON, 0, len(data.Memberships)),
		AuthoredInspections: make([]authoredJSON, 0, len(data.Authored)),
		AuthoredActions:     make([]authoredActionJSON, 0, len(data.AuthoredActions)),
		AuthoredQuickChecks: make([]authoredQuickCheckJSON, 0, len(data.AuthoredQuickChecks)),
	}
	for _, a := range data.Apiaries {
		e := apiaryExportJSON{
			ID: a.ID, Name: a.Name, Location: a.Location, Latitude: a.Latitude, Longitude: a.Longitude,
			Settings:  apiarySettingsJSON{InspectionType: a.InspectionType},
			CreatedAt: store.FormatTime(a.CreatedAt), UpdatedAt: store.FormatTime(a.UpdatedAt),
			Hives:            make([]hiveExportJSON, 0, len(a.Hives)),
			Members:          make([]shareExportJSON, 0, len(a.Members)),
			BatchInspections: make([]batchExportJSON, 0, len(a.Batches)),
			QuickChecks:      make([]quickCheckExportJSON, 0, len(a.QuickChecks)),
		}
		for _, b := range a.Batches {
			e.BatchInspections = append(e.BatchInspections, batchExportOut(b))
		}
		for _, c := range a.QuickChecks {
			e.QuickChecks = append(e.QuickChecks, quickCheckExportJSON{
				ID: c.ID, HiveID: c.HiveID, Date: store.FormatTime(c.Date), Note: c.Note, Tags: c.Tags,
				CreatedBySubject: c.CreatedBy != nil && *c.CreatedBy == sub,
				CreatedAt:        store.FormatTime(c.CreatedAt), UpdatedAt: store.FormatTime(c.UpdatedAt),
			})
		}
		for _, h := range a.Hives {
			he := hiveExportJSON{
				ID: h.ID, Name: h.Name, Notes: h.Notes, Status: h.Status, PositionRow: h.PositionRow, PositionCol: h.PositionCol,
				Settings: h.Settings, ParentHiveID: h.ParentHiveID, CreatedAt: store.FormatTime(h.CreatedAt), UpdatedAt: store.FormatTime(h.UpdatedAt),
				Boxes: boxesOut(h.Boxes, false), Inspections: make([]inspectionExportJSON, 0, len(h.Inspections)),
				Actions: make([]actionExportJSON, 0, len(h.Actions)),
			}
			if h.InstallationDate != nil {
				d := store.FormatTime(*h.InstallationDate)
				he.InstallationDate = &d
			}
			for _, in := range h.Inspections {
				he.Inspections = append(he.Inspections, inspectionExportJSON{
					ID: in.ID, Date: store.FormatTime(in.Date), IsAllDay: in.IsAllDay, Temperature: in.Temperature,
					WeatherConditions: in.WeatherConditions, Notes: in.Notes, Status: in.Status,
					Observations: observationsOut(in.Observations),
					Score: scoreInput{
						OverallScore: in.Scores.Overall, PopulationScore: in.Scores.Population,
						StoresScore: in.Scores.Stores, QueenScore: in.Scores.Queen,
					},
					CreatedBySubject: in.CreatedBy != nil && *in.CreatedBy == sub,
					CreatedAt:        store.FormatTime(in.CreatedAt), UpdatedAt: store.FormatTime(in.UpdatedAt),
				})
			}
			for _, a := range h.Actions {
				typ, details := actionDetailsOut(a, false)
				he.Actions = append(he.Actions, actionExportJSON{
					ID: a.ID, InspectionID: a.InspectionID, Date: store.FormatTime(a.Date), Type: typ, Notes: a.Notes, Details: details,
					CreatedBySubject: a.CreatedBy != nil && *a.CreatedBy == sub,
					CreatedAt:        store.FormatTime(a.CreatedAt), UpdatedAt: store.FormatTime(a.UpdatedAt),
				})
			}
			e.Hives = append(e.Hives, he)
		}
		for _, m := range a.Members {
			e.Members = append(e.Members, shareExportJSON{Role: string(m.Role), Status: m.Status, JoinedAt: store.FormatTime(m.JoinedAt)})
		}
		out.Apiaries = append(out.Apiaries, e)
	}
	for _, m := range data.Memberships {
		me := membershipExportJSON{ApiaryID: m.ApiaryID, Role: string(m.Role), Status: m.Status, JoinedAt: store.FormatTime(m.JoinedAt)}
		if m.MissingSince != nil {
			t := store.FormatTime(*m.MissingSince)
			me.MissingSince = &t
		}
		out.Memberships = append(out.Memberships, me)
	}
	for _, a := range data.Authored {
		out.AuthoredInspections = append(out.AuthoredInspections, authoredJSON{
			ID: a.ID, ApiaryID: a.ApiaryID, HiveID: a.HiveID, Date: store.FormatTime(a.Date), Status: a.Status,
		})
	}
	for _, a := range data.AuthoredActions {
		out.AuthoredActions = append(out.AuthoredActions, authoredActionJSON{
			ID: a.ID, ApiaryID: a.ApiaryID, HiveID: a.HiveID, InspectionID: a.InspectionID, Date: store.FormatTime(a.Date), Type: a.Type,
		})
	}
	for _, c := range data.AuthoredQuickChecks {
		out.AuthoredQuickChecks = append(out.AuthoredQuickChecks, authoredQuickCheckJSON{
			ID: c.ID, ApiaryID: c.ApiaryID, HiveID: c.HiveID, Date: store.FormatTime(c.Date),
		})
	}
	if data.AuthorMissingSince != nil {
		t := store.FormatTime(*data.AuthorMissingSince)
		out.AuthorMissingSince = &t
	}
	writeJSON(w, http.StatusOK, out)
}

// erase is POST /vos/erase?subject=: deletes every apiary of the subject
// with its hives, boxes, inspections, actions, batch inspections, quick
// checks and shares, its shares of apiaries of others and its link as the
// creator of inspections, actions and quick checks there, and ends the
// subject's sessions. It is idempotent and always answers the same.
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
	withAction = i18n{
		De: "Mit der Aktion: einzeln, mit der Durchsicht, dem Volk, dem Stand oder /vos/erase der Halterin oder des Halters",
		En: "With the action: on its own, with the inspection, the hive, the apiary or /vos/erase of the keeper",
	}
	keeperAndHelpers = i18n{
		De: "Die Halterin oder der Halter und die von ihr oder ihm freigegebenen Helfer (Vereinsmitglieder); Auskunft über den Kern (/vos/export)",
		En: "The keeper and the helpers the keeper shared the apiary with (members of the club); access requests through the core (/vos/export)",
	}
	processing = []record{
		{
			ID: "apiaries", Storage: "apiaries", Purpose: beekeeping, Subjects: members, LegalBasis: contract, Retention: untilDeleted, Recipients: keeperAndHelpers,
			Categories: i18n{
				De: "Pseudonyme Kennung der Halterin oder des Halters (je Modul), Name und Ort des Stands, Koordinaten (oft der Wohnort), Einstellungen, Zeitstempel",
				En: "Pseudonymous identifier of the keeper (per module), name and place of the apiary, coordinates (often the home address), settings, timestamps",
			},
		},
		{
			ID: "hives", Storage: "hives", Purpose: beekeeping, Subjects: members, LegalBasis: contract, Retention: untilDeleted, Recipients: keeperAndHelpers,
			Categories: i18n{
				De: "Völker eines Stands: Name, Notizen (Freitext), Aufstellungsdatum, Status, Position, Einstellungen, Zeitstempel",
				En: "Hives of an apiary: name, notes (free text), installation date, status, position, settings, timestamps",
			},
		},
		{
			ID: "boxes", Storage: "boxes", Purpose: beekeeping, Subjects: members, LegalBasis: contract, Retention: untilDeleted, Recipients: keeperAndHelpers,
			Categories: i18n{
				De: "Zargen eines Volks: Position, Rähmchenzahl, Absperrgitter, Art, Bauform, Rähmchenmaß, Farbe, Zeitpunkt des Aufsetzens, Einwinterung; Personenbezug nur über den Stand",
				En: "Boxes of a hive: position, number of frames, queen excluder, type, variant, frame size, colour, time added, winterised; personal only through the apiary",
			},
		},
		{
			ID: "inspections", Storage: "inspections", Purpose: beekeeping, Subjects: members, LegalBasis: contract, Recipients: keeperAndHelpers,
			Categories: i18n{
				De: "Durchsichten eines Volks (Stockkarte): Datum, Status, Temperatur, Wetter, Notizen (Freitext, kann Personenbezug enthalten), Bewertung (nur von Hand gesetzte Werte), Zeitstempel; pseudonyme Kennung (je Modul) der Person, die die Durchsicht angelegt hat, kein Name",
				En: "Inspections of a hive (hive record): date, status, temperature, weather, notes (free text, may hold personal data), scores (only those set by hand), timestamps; pseudonymous identifier (per module) of the person who created the inspection, no name",
			},
			Retention: i18n{
				De: "Bis die Halterin oder der Halter die Durchsicht löscht, das Volk oder der Stand endgültig gelöscht wird oder /vos/erase der Halterin oder des Halters läuft. Die Kennung der Verfasserin oder des Verfassers an fremden Ständen endet mit ihrem oder seinem /vos/erase (Austritt) oder 30 Tage nach dem Fehlen im Mitgliederverzeichnis, sobald keine Freigabe mehr besteht, auch nach Verlassen des Stands, Entfernen durch die Halterin oder den Halter oder Umzug des Volks; an eigenen Ständen mit dem /vos/erase. Notizen eines Helfers bleiben Teil der Stockkarte der Halterin oder des Halters; Berichtigung und Löschung über sie oder ihn",
				En: "Until the keeper deletes the inspection, the hive or the apiary is deleted for good, or /vos/erase of the keeper runs. The identifier of the creator at apiaries of others ends with the creator's /vos/erase (leaving the club) or 30 days after going missing from the member directory once no share is left, also after leaving the apiary, being removed by the keeper or a move of the hive; at own apiaries with the /vos/erase. Notes of a helper stay part of the keeper's hive record; correction and erasure through the keeper",
			},
		},
		{
			ID: "inspection_observations", Storage: "inspection_observations", Purpose: beekeeping, Subjects: members, LegalBasis: contract,
			Retention: untilDeleted, Recipients: keeperAndHelpers,
			Categories: i18n{
				De: "Beobachtungen einer Durchsicht als Typ und Wert: Stärke, Brut, Futter, Pollen, Weiselzellen, Rähmchenzahlen, Brutbild, Merkmale und Erinnerungen",
				En: "Observations of an inspection as type and value: strength, brood, stores, pollen, queen cells, frame counts, brood pattern, badges and reminders",
			},
		},
		{
			ID: "actions", Storage: "actions", Purpose: beekeeping, Subjects: members, LegalBasis: contract, Recipients: keeperAndHelpers,
			Categories: i18n{
				De: "Aktionen an einem Volk (Stockkarte), einzeln oder bei einer Durchsicht: Art, Datum, Notizen (Freitext, kann Personenbezug enthalten), Zeitstempel; pseudonyme Kennung (je Modul) der Person, die die Aktion angelegt hat, kein Name; Änderungen der Zargen ohne Kennung",
				En: "Actions at a hive (hive record), alone or at an inspection: type, date, notes (free text, may hold personal data), timestamps; pseudonymous identifier (per module) of the person who created the action, no name; changes of the boxes without identifier",
			},
			Retention: i18n{
				De: "Bis die Halterin oder der Halter die Aktion löscht, die Durchsicht, das Volk oder der Stand gelöscht wird oder /vos/erase der Halterin oder des Halters läuft. Die Kennung der Verfasserin oder des Verfassers an fremden Ständen endet wie bei Durchsichten mit ihrem oder seinem /vos/erase oder 30 Tage nach dem Fehlen im Mitgliederverzeichnis, sobald keine Freigabe mehr besteht; an eigenen Ständen mit dem /vos/erase. Notizen eines Helfers bleiben Teil der Stockkarte der Halterin oder des Halters; Berichtigung und Löschung über sie oder ihn",
				En: "Until the keeper deletes the action, the inspection, the hive or the apiary is deleted, or /vos/erase of the keeper runs. The identifier of the creator at apiaries of others ends, as for inspections, with the creator's /vos/erase or 30 days after going missing from the member directory once no share is left; at own apiaries with the /vos/erase. Notes of a helper stay part of the keeper's hive record; correction and erasure through the keeper",
			},
		},
		{
			ID: "feeding_actions", Storage: "feeding_actions", Purpose: beekeeping, Subjects: members, LegalBasis: contract,
			Retention: withAction, Recipients: keeperAndHelpers,
			Categories: i18n{
				De: "Fütterungen: Futtersorte (Freitext), Menge und Einheit, Konzentration (Freitext), Dichte, Zuckeranteil, berechnete Futter- und Zuckermasse, zugegebenes Wasser; Personenbezug nur über den Stand und die Freitexte",
				En: "Feedings: feed type (free text), amount and unit, concentration (free text), density, sugar content, derived feed and sugar mass, water added; personal only through the apiary and the free texts",
			},
		},
		{
			ID: "frame_actions", Storage: "frame_actions", Purpose: beekeeping, Subjects: members, LegalBasis: contract,
			Retention: withAction, Recipients: keeperAndHelpers,
			Categories: i18n{
				De: "Gegebene oder genommene Rähmchen (Anzahl); Personenbezug nur über den Stand",
				En: "Frames added or taken (count); personal only through the apiary",
			},
		},
		{
			ID: "box_configuration_actions", Storage: "box_configuration_actions", Purpose: beekeeping, Subjects: members, LegalBasis: contract,
			Retention: withAction, Recipients: keeperAndHelpers,
			Categories: i18n{
				De: "Protokoll der Zargen: hinzugefügte und entfernte Zargen und Rähmchen, Summen danach, Art und Rähmchenzahl jeder Zarge; Personenbezug nur über den Stand",
				En: "Log of the boxes: boxes and frames added and removed, totals afterwards, type and frame count of every box; personal only through the apiary",
			},
		},
		{
			ID: "maintenance_actions", Storage: "maintenance_actions", Purpose: beekeeping, Subjects: members, LegalBasis: contract,
			Retention: withAction, Recipients: keeperAndHelpers,
			Categories: i18n{
				De: "Pflege an Zarge, Boden oder Deckel: gereinigt oder ersetzt; Personenbezug nur über den Stand",
				En: "Care of box, bottom board or cover: cleaned or replaced; personal only through the apiary",
			},
		},
		{
			ID: "status_change_actions", Storage: "status_change_actions", Purpose: beekeeping, Subjects: members, LegalBasis: contract,
			Retention: withAction, Recipients: keeperAndHelpers,
			Categories: i18n{
				De: "Statuswechsel eines Volks: Status vorher und nachher als feste Codes (etwa eingegangen, verkauft); Personenbezug nur über den Stand",
				En: "Status changes of a hive: status before and after as fixed codes (such as dead, sold); personal only through the apiary",
			},
		},
		{
			ID: "split_actions", Storage: "split_actions", Purpose: beekeeping, Subjects: members, LegalBasis: contract,
			Retention: withAction, Recipients: keeperAndHelpers,
			Categories: i18n{
				De: "Ableger: Kennung der Teilung, Rolle (Muttervolk oder Ableger), das andere Volk, Zahl der umgebuchten Rähmchen, Verbleib der Königin als fester Code; Personenbezug nur über den Stand",
				En: "Splits: identifier of the split, role (mother or daughter), the other hive, number of frames moved, where the queen went as a fixed code; personal only through the apiary",
			},
		},
		{
			ID: "hives.parent_hive_id", Storage: "hives", Purpose: beekeeping, Subjects: members, LegalBasis: contract,
			Recipients: keeperAndHelpers,
			Categories: i18n{
				De: "Herkunft eines Volks: das Muttervolk, von dem es abgelegt wurde; Personenbezug nur über den Stand",
				En: "Origin of a hive: the mother it was split from; personal only through the apiary",
			},
			Retention: i18n{
				De: "Mit dem Volk; der Verweis endet, wenn das Muttervolk gelöscht wird",
				En: "With the hive; the link ends when the mother is deleted",
			},
		},
		{
			ID: "batch_inspections", Storage: "batch_inspections", Purpose: beekeeping, Subjects: members, LegalBasis: contract,
			Recipients: keeperAndHelpers,
			Categories: i18n{
				De: "Sammel-Durchsichten eines Stands (mehrere Völker nacheinander): Name (Freitext), Status, Beginn, Abschluss, Zeitstempel; keine Kennung der Person, die sie angelegt hat",
				En: "Batch inspections of an apiary (several hives in a row): name (free text), status, start, completion, timestamps; no identifier of the person who created them",
			},
			Retention: i18n{
				De: "Bis die Halterin, der Halter oder ein Helfer mit Schreibrecht die Sammel-Durchsicht löscht (in jedem Status), der Stand gelöscht wird oder /vos/erase der Halterin oder des Halters läuft; die damit angelegten Durchsichten bleiben",
				En: "Until the keeper or a helper who may write deletes the batch inspection (in any status), the apiary is deleted, or /vos/erase of the keeper runs; the inspections made with it stay",
			},
		},
		{
			ID: "batch_inspection_hives", Storage: "batch_inspection_hives", Purpose: beekeeping, Subjects: members, LegalBasis: contract,
			Recipients: keeperAndHelpers,
			Categories: i18n{
				De: "Warteschlange einer Sammel-Durchsicht: Volk, Reihenfolge, Status, zugehörige Durchsicht, Zeitpunkt der Erledigung, Zahl der Überspringungen; Personenbezug nur über den Stand",
				En: "Queue of a batch inspection: hive, order, status, the inspection made, time of completion, number of skips; personal only through the apiary",
			},
			Retention: i18n{
				De: "Mit der Sammel-Durchsicht oder dem Volk; die Verknüpfung zur Durchsicht endet mit deren Löschung",
				En: "With the batch inspection or the hive; the link to the inspection ends when it is deleted",
			},
		},
		{
			ID: "quick_checks", Storage: "quick_checks", Purpose: beekeeping, Subjects: members, LegalBasis: contract,
			Recipients: keeperAndHelpers,
			Categories: i18n{
				De: "Schnellkontrollen an einem Stand oder Volk: Datum, Notiz (Freitext, kann Personenbezug enthalten), Merkmale und Erinnerungen als feste Codes, Zeitstempel; pseudonyme Kennung (je Modul) der Person, die sie angelegt hat, kein Name",
				En: "Quick checks at an apiary or hive: date, note (free text, may hold personal data), badges and reminders as fixed codes, timestamps; pseudonymous identifier (per module) of the person who created them, no name",
			},
			Retention: i18n{
				De: "Bis die Schnellkontrolle einzeln, mit dem Volk oder dem Stand gelöscht wird oder /vos/erase der Halterin oder des Halters läuft. Die Kennung der Verfasserin oder des Verfassers an fremden Ständen endet wie bei Durchsichten mit ihrem oder seinem /vos/erase oder 30 Tage nach dem Fehlen im Mitgliederverzeichnis, sobald keine Freigabe mehr besteht; an eigenen Ständen mit dem /vos/erase. Notizen eines Helfers gehören zur Stockkarte der Halterin oder des Halters",
				En: "Until the quick check is deleted on its own, with the hive or the apiary, or /vos/erase of the keeper runs. The identifier of the creator at apiaries of others ends, as for inspections, with the creator's /vos/erase or 30 days after going missing from the member directory once no share is left; at own apiaries with the /vos/erase. Notes of a helper belong to the keeper's hive record",
			},
		},
		{
			ID: "apiary_members", Storage: "apiary_members", Subjects: members, LegalBasis: contract,
			Purpose: i18n{
				De: "Freigabe eines Stands an Helfer: Wer einen fremden Stand sehen (VIEWER) oder seine Völker pflegen (EDITOR) darf",
				En: "Sharing an apiary with helpers: who may see an apiary of someone else (VIEWER) or keep its hives (EDITOR)",
			},
			Categories: i18n{
				De: "Pseudonyme Kennung des Helfers (je Modul), Stand, Rolle, Status, Zeitpunkt der Freigabe, Zeitpunkt des Fehlens im Mitgliederverzeichnis; kein Name, keine E-Mail",
				En: "Pseudonymous identifier of the helper (per module), apiary, role, status, time of sharing, time the helper went missing from the member directory; no name, no e-mail",
			},
			Retention: i18n{
				De: "Bis die Halterin oder der Halter die Freigabe entfernt, der Helfer den Stand verlässt, der Stand gelöscht wird oder /vos/erase läuft (sofort); 30 Tage, nachdem das Konto im Mitgliederverzeichnis fehlt (die Freigabe wirkt ab dem Fehlen nicht mehr)",
				En: "Until the keeper removes the share, the helper leaves the apiary, the apiary is deleted or /vos/erase runs (at once); 30 days after the account went missing from the member directory (the share stops working when it goes missing)",
			},
			Recipients: i18n{
				De: "Die Halterin oder der Halter des Stands; der Helfer über /vos/export",
				En: "The keeper of the apiary; the helper through /vos/export",
			},
		},
		{
			ID: "missing_authors", Storage: "missing_authors", Subjects: members, LegalBasis: contract,
			Purpose: i18n{
				De: "Frist für die Verfasser-Kennung: Seit wann eine Person, die an fremden Ständen Durchsichten, Aktionen oder Schnellkontrollen angelegt hat, im Mitgliederverzeichnis fehlt, damit ihre Kennung nach 30 Tagen gelöscht wird",
				En: "Deadline for the creator identifier: since when a person who created inspections, actions or quick checks at apiaries of others is missing from the member directory, so that the identifier is deleted after 30 days",
			},
			Categories: i18n{
				De: "Pseudonyme Kennung (je Modul) und Zeitpunkt des Fehlens im Mitgliederverzeichnis; kein Name",
				En: "Pseudonymous identifier (per module) and the time it went missing from the member directory; no name",
			},
			Retention: i18n{
				De: "Bis die Person wieder im Mitgliederverzeichnis steht, ihre Kennung nach 30 Tagen von den Durchsichten, Aktionen und Schnellkontrollen gelöst ist, keine Durchsicht, Aktion oder Schnellkontrolle an einem fremden Stand mehr auf sie verweist oder /vos/erase läuft",
				En: "Until the person is back in the member directory, the identifier is removed from the inspections, actions and quick checks after 30 days, no inspection, action or quick check at an apiary of others refers to it any more, or /vos/erase runs",
			},
			Recipients: i18n{
				De: "Niemand; die Person selbst über /vos/export",
				En: "Nobody; the person itself through /vos/export",
			},
		},
		{
			ID: "directory", Storage: "memory", LegalBasis: contract,
			Subjects: i18n{
				De: "Alle Konten des Vereins, die sich gerade anmelden können",
				En: "All accounts of the club that can sign in right now",
			},
			Purpose: i18n{
				De: "Helfer zur Auswahl anbieten, Namen der Helfer anzeigen, Freigaben ausgeschiedener Konten beenden (Mitgliederverzeichnis des Kerns)",
				En: "Offering helpers to choose, showing the names of helpers, ending shares of accounts that left (member directory of the core)",
			},
			Categories: i18n{
				De: "Pseudonyme Kennung (je Modul) und Anzeigename aller aktiven Konten, nur im Arbeitsspeicher",
				En: "Pseudonymous identifier (per module) and display name of every active account, in memory only",
			},
			Retention: i18n{
				De: "Bis zum nächsten Abruf; scheitern Abrufe, spätestens 16 Minuten nach dem letzten erfolgreichen, bei Ablehnung durch den Kern (401/403) oder Neustart sofort; nie in der Datenbank",
				En: "Until the next fetch; if fetches fail, at most 16 minutes after the last successful one, at once when the core refuses (401/403) or on restart; never in the database",
			},
			Recipients: i18n{
				De: "Mitglieder mit dem Recht imkerei.staende.schreiben (Auswahl beim Freigeben); Halterinnen und Halter (Namen ihrer Helfer)",
				En: "Members with the right imkerei.staende.schreiben (the choice when sharing); keepers (the names of their helpers)",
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
