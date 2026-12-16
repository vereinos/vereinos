// Package vos serves the mandatory endpoints /vos/health, /vos/export,
// /vos/erase and /vos/records, plus /vos/export/files/{id} for the
// content of a file, in the forms of sdk/contracts (vos-*.v1). Only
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

	"github.com/vereinos/vereinos/modules/chat/internal/counter"
	"github.com/vereinos/vereinos/modules/chat/internal/events"
	"github.com/vereinos/vereinos/modules/chat/internal/files"
	"github.com/vereinos/vereinos/modules/chat/internal/store"
	"github.com/vereinos/vereinos/modules/chat/internal/subject"
	"github.com/vereinos/vereinos/sdk/vosauth"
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
	Store Store
	Hub   *events.Hub
	// Keys is the JWKS of the core; nil (no VOS_CORE_URL): every call is
	// refused.
	Keys vosauth.Keys
	// Issuer gives the issuer call tokens must carry.
	Issuer *vosauth.Issuer
	// ModuleID is the aud of call tokens.
	ModuleID      string
	Files         *files.Dir
	Now           func() time.Time
	RetentionDays int
	// Counter reports the sums of unread messages to the core; nil: none.
	Counter *counter.Reporter
	// Directory is the cached member directory (*directory.Directory);
	// erase drops it so no erased name stays in memory. nil: none.
	Directory interface{ Invalidate() }
	// Roles is the cached role directory (*roles.Directory); an erasure
	// drops it, so a stale list brings nobody back into a role group.
	Roles interface{ Invalidate() }
}

// moduleID is the id of the manifest.
const moduleID = "chat"

// maxSubjectLen bounds the subject of the query (sdk/pflicht-endpunkte.md).
const maxSubjectLen = 256

// Register adds the handler to mux.
func (h *Handler) Register(mux *http.ServeMux) {
	mux.Handle("/vos", h)
	mux.Handle("/vos/", h)
}

func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	h.guard().Wrap(http.HandlerFunc(h.serve)).ServeHTTP(w, r)
}

// guard checks the call token against the issuer and the JWKS of the
// core before anything else.
func (h *Handler) guard() vosauth.CallGuard {
	g := vosauth.CallGuard{Keys: h.Keys, ModuleID: h.ModuleID, Now: h.Now, Refused: refused}
	// A nil *Issuer stays a nil IssuerFrom, so the guard refuses.
	if h.Issuer != nil {
		g.IssuerFrom = h.Issuer
	}
	return g
}

// refused logs only the path, never the query (it holds the subject), the
// token or the reason.
func refused(r *http.Request) {
	slog.InfoContext(r.Context(), "call token refused", "path", r.URL.Path)
}

func (h *Handler) serve(w http.ResponseWriter, r *http.Request) {
	method, serve := http.MethodGet, http.HandlerFunc(nil)
	switch path := r.URL.Path; {
	case path == "/vos/health":
		serve = h.health
	case path == "/vos/export":
		serve = h.export
	case strings.HasPrefix(path, exportFiles):
		serve = h.exportFile
	case path == "/vos/erase":
		method, serve = http.MethodPost, h.erase
	case path == "/vos/records":
		serve = func(w http.ResponseWriter, r *http.Request) { writeJSON(w, http.StatusOK, Records(h.RetentionDays)) }
	default:
		writeError(w, http.StatusNotFound, "not_found")
		return
	}
	if r.Method != method {
		w.Header().Set("Allow", method)
		writeError(w, http.StatusMethodNotAllowed, "method_not_allowed")
		return
	}
	serve(w, r)
}

// writeError answers with a code of vos-error.v1, never a reason in words.
func writeError(w http.ResponseWriter, status int, code string) {
	writeJSON(w, status, map[string]string{"error": code})
}

