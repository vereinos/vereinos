// Package vos serves the mandatory endpoints /vos/health, /vos/export,
// /vos/erase and /vos/records. Only the core calls them, each time with a
// call token (sdk/pflicht-endpunkte.md) that is checked before anything
// else; every other request to /vos gets the one 401 answer of the SDK.
package vos

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"time"

	"codeberg.org/oerm/vereinos/modules/chat/internal/events"
	"codeberg.org/oerm/vereinos/modules/chat/internal/store"
	"codeberg.org/oerm/vereinos/modules/chat/internal/vostoken"
)

// Store is what the endpoints need of the database (*store.Store).
type Store interface {
	Ping(ctx context.Context) error
	Export(ctx context.Context, subject string) (store.Export, error)
	Erase(ctx context.Context, subject string, now time.Time) (store.Erasure, error)
}

// Handler serves /vos and /vos/*.
type Handler struct {
	Store         Store
	Hub           *events.Hub
	Verifier      *vostoken.Verifier
	Now           func() time.Time
	RetentionDays int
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
		return err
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
				Name:          Text{De: "Mitgliedschaften: Gespräch, Rolle, Beitritt, Lesezeiger, pseudonyme Kennung", En: "Memberships: conversation, role, joining, read pointer, pseudonymous ID"},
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
				Name:          Text{De: "Sitzungen (nur SHA-256 des Cookies)", En: "Sessions (only SHA-256 of the cookie)"},
				RetentionDays: 0,
				Retention:     Text{De: "1 Stunde ab der Anmeldung", En: "1 hour from sign-in"},
			},
		},
		Recipients: []Text{},
	}
}
