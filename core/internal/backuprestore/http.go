package backuprestore

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"time"

	"github.com/vereinos/vereinos/core/internal/access"
	"github.com/vereinos/vereinos/core/internal/auth"
	"github.com/vereinos/vereinos/core/internal/routes"
)

// Paths of the API.
const (
	Prefix      = "/api/v1/system/backup/restore"
	UploadPath  = Prefix + "/upload"
	PreparePath = Prefix + "/prepare"
	ApplyPath   = Prefix + "/apply"
)

// Codes of the answers besides those of Code.
const (
	CodeReauthRequired = "reauth_required"
	CodeNotInTerminal  = "not_in_terminal"
)

// Size limits of the JSON bodies: the identity of a person fits in
// maxPrepareBody.
const (
	maxPrepareBody = 8 << 10
	maxApplyBody   = 1 << 10
)

type handler struct {
	m    *Manager
	auth access.Authorizer
	mux  *routes.Mux
}

// NewHandler serves the restore of a core backup in the browser. Every
// path needs access.ModulesManage and access.AccountsManage: the restore
// resets accounts and roles. Apply needs a fresh confirmation in the
// browser, never a web terminal.
//
//	GET    Prefix       state: session, run, result, core backups
//	DELETE Prefix       end the session; its plain text goes
//	POST   UploadPath   raw backup, Content-Length required
//	POST   PreparePath  {source, name?, identity}: check in the background
//	POST   ApplyPath    {id, club_name?}: hand the restore to vos-upgrade
func NewHandler(m *Manager, authz access.Authorizer) (http.Handler, error) {
	if m == nil || authz == nil {
		return nil, errors.New("backuprestore: handler needs the manager and an authorizer")
	}
	h := &handler{m: m, auth: authz, mux: routes.NewMux()}
	h.mux.HandleFunc("GET "+Prefix, h.status)
	h.mux.HandleFunc("DELETE "+Prefix, h.cancel)
	h.mux.HandleFunc("POST "+UploadPath, h.upload)
	h.mux.HandleFunc("POST "+PreparePath, h.prepare)
	h.mux.HandleFunc("POST "+ApplyPath, h.apply)
	return h, nil
}

func (h *handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	// The body of prepare holds the identity, the answers the state of a
	// session: no cache keeps either.
	w.Header().Set("Cache-Control", "no-store")
	h.mux.ServeHTTP(w, r)
}

func (h *handler) status(w http.ResponseWriter, r *http.Request) {
	p, ok := h.authorize(w, r)
	if !ok {
		return
	}
	respond(w, http.StatusOK, h.m.Status(r.Context(), p.ID))
}