func (h *Handler) health(w http.ResponseWriter, r *http.Request) {
	if err := h.Store.Ping(r.Context()); err != nil {
		slog.ErrorContext(r.Context(), "health: database", "err", err)
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"status": "database_unavailable"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

// querySubject returns the one subject of the query, of 1 to 256
// characters. One that no sign-in could have produced (subject.Valid) is
// known to nobody here; it is answered like an unknown one without
// touching the database.
func querySubject(w http.ResponseWriter, r *http.Request) (s string, valid, ok bool) {
	values := r.URL.Query()["subject"]
	if len(values) != 1 || values[0] == "" || len(values[0]) > maxSubjectLen {
		writeError(w, http.StatusBadRequest, "subject_required")
		return "", false, false
	}
	return values[0], subject.Valid(values[0]), true
}

// exportDoc is the answer of /vos/export (vos-export.v1).
type exportDoc struct {
	Contract string       `json:"contract"`
	Module   string       `json:"module"`
	Data     store.Export `json:"data"`
	Files    []exportFile `json:"files"`
}

// exportFile is a complete upload of the subject; its content comes from
// /vos/export/files/{id}.
type exportFile struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Type   string `json:"type"`
	Size   int64  `json:"size"`
	SHA256 string `json:"sha256"`
}

func newExportDoc(ex store.Export) exportDoc {
	doc := exportDoc{Contract: "vos-export.v1", Module: moduleID, Data: ex, Files: []exportFile{}}
	for _, a := range ex.Attachments {
		if !a.Complete {
			continue
		}
		typ := a.Type
		if typ == "" {
			typ = "application/octet-stream"
		}
		doc.Files = append(doc.Files, exportFile{ID: strconv.FormatInt(a.ID, 10), Name: a.Name, Type: typ, Size: a.Size, SHA256: a.SHA256})
	}
	return doc
}

func (h *Handler) export(w http.ResponseWriter, r *http.Request) {
	s, valid, ok := querySubject(w, r)
	if !ok {
		return
	}
	if !valid {
		writeJSON(w, http.StatusOK, newExportDoc(store.NewExport()))
		return
	}
	ex, err := h.Store.Export(r.Context(), s)
	if err != nil {
		slog.ErrorContext(r.Context(), "export failed", "err", err)
		writeError(w, http.StatusInternalServerError, "internal")
		return
	}
	writeJSON(w, http.StatusOK, newExportDoc(ex))
}

const exportFiles = "/vos/export/files/"

// exportFile hands out the content of a file the subject uploaded; any
// other gets 404.
func (h *Handler) exportFile(w http.ResponseWriter, r *http.Request) {
	s, valid, ok := querySubject(w, r)
	if !ok {
		return
	}
	id, err := strconv.ParseInt(strings.TrimPrefix(r.URL.Path, exportFiles), 10, 64)
	if !valid || err != nil || id < 1 {
		writeError(w, http.StatusNotFound, "not_found")
		return
	}
	f, err := h.Store.ExportFile(r.Context(), s, id)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "not_found")
		return
	}
	if err == nil {
		err = h.Files.Serve(w, r, files.Download{ID: f.ID, SHA256: f.SHA256, Name: f.Name, NoStore: true})
	}
	if err != nil {
		slog.ErrorContext(r.Context(), "export file failed", "err", err)
		writeError(w, http.StatusNotFound, "not_found")
	}
}

// erased is the answer of /vos/erase (vos-erase.v1): nothing of the
// subject stays.
var erased = struct {
	Contract string   `json:"contract"`
	Module   string   `json:"module"`
	Status   string   `json:"status"`
	Retained []string `json:"retained"`
}{"vos-erase.v1", moduleID, "erased", []string{}}

// erase gives the same answer for every subject, known or not, first or
// second time.
func (h *Handler) erase(w http.ResponseWriter, r *http.Request) {
	s, valid, ok := querySubject(w, r)
	if !ok {
		return
	}
	if !valid {
		writeJSON(w, http.StatusOK, erased)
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
		if h.Directory != nil {
			h.Directory.Invalidate()
		}
		if h.Roles != nil {
			h.Roles.Invalidate()
		}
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
		writeError(w, http.StatusInternalServerError, "internal")
		return
	}
	slog.InfoContext(r.Context(), "erase done")
	writeJSON(w, http.StatusOK, erased)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
