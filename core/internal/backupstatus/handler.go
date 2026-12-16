package backupstatus

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/vereinos/vereinos/core/internal/access"
	"github.com/vereinos/vereinos/core/internal/audit"
	"github.com/vereinos/vereinos/core/internal/auth"
	"github.com/vereinos/vereinos/core/internal/backup"
	"github.com/vereinos/vereinos/core/internal/offsite"
	"github.com/vereinos/vereinos/core/internal/routes"
)

// Paths of the API: the report (GET), a new key pair (POST KeygenPath) and
// the public key for the root service (POST RecipientPath).
const (
	Prefix        = "/api/v1/system/backup"
	KeygenPath    = Prefix + "/keygen"
	RecipientPath = Prefix + "/recipient"
)

// RequestDir and RequestFile are where in data_dir the core leaves the
// public key for vos-backup-key.path (packaging/systemd).
const (
	RequestDir  = "backup-key"
	RequestFile = "request.txt"
)

// ActionKeyRequested is recorded when a person hands the public key to the
// root service; target "backup/recipients", detail type (pq or x25519).
// ActionKeyRequestFailed follows it when the request could not be written,
// with the same target and detail.
const (
	ActionKeyRequested     = "backup.key_requested"
	ActionKeyRequestFailed = "backup.key_request_failed"
)

// Codes of the answers.
const (
	CodeKeyExists        = "key_exists"
	CodeInvalidRecipient = "invalid_recipient"
	CodeReauthRequired   = "reauth_required"
	// CodeNotInTerminal: a key pair is made in the browser only, never in
	// a web terminal.
	CodeNotInTerminal = "not_in_terminal"
)

// maxBody is enough for a post-quantum public key in JSON.
const maxBody = 8 << 10

// Auditor records an entry in the audit log; *audit.Log is one.
type Auditor interface {
	Append(ctx context.Context, e audit.Entry) (int64, error)
}

// HandlerOptions configures NewHandler.
type HandlerOptions struct {
	// Audit records ActionKeyRequested; required.
	Audit Auditor
	// DataDir is data_dir; RequestDir is made in it. Required.
	DataDir string
	// RunDir is the runtime directory of the core ($RUNTIME_DIRECTORY,
	// /run/vereinos); the request for the copy off-site goes into
	// offsite.RequestDirName in it. Empty means DataDir/run.
	RunDir string
	// SetupResult is the result file of the root service; empty means
	// offsite.DefaultResultDir/offsite.ResultFile.
	SetupResult string
	// Offsite configures the client of the connection test. CheckAddress
	// nil means offsite.CheckPublicAddress; tests trust their own server.
	Offsite offsite.ClientOptions
	// Now nil means time.Now.
	Now func() time.Time
	// Logger nil means slog.Default().
	Logger *slog.Logger
}

type handler struct {
	src  *Source
	opts HandlerOptions
	auth access.Authorizer
	log  *slog.Logger
	mux  *routes.Mux

	// mu guards setup and tests (offsite.go).
	mu    sync.Mutex
	setup *setupRun
	tests map[string][]time.Time
}