func (h *handler) cancel(w http.ResponseWriter, r *http.Request) {
	if _, ok := h.authorize(w, r); !ok {
		return
	}
	if err := h.m.Cancel(); err != nil {
		h.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// upload takes the raw backup. The time limits of the server would end it
// after 30 s: each read moves them on, so only an upload without progress
// for StallTimeout ends.
func (h *handler) upload(w http.ResponseWriter, r *http.Request) {
	if _, ok := h.authorize(w, r); !ok {
		return
	}
	switch {
	case r.ContentLength < 0:
		writeError(w, http.StatusLengthRequired, CodeLengthRequired)
		return
	case r.ContentLength == 0:
		writeError(w, http.StatusBadRequest, CodeIncomplete)
		return
	}
	rc := http.NewResponseController(w)
	body := &stallReader{r: r.Body, rc: rc, stall: h.m.opts.StallTimeout}
	id, err := h.m.Upload(r.Context(), body, r.ContentLength)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	respond(w, http.StatusCreated, struct {
		ID string `json:"id"`
	}{id})
}

// stallReader moves the read and write deadlines of the connection on
// before every read.
type stallReader struct {
	r     io.Reader
	rc    *http.ResponseController
	stall time.Duration
}

func (s *stallReader) Read(p []byte) (int, error) {
	d := time.Now().Add(s.stall)
	// A ResponseRecorder of a test cannot: then the limits stay.
	_ = s.rc.SetReadDeadline(d)
	_ = s.rc.SetWriteDeadline(d.Add(time.Minute))
	return s.r.Read(p)
}

func (h *handler) prepare(w http.ResponseWriter, r *http.Request) {
	if _, ok := h.authorize(w, r); !ok {
		return
	}
	body, ok := readBody(w, r, maxPrepareBody)
	if !ok {
		return
	}
	var in PrepareRequest
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.DisallowUnknownFields()
	err := dec.Decode(&in)
	if err == nil {
		if _, terr := dec.Token(); !errors.Is(terr, io.EOF) {
			err = errInvalidRequest
		}
	}
	// The body held the identity.
	clear(body)
	if err != nil || (in.Source != SourceLocal && in.Source != SourceUpload) {
		in.Identity.Forget()
		writeError(w, http.StatusBadRequest, "invalid_request")
		return
	}
	id, err := h.m.Prepare(r.Context(), in)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	respond(w, http.StatusAccepted, struct {
		ID string `json:"id"`
	}{id})
}

func (h *handler) apply(w http.ResponseWriter, r *http.Request) {
	p, ok := h.authorize(w, r)
	if !ok {
		return
	}
	if _, viaTerminal := auth.TerminalOf(r.Context()); viaTerminal {
		writeError(w, http.StatusForbidden, CodeNotInTerminal)
		return
	}
	if !p.Fresh {
		writeError(w, http.StatusForbidden, CodeReauthRequired)
		return
	}
	body, ok := readBody(w, r, maxApplyBody)
	if !ok {
		return
	}
	var in struct {
		ID       string `json:"id"`
		ClubName string `json:"club_name"`
	}
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&in); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request")
		return
	}
	if err := h.m.Apply(r.Context(), p.ID, in.ID, in.ClubName); err != nil {
		h.fail(w, r, err)
		return
	}
	respond(w, http.StatusAccepted, struct {
		ID string `json:"id"`
	}{in.ID})
}

// fail answers with the code of err; an unknown error is logged.
func (h *handler) fail(w http.ResponseWriter, r *http.Request, err error) {
	code := Code(err)
	status := map[string]int{
		CodeBusy: http.StatusConflict, CodeNoSpace: http.StatusInsufficientStorage, CodeTooLarge: http.StatusRequestEntityTooLarge,
		CodeIncomplete: http.StatusBadRequest, CodeInvalidName: http.StatusBadRequest, CodeInvalidIdentity: http.StatusBadRequest,
		CodeNotReady: http.StatusConflict, CodeNotFound: http.StatusNotFound, CodeOtherInstallation: http.StatusConflict,
		CodeNobodyCanSignIn: http.StatusUnprocessableEntity, CodeClubNameMismatch: http.StatusUnprocessableEntity,
		"invalid_request": http.StatusBadRequest,
	}[code]
	if status == 0 {
		h.m.log.ErrorContext(r.Context(), "backup restore api: request failed", "err", err)
		status, code = http.StatusInternalServerError, "internal"
	}
	writeError(w, status, code)
}

// authorize answers unless the principal of r holds both rights.
func (h *handler) authorize(w http.ResponseWriter, r *http.Request) (access.Principal, bool) {
	var p access.Principal
	for _, right := range manageRights {
		var err error
		p, err = h.auth.Authorize(r, right)
		switch {
		case err == nil:
			continue
		case errors.Is(err, access.ErrForbidden):
			access.WriteForbidden(w, err)
		case errors.Is(err, access.ErrUnauthenticated):
			writeError(w, http.StatusUnauthorized, "unauthenticated")
		default:
			h.m.log.ErrorContext(r.Context(), "backup restore api: authorization failed", "err", err)
			writeError(w, http.StatusInternalServerError, "internal")
		}
		return access.Principal{}, false
	}
	return p, true
}

func readBody(w http.ResponseWriter, r *http.Request, limit int64) ([]byte, bool) {
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, limit))
	if err != nil {
		var mbe *http.MaxBytesError
		if errors.As(err, &mbe) {
			writeError(w, http.StatusRequestEntityTooLarge, CodeTooLarge)
		} else {
			writeError(w, http.StatusBadRequest, "invalid_request")
		}
		return nil, false
	}
	return body, true
}

func respond(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, code string) {
	respond(w, status, struct {
		Error string `json:"error"`
	}{code})
}
