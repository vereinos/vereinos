// Package vos serves the mandatory endpoints /vos/health, /vos/export,
// /vos/erase and /vos/records, plus /vos/export/files/{id} for the
// content of a file (a first proposal until sdk/ has a contract). Only
// the core calls them, each time with a
// call token (sdk/pflicht-endpunkte.md) that is checked before anything
// else; every other request to /vos gets the one 401 answer of the SDK.
package vos

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"codeberg.org/oerm/vereinos/modules/chat/internal/counter"
	"codeberg.org/oerm/vereinos/modules/chat/internal/events"
	"codeberg.org/oerm/vereinos/modules/chat/internal/files"
	"codeberg.org/oerm/vereinos/modules/chat/internal/store"
	"codeberg.org/oerm/vereinos/modules/chat/internal/vostoken"
)

// Store is what the endpoints need of the database (*store.Store).
type Store interface {
	Ping(ctx context.Context) error
	Export(ctx context.Context, subject string) (store.Export, error)
	Erase(ctx context.Context, subject string, now time.Time) (store.Erasure, error)
	ExportFile(ctx context.Context, subject string, id int64) (store.File, error)
	Checkpoint(ctx context.Context) error
	files.Store
}

// Handler serves /vos and /vos/*.
type Handler struct {
	Store         Store
	Hub           *events.Hub
	Verifier      *vostoken.Verifier
	Files         *files.Dir
	Now           func() time.Time
	RetentionDays int
	// Counter reports the sums of unread messages to the core; nil: none.
	Counter *counter.Reporter
}

// Register adds the handler to mux.
func (h *Handler) Register(mux *http.ServeMux) {
	mux.Handle("/vos", h)
	mux.Handle("/vos/", h)
}

func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if err := h.Verifier.VerifyCall(r.Context(), r, h.Now()); err != nil {
		// Only the path, never the query (it holds the subject) or the token.
		slog.InfoContext(r.Context(), "call token refused", "path", r.URL.Path)
		vostoken.Reject(w)
		return
	}
	switch {
	case r.Method == http.MethodGet && r.URL.Path == "/vos/health":
		h.health(w, r)
	case r.Method == http.MethodGet && r.URL.Path == "/vos/export":
		h.export(w, r)
	case r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, exportFiles):
		h.exportFile(w, r)
	case r.Method == http.MethodPost && r.URL.Path == "/vos/erase":
		h.erase(w, r)
	case r.Method == http.MethodGet && r.URL.Path == "/vos/records":
		writeJSON(w, http.StatusOK, Records(h.RetentionDays))
	default:
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "not_found"})
	}
}

func (h *Handler) health(w http.ResponseWriter, r *http.Request) {
	if err := h.Store.Ping(r.Context()); err != nil {
		slog.ErrorContext(r.Context(), "health: database", "err", err)
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"status": "database_unavailable"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

// subject returns the subject of the query. One that no sign-in could
// have produced (vostoken.ValidSubject) is known to nobody here; it is
// answered like an unknown one without touching the database.
func subject(w http.ResponseWriter, r *http.Request) (s string, valid, ok bool) {
	s = r.URL.Query().Get("subject")
	if s == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "subject_required"})
		return "", false, false
	}
	return s, vostoken.ValidSubject(s), true
}

func (h *Handler) export(w http.ResponseWriter, r *http.Request) {
	s, valid, ok := subject(w, r)
	if !ok {
		return
	}
	if !valid {
		writeJSON(w, http.StatusOK, map[string]any{"module": "chat", "data": store.NewExport()})
		return
	}
	ex, err := h.Store.Export(r.Context(), s)
	if err != nil {
		slog.ErrorContext(r.Context(), "export failed", "err", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"module": "chat", "data": ex})
}

const exportFiles = "/vos/export/files/"

// exportFile hands out the content of a file the subject uploaded; any
// other gets 404.
func (h *Handler) exportFile(w http.ResponseWriter, r *http.Request) {
	s, valid, ok := subject(w, r)
	if !ok {
		return
	}
	id, err := strconv.ParseInt(strings.TrimPrefix(r.URL.Path, exportFiles), 10, 64)
	if !valid || err != nil || id < 1 {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "not_found"})
		return
	}
	f, err := h.Store.ExportFile(r.Context(), s, id)
	if errors.Is(err, store.ErrNotFound) {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "not_found"})
		return
	}
	if err == nil {
		err = h.Files.Serve(w, r, files.Download{ID: f.ID, SHA256: f.SHA256, Name: f.Name})
	}
	if err != nil {
		slog.ErrorContext(r.Context(), "export file failed", "err", err)
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "not_found"})
	}
}