// NewHandler serves GET Prefix for access.SystemRead or
// access.ModulesManage, and KeygenPath, RecipientPath and the Offsite…
// paths for access.ModulesManage; RecipientPath, OffsitePath and
// OffsiteOffPath need a fresh confirmation too.
func NewHandler(src *Source, opts HandlerOptions, authz access.Authorizer) (http.Handler, error) {
	switch {
	case src == nil:
		return nil, errors.New("backupstatus: handler needs the source")
	case authz == nil:
		return nil, errors.New("backupstatus: handler needs an authorizer")
	case opts.Audit == nil:
		return nil, errors.New("backupstatus: handler needs the audit log")
	case opts.DataDir == "":
		return nil, errors.New("backupstatus: handler needs data_dir")
	}
	if opts.Now == nil {
		opts.Now = time.Now
	}
	opts.RunDir = cmp.Or(opts.RunDir, filepath.Join(opts.DataDir, "run"))
	opts.SetupResult = cmp.Or(opts.SetupResult, filepath.Join(offsite.DefaultResultDir, offsite.ResultFile))
	if opts.Offsite.CheckAddress == nil {
		opts.Offsite.CheckAddress = offsite.CheckPublicAddress
	}
	if opts.Offsite.OpTimeout == 0 {
		opts.Offsite.OpTimeout = offsiteTestTimeout
	}
	h := &handler{src: src, opts: opts, auth: authz, log: cmp.Or(opts.Logger, slog.Default()), mux: routes.NewMux(), tests: map[string][]time.Time{}}
	// Temporary files of a request the core did not finish before it
	// stopped may hold a password; the core is their only writer.
	if err := offsite.CleanStaleRequests(h.requestDir()); err != nil {
		h.log.Warn("backup api: removing stale off-site request files failed", "kind", errKind(err))
	}
	h.mux.HandleFunc("GET "+Prefix, h.report)
	h.mux.HandleFunc("POST "+KeygenPath, h.keygen)
	h.mux.HandleFunc("POST "+RecipientPath, h.recipient)
	h.mux.HandleFunc("POST "+OffsiteTestPath, h.offsiteTest)
	h.mux.HandleFunc("POST "+OffsitePath, h.offsiteSet)
	h.mux.HandleFunc("POST "+OffsiteOffPath, h.offsiteOff)
	return h, nil
}

func (h *handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	// States change, and the answer of keygen holds a private key that no
	// cache may keep.
	w.Header().Set("Cache-Control", "no-store")
	h.mux.ServeHTTP(w, r)
}

// report answers GET Prefix with the Report; it only reads.
func (h *handler) report(w http.ResponseWriter, r *http.Request) {
	if _, ok := h.authorize(w, r, access.SystemRead, access.ModulesManage); !ok {
		return
	}
	h.sweep()
	rep := h.src.Report(r.Context())
	rep.Offsite.Setup = h.setupState()
	writeJSON(w, http.StatusOK, rep)
}

// keygen answers POST KeygenPath with a new key pair {identity,
// recipient}, made in memory and kept nowhere: not in the database, a
// file, the log or the audit log. It changes nothing, so it records
// nothing. 409 key_exists unless the recipients file is missing.
func (h *handler) keygen(w http.ResponseWriter, r *http.Request) {
	if _, ok := h.authorize(w, r, access.ModulesManage); !ok {
		return
	}
	if _, viaTerminal := auth.TerminalOf(r.Context()); viaTerminal {
		writeError(w, http.StatusForbidden, CodeNotInTerminal)
		return
	}
	if backup.RecipientsState(h.src.opts.Recipients) != backup.RecipientsMissing {
		writeError(w, http.StatusConflict, CodeKeyExists)
		return
	}
	k, err := backup.GenerateKeyPair(h.opts.Now())
	if err != nil {
		h.log.ErrorContext(r.Context(), "backup api: generating a key pair failed", "kind", errKind(err))
		writeError(w, http.StatusInternalServerError, "internal")
		return
	}
	writeJSON(w, http.StatusOK, struct {
		Identity  string `json:"identity"`
		Recipient string `json:"recipient"`
		Created   string `json:"created"`
	}{k.Identity, k.Recipient, k.Created.Format(time.RFC3339)})
}

// recipient answers POST RecipientPath {recipient}: with a fresh
// confirmation, it writes the one public key to RequestFile for the root
// service, which creates the recipients file (backup.InstallRecipient).
// 202 after the entry ActionKeyRequested; the page then follows Report
// until Key is ok.
func (h *handler) recipient(w http.ResponseWriter, r *http.Request) {
	p, ok := h.authorize(w, r, access.ModulesManage)
	if !ok {
		return
	}
	if _, viaTerminal := auth.TerminalOf(r.Context()); viaTerminal || !p.Fresh {
		writeError(w, http.StatusForbidden, CodeReauthRequired)
		return
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxBody))
	if err != nil {
		var mbe *http.MaxBytesError
		if errors.As(err, &mbe) {
			writeError(w, http.StatusRequestEntityTooLarge, "too_large")
		} else {
			writeError(w, http.StatusBadRequest, "invalid_request")
		}
		return
	}
	var in struct {
		Recipient *string `json:"recipient"`
	}
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&in); err != nil || in.Recipient == nil {
		writeError(w, http.StatusBadRequest, "invalid_request")
		return
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		writeError(w, http.StatusBadRequest, "invalid_request")
		return
	}
	recipient, kind, err := backup.ParseRecipient(*in.Recipient)
	if err != nil {
		writeError(w, http.StatusBadRequest, CodeInvalidRecipient)
		return
	}
	if backup.RecipientsState(h.src.opts.Recipients) != backup.RecipientsMissing {
		writeError(w, http.StatusConflict, CodeKeyExists)
		return
	}
	// The entry comes first: nothing reaches the root service unrecorded.
	// If the request then cannot be written, a second entry says so, so the
	// log never shows a request that does not exist.
	entry := audit.Entry{
		Actor:   audit.Actor{Type: audit.ActorUser, ID: p.ID},
		Action:  ActionKeyRequested,
		Target:  audit.Target{Type: "backup", ID: "recipients"},
		Details: map[string]string{"type": kind},
	}
	if _, err := h.opts.Audit.Append(r.Context(), entry); err != nil {
		h.log.ErrorContext(r.Context(), "backup api: recording the key request failed", "kind", errKind(err))
		writeError(w, http.StatusInternalServerError, "internal")
		return
	}
	if err := writeRequest(filepath.Join(h.opts.DataDir, RequestDir), recipient+"\n"); err != nil {
		h.log.ErrorContext(r.Context(), "backup api: writing the key request failed", "kind", errKind(err))
		entry.Action = ActionKeyRequestFailed
		if _, aerr := h.opts.Audit.Append(r.Context(), entry); aerr != nil {
			h.log.ErrorContext(r.Context(), "backup api: recording the failed key request failed", "kind", errKind(aerr))
		}
		writeError(w, http.StatusInternalServerError, "internal")
		return
	}
	writeJSON(w, http.StatusAccepted, struct{}{})
}

// writeRequest writes RequestFile in dir (mode 0700, made if needed) at
// once, with mode 0600: the path unit starts the root service when it
// appears, and only the core and root may read it.
func writeRequest(dir, content string) error {
	if err := os.Mkdir(dir, 0o700); err != nil && !errors.Is(err, os.ErrExist) {
		return err
	}
	if info, err := os.Lstat(dir); err != nil || !info.IsDir() {
		return errors.New("the request directory is no directory")
	}
	tmp, err := os.CreateTemp(dir, "."+RequestFile+".*")
	if err != nil {
		return err
	}
	_, err = tmp.WriteString(content)
	if err == nil {
		err = tmp.Chmod(0o600)
	}
	if err == nil {
		err = tmp.Sync()
	}
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Rename(tmp.Name(), filepath.Join(dir, RequestFile))
	}
	if err != nil {
		_ = os.Remove(tmp.Name())
	}
	return err
}

// authorize answers unless the principal of r has one of rights.
func (h *handler) authorize(w http.ResponseWriter, r *http.Request, rights ...access.Right) (access.Principal, bool) {
	var p access.Principal
	err := access.ErrForbidden
	for _, right := range rights {
		if p, err = h.auth.Authorize(r, right); !errors.Is(err, access.ErrForbidden) {
			break
		}
	}
	if errors.Is(err, access.ErrForbidden) && len(rights) > 1 {
		err = access.ForbiddenAny(rights...)
	}
	switch {
	case err == nil:
		return p, true
	case errors.Is(err, access.ErrForbidden):
		access.WriteForbidden(w, err)
	case errors.Is(err, access.ErrUnauthenticated):
		writeError(w, http.StatusUnauthorized, "unauthenticated")
	default:
		h.log.ErrorContext(r.Context(), "backup api: authorization failed", "kind", errKind(err))
		writeError(w, http.StatusInternalServerError, "internal")
	}
	return access.Principal{}, false
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, code string) {
	writeJSON(w, status, struct {
		Error string `json:"error"`
	}{code})
}