// erase gives the same answer for every subject, known or not, first or
// second time.
func (h *Handler) erase(w http.ResponseWriter, r *http.Request) {
	s, valid, ok := subject(w, r)
	if !ok {
		return
	}
	if !valid {
		writeJSON(w, http.StatusOK, map[string]string{"status": "erased"})
		return
	}
	err := h.Hub.InOrder(func() error {
		// Erase may fail after its commit (the checkpoint) and still
		// return what changed. Streams, buffer and the others are dealt
		// with in any case; the error is reported afterwards.
		er, err := h.Store.Erase(r.Context(), s, h.Now())
		// Open streams end, and no replay hands out the person's texts or
		// subject from events published before.
		h.Hub.Disconnect(s)
		h.Hub.Forget()
		for _, m := range er.Messages {
			h.Hub.Publish(events.MessageDeleted, m, er.Recipients[m.ConversationID])
		}
		for _, c := range er.Updated {
			h.Hub.Publish(events.ConversationUpdated, c, c.Subjects())
		}
		// The person's sum goes to 0 in the core; the messages that went
		// were unread for others.
		h.Counter.Touch(s)
		for _, m := range er.Messages {
			h.Counter.Touch(er.Recipients[m.ConversationID]...)
		}
		// Then the files: temporary ones of open uploads, and contents
		// nobody else uses (a duplicate of someone else's stays).
		var errs []error
		for _, id := range er.Uploads {
			errs = append(errs, h.Files.RemoveTemp(id))
		}
		n, cerr := h.Files.Collect(r.Context(), h.Store)
		errs = append(errs, cerr)
		if n > 0 {
			errs = append(errs, h.Store.Checkpoint(r.Context()))
		}
		return errors.Join(err, errors.Join(errs...))
	})
	if err != nil {
		slog.ErrorContext(r.Context(), "erase failed", "err", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal"})
		return
	}
	slog.InfoContext(r.Context(), "erase done")
	writeJSON(w, http.StatusOK, map[string]string{"status": "erased"})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// Text is a text in German and English.
type Text struct {
	De string `json:"de"`
	En string `json:"en"`
}

// DataKind is one kind of personal data.
type DataKind struct {
	Name          Text `json:"name"`
	RetentionDays int  `json:"retention_days"`
	Retention     Text `json:"retention"`
}

// RecordsDoc is the module's contribution to the record of processing
// activities (Art. 30). A first proposal until sdk/ has a contract.
type RecordsDoc struct {
	Module     string     `json:"module"`
	Purpose    Text       `json:"purpose"`
	LegalBasis Text       `json:"legal_basis"`
	DataKinds  []DataKind `json:"data_kinds"`
	Recipients []Text     `json:"recipients"`
}

// Records returns the record for a retention of days.
func Records(days int) RecordsDoc {
	return RecordsDoc{
		Module: "chat",
		Purpose: Text{
			De: "Interne Abstimmung im Verein: Gespräche zu zweit und in Gruppen zwischen Konten des Vereins.",
			En: "Internal coordination in the club: direct and group conversations between accounts of the club.",
		},
		LegalBasis: Text{
			De: "Art. 6 Abs. 1 lit. b DSGVO (Mitgliedschaft nach Satzung) bzw. lit. f (berechtigtes Interesse an der Abstimmung im Verein).",
			En: "Art. 6(1)(b) GDPR (membership under the statutes) or (f) (legitimate interest in coordinating the club).",
		},
		DataKinds: []DataKind{
			{
				Name:          Text{De: "Nachrichten: Text, Antwort auf, Zeiten von Senden, Bearbeiten und Löschen, pseudonyme Kennung des Autors", En: "Messages: text, reply to, times of sending, editing and deleting, pseudonymous ID of the author"},
				RetentionDays: days,
				Retention:     Text{De: "ab dem Senden", En: "from sending"},
			},
			{
				Name:          Text{De: "Dateien an Nachrichten: Inhalt, Name, Typ, Größe, Zeit des Hochladens, Vorschaubild, pseudonyme Kennung der hochladenden Person", En: "Files attached to messages: content, name, type, size, time of upload, preview image, pseudonymous ID of the uploader"},
				RetentionDays: days,
				Retention:     Text{De: "mit der Nachricht ab dem Senden; löscht die Person die Nachricht, sofort", En: "with the message, from sending; at once when the person deletes the message"},
			},
			{
				Name:          Text{De: "Nicht gesendete Dateien (Upload begonnen oder fertig, nicht gesendet)", En: "Unsent files (upload started or finished, not sent)"},
				RetentionDays: 0,
				Retention:     Text{De: "1 Stunde ab dem Beginn des Uploads", En: "1 hour from the start of the upload"},
			},
			{
				Name:          Text{De: "Mitgliedschaften: Gespräch, Rolle, Beitritt, Lesezeiger, Stummschaltung, Zeit der letzten Benachrichtigung, pseudonyme Kennung", En: "Memberships: conversation, role, joining, read pointer, muting, time of the last notification, pseudonymous ID"},
				RetentionDays: days,
				Retention:     Text{De: "bis zum Austritt oder bis das Gespräch keine Nachrichten innerhalb der Frist mehr hat", En: "until leaving, or until the conversation has no message within the period"},
			},
			{
				Name:          Text{De: "Konto: pseudonyme Kennung, erste und letzte Anmeldung (oder Zeitpunkt, zu dem jemand die Person in ein Gespräch geholt hat)", En: "Account: pseudonymous ID, first and last sign-in (or the time someone brought the person into a conversation)"},
				RetentionDays: days,
				Retention:     Text{De: "ab der letzten Anmeldung, solange kein Gespräch besteht", En: "from the last sign-in, once no conversation is left"},
			},
			{
				Name:          Text{De: "Anzeigenamen aktiver Konten aus dem Mitgliederverzeichnis des Kerns, nur im Arbeitsspeicher (Server und Browser), um Namen zu zeigen und Gesprächspartner auszuwählen", En: "Display names of active accounts from the core's member directory, in memory only (server and browser), to show names and choose people to talk to"},
				RetentionDays: 0,
				Retention:     Text{De: "nie gespeichert; ohne Abgleich mit dem Kern höchstens 15 Minuten im Arbeitsspeicher", En: "never stored; at most 15 minutes in memory without a sync with the core"},
			},
			{
				Name:          Text{De: "Anwesenheit: ob eine Kennung gerade einen Ereignis-Stream offen hat oder bis wann sie einen hatte, nur im Arbeitsspeicher, um nur Abwesende zu benachrichtigen", En: "Presence: whether an ID has an event stream open, or until when it had one, in memory only, to notify only those who are away"},
				RetentionDays: 0,
				Retention:     Text{De: "nie gespeichert; höchstens 30 Sekunden nach dem Ende des letzten Streams", En: "never stored; at most 30 seconds after the last stream ended"},
			},
			{
				Name:          Text{De: "Sitzungen (nur SHA-256 des Cookies)", En: "Sessions (only SHA-256 of the cookie)"},
				RetentionDays: 0,
				Retention:     Text{De: "1 Stunde ab der Anmeldung", En: "1 hour from sign-in"},
			},
		},
		Recipients: []Text{
			{
				De: "Kern von VereinOS (im Verein): Benachrichtigungen über neue Nachrichten an Mitglieder des Gesprächs mit pseudonymer Kennung, Gruppenname bzw. „Neue Direktnachricht“ und Link zum Gespräch, nie Nachrichtentexte, Dateinamen oder Namen bei Gesprächen zu zweit; der Kern bewahrt sie 90 Tage auf",
				En: "VereinOS core (within the club): notifications of new messages to members of the conversation with pseudonymous ID, group name or \"New direct message\" and link to the conversation, never message texts, file names or names in direct conversations; the core keeps them for 90 days",
			},
			{
				De: "Kern von VereinOS (im Verein): je Konto die Summe der ungelesenen Nachrichten ohne stummgeschaltete Gespräche mit pseudonymer Kennung, für den Zähler in der oberen Leiste; keine Gesprächs-IDs, Namen oder Inhalte; der Kern speichert nur Zahlen größer 0, höchstens 7 Tage nach der letzten Meldung",
				En: "VereinOS core (within the club): per account the sum of unread messages without muted conversations with pseudonymous ID, for the counter of the top bar; no conversation IDs, names or contents; the core stores only numbers greater than 0, at most 7 days after the last report",
			},
		},
	}
}
