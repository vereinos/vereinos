package backupstatus

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"github.com/vereinos/vereinos/core/internal/access"
	"github.com/vereinos/vereinos/core/internal/audit"
	"github.com/vereinos/vereinos/core/internal/auth"
	"github.com/vereinos/vereinos/core/internal/offsite"
)

// Paths of the setup of the copy off-site in the web UI (docs/backup.md,
// "Kopie außer Haus"): a connection test, a new target and switching off.
const (
	OffsitePath     = Prefix + "/offsite"
	OffsiteTestPath = OffsitePath + "/test"
	OffsiteOffPath  = OffsitePath + "/off"
)

// Entries of the audit log; target "backup/offsite". Details action (set
// or off) and replace, or action and code. Never the URL or the user.
// ActionOffsiteRequestFailed follows ActionOffsiteRequested with the same
// details when the request could not be written.
const (
	ActionOffsiteRequested     = "backup.offsite_requested"
	ActionOffsiteRequestFailed = "backup.offsite_request_failed"
	ActionOffsiteResult        = "backup.offsite_result"
)

// States of the last request (SetupState.State).
const (
	SetupPending  = "pending"
	SetupOK       = "ok"
	SetupFailed   = "failed"
	SetupNotTaken = "not_taken"
)

// Codes of the answers of the offsite paths.
const (
	CodePending       = "pending"
	CodeLocked        = "locked"
	CodeExists        = "exists"
	CodeNotConfigured = "not_configured"
	CodeRateLimited   = "rate_limited"
)

const (
	// SetupTimeout is how long a request may wait for the root service;
	// then the core removes it.
	SetupTimeout = 60 * time.Second
	// testsPerMinute bounds the connection tests of one account.
	testsPerMinute = 10
	// offsiteTestTimeout bounds one connection test.
	offsiteTestTimeout = 20 * time.Second
)

// SetupState is the last request of the web UI: its id, where it stands,
// and the code of the root service once it answered.
type SetupState struct {
	ID    string `json:"id"`
	State string `json:"state"`
	Code  string `json:"code"`
}

// setupRun is the request in memory; never the password.
type setupRun struct {
	SetupState
	action  string
	actor   string
	started time.Time
}

// setupState returns a copy of the last request, nil without one.
func (h *handler) setupState() *SetupState {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.setup == nil {
		return nil
	}
	s := h.setup.SetupState
	return &s
}

// sweep takes the result of the root service for the last request, or,
// after SetupTimeout without one, removes the request (not_taken). A
// late result with the same id still counts.
func (h *handler) sweep() {
	h.mu.Lock()
	defer h.mu.Unlock()
	run := h.setup
	if run == nil || (run.State != SetupPending && run.State != SetupNotTaken) {
		return
	}
	res, ok, err := offsite.ReadSetupResult(h.opts.SetupResult)
	if err != nil {
		h.log.Warn("backup api: the result of the off-site setup is unreadable")
	}
	switch {
	case ok && res.ID == run.ID:
		run.State, run.Code = SetupFailed, res.Code
		if res.Result == offsite.ResultOK {
			run.State = SetupOK
		}
	case run.State == SetupPending && h.opts.Now().Sub(run.started) >= SetupTimeout:
		if err := os.Remove(h.requestPath()); err != nil && !errors.Is(err, fs.ErrNotExist) {
			h.log.Error("backup api: removing the off-site request failed", "kind", errKind(err))
		}
		run.State, run.Code = SetupNotTaken, SetupNotTaken
	default:
		return
	}
	h.log.Info("backup api: off-site setup ended", "action", run.action, "state", run.State, "code", run.Code)
	if _, err := h.opts.Audit.Append(context.Background(), audit.Entry{
		Actor:   audit.Actor{Type: audit.ActorUser, ID: run.actor},
		Action:  ActionOffsiteResult,
		Target:  audit.Target{Type: "backup", ID: "offsite"},
		Details: map[string]string{"action": run.action, "code": run.Code},
	}); err != nil {
		h.log.Error("backup api: recording the off-site result failed", "kind", errKind(err))
	}
}

func (h *handler) requestDir() string  { return filepath.Join(h.opts.RunDir, offsite.RequestDirName) }
func (h *handler) requestPath() string { return filepath.Join(h.requestDir(), offsite.RequestFile) }

// allowTest counts a connection test of account; false beyond
// testsPerMinute in the last minute.
func (h *handler) allowTest(account string) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	now := h.opts.Now()
	recent := h.tests[account][:0]
	for _, t := range h.tests[account] {
		if now.Sub(t) < time.Minute {
			recent = append(recent, t)
		}
	}
	if len(recent) >= testsPerMinute {
		h.tests[account] = recent
		return false
	}
	h.tests[account] = append(recent, now)
	return true
}

// connectionTest asks the target folder for itself (PROPFIND Depth 0) and
// returns "ok" or the code; never a text or body of the target.
func (h *handler) connectionTest(ctx context.Context, cfg offsite.Config) string {
	c, err := offsite.NewClient(cfg, h.opts.Offsite)
	if err != nil {
		return offsite.CodeOf(err)
	}
	defer c.Close()
	if err := c.CheckFolder(ctx); err != nil {
		return offsite.CodeOf(err)
	}
	return SetupOK
}

// target is the body of the offsite paths; Password is redacted in print.
type target struct {
	URL      string         `json:"url"`
	User     string         `json:"user"`
	Password offsite.Secret `json:"password"`
	KeepDays int            `json:"keep_days"`
	Replace  bool           `json:"replace"`
}

func (t target) config() offsite.Config {
	return offsite.Config{Type: offsite.TypeWebDAV, URL: t.URL, User: t.User, Password: t.Password, KeepDays: t.KeepDays}
}

// readTarget reads the body; withKeep tells whether keep_days and replace
// may be in it. It answers and returns false on any error.
func readTarget(w http.ResponseWriter, r *http.Request, withKeep bool) (target, bool) {
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxBody))
	if err != nil {
		var mbe *http.MaxBytesError
		if errors.As(err, &mbe) {
			writeError(w, http.StatusRequestEntityTooLarge, "too_large")
		} else {
			writeError(w, http.StatusBadRequest, "invalid_request")
		}
		return target{}, false
	}
	var t target
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.DisallowUnknownFields()
	err = dec.Decode(&t)
	if err == nil {
		if _, terr := dec.Token(); !errors.Is(terr, io.EOF) {
			err = errors.New("trailing data")
		}
	}
	if err != nil || (!withKeep && (t.KeepDays != 0 || t.Replace)) {
		writeError(w, http.StatusBadRequest, "invalid_request")
		return target{}, false
	}
	if !withKeep {
		t.KeepDays = offsite.DefaultKeepDays
	}
	return t, true
}

// offsiteTest answers POST OffsiteTestPath {url, user, password} with
// {code}: "ok" or a code of package offsite. It writes nothing.
func (h *handler) offsiteTest(w http.ResponseWriter, r *http.Request) {
	p, ok := h.authorize(w, r, access.ModulesManage)
	if !ok {
		return
	}
	t, ok := readTarget(w, r, false)
	if !ok {
		return
	}
	cfg := t.config()
	if err := cfg.Check(); err != nil {
		writeJSON(w, http.StatusOK, codeBody{offsite.CodeConfigInvalid})
		return
	}
	if !h.allowTest(p.ID) {
		writeError(w, http.StatusTooManyRequests, CodeRateLimited)
		return
	}
	code := h.connectionTest(r.Context(), cfg)
	h.log.InfoContext(r.Context(), "backup api: off-site connection test", "code", code)
	writeJSON(w, http.StatusOK, codeBody{code})
}

type codeBody struct {
	Code string `json:"code"`
}

// offsiteSet answers POST OffsitePath {url, user, password, keep_days,
// replace}: with a fresh confirmation, it tests the connection again and
// writes the request for the root service. 202 {id}; the page then
// follows Report until Setup is no longer pending.
func (h *handler) offsiteSet(w http.ResponseWriter, r *http.Request) {
	p, ok := h.authorizeFresh(w, r)
	if !ok {
		return
	}
	t, ok := readTarget(w, r, true)
	if !ok {
		return
	}
	cfg := t.config()
	if err := cfg.Check(); err != nil {
		writeError(w, http.StatusUnprocessableEntity, offsite.CodeConfigInvalid)
		return
	}
	if !h.ready(w) {
		return
	}
	if !t.Replace && h.configured() {
		writeError(w, http.StatusConflict, CodeExists)
		return
	}
	if !h.allowTest(p.ID) {
		writeError(w, http.StatusTooManyRequests, CodeRateLimited)
		return
	}
	if code := h.connectionTest(r.Context(), cfg); code != SetupOK {
		h.log.InfoContext(r.Context(), "backup api: off-site connection test before saving", "code", code)
		writeError(w, http.StatusUnprocessableEntity, code)
		return
	}
	req := offsite.Request{V: 1, Action: offsite.ActionSet, URL: cfg.URL, User: cfg.User, Password: cfg.Password, KeepDays: cfg.KeepDays, Replace: t.Replace}
	h.request(w, r, p, req, map[string]string{"action": offsite.ActionSet, "replace": strconv.FormatBool(t.Replace)})
}

// offsiteOff answers POST OffsiteOffPath (no body or {}): with a fresh
// confirmation, it asks the root service to switch the copy off. 202 {id}.
func (h *handler) offsiteOff(w http.ResponseWriter, r *http.Request) {
	p, ok := h.authorizeFresh(w, r)
	if !ok {
		return
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxBody))
	if err != nil || (len(bytes.TrimSpace(body)) > 0 && string(bytes.TrimSpace(body)) != "{}") {
		writeError(w, http.StatusBadRequest, "invalid_request")
		return
	}
	if !h.ready(w) {
		return
	}
	if !h.configured() {
		writeError(w, http.StatusConflict, CodeNotConfigured)
		return
	}
	h.request(w, r, p, offsite.Request{V: 1, Action: offsite.ActionOff}, map[string]string{"action": offsite.ActionOff})
}

// authorizeFresh lets only a person with access.ModulesManage, a fresh
// confirmation and no web terminal through.
func (h *handler) authorizeFresh(w http.ResponseWriter, r *http.Request) (access.Principal, bool) {
	p, ok := h.authorize(w, r, access.ModulesManage)
	if !ok {
		return p, false
	}
	if _, viaTerminal := auth.TerminalOf(r.Context()); viaTerminal || !p.Fresh {
		writeError(w, http.StatusForbidden, CodeReauthRequired)
		return p, false
	}
	return p, true
}

// ready answers 409 while the lock file exists or a request waits.
func (h *handler) ready(w http.ResponseWriter) bool {
	if offsite.Locked(h.src.opts.OffsiteLock) {
		writeError(w, http.StatusConflict, CodeLocked)
		return false
	}
	h.sweep()
	if s := h.setupState(); s != nil && s.State == SetupPending {
		writeError(w, http.StatusConflict, CodePending)
		return false
	}
	return true
}

// configured tells whether a target is set up: the overview or the
// config (set up in the terminal before the overview existed).
func (h *handler) configured() bool {
	_, ok, _ := offsite.ReadTarget(h.src.opts.OffsiteTarget)
	return ok || offsite.Configured(h.src.opts.OffsiteConfig)
}

// request records req, writes it for the root service and answers 202 {id}.
func (h *handler) request(w http.ResponseWriter, r *http.Request, p access.Principal, req offsite.Request, details map[string]string) {
	id, err := offsite.NewRequestID()
	if err != nil {
		h.log.ErrorContext(r.Context(), "backup api: making a request id failed", "kind", errKind(err))
		writeError(w, http.StatusInternalServerError, "internal")
		return
	}
	req.ID = id
	h.mu.Lock()
	defer h.mu.Unlock()
	// Checked again under the lock: two saves at once write one request.
	if h.setup != nil && h.setup.State == SetupPending {
		writeError(w, http.StatusConflict, CodePending)
		return
	}
	// As with the key: the entry comes first, and a second one follows if
	// the request is not written, so the log never shows one that does
	// not exist (also when another request is still pending).
	entry := audit.Entry{
		Actor:   audit.Actor{Type: audit.ActorUser, ID: p.ID},
		Action:  ActionOffsiteRequested,
		Target:  audit.Target{Type: "backup", ID: "offsite"},
		Details: details,
	}
	if _, err := h.opts.Audit.Append(r.Context(), entry); err != nil {
		h.log.ErrorContext(r.Context(), "backup api: recording the off-site request failed", "kind", errKind(err))
		writeError(w, http.StatusInternalServerError, "internal")
		return
	}
	if err := h.writeRequest(req); err != nil {
		entry.Action = ActionOffsiteRequestFailed
		if _, aerr := h.opts.Audit.Append(r.Context(), entry); aerr != nil {
			h.log.ErrorContext(r.Context(), "backup api: recording the failed off-site request failed", "kind", errKind(aerr))
		}
		if errors.Is(err, offsite.ErrRequestPending) {
			writeError(w, http.StatusConflict, CodePending)
			return
		}
		h.log.ErrorContext(r.Context(), "backup api: writing the off-site request failed", "kind", errKind(err))
		writeError(w, http.StatusInternalServerError, "internal")
		return
	}
	h.setup = &setupRun{SetupState: SetupState{ID: id, State: SetupPending}, action: req.Action, actor: p.ID, started: h.opts.Now()}
	// The request goes after SetupTimeout even if nobody looks.
	time.AfterFunc(SetupTimeout+time.Second, h.sweep)
	writeJSON(w, http.StatusAccepted, struct {
		ID string `json:"id"`
	}{id})
}

// writeRequest writes req into the runtime directory. A request left from
// before a restart of the core, older than SetupTimeout, is removed first.
func (h *handler) writeRequest(req offsite.Request) error {
	if err := os.Mkdir(h.opts.RunDir, 0o700); err != nil && !errors.Is(err, fs.ErrExist) {
		return err
	}
	err := offsite.WriteRequest(h.requestDir(), req)
	if !errors.Is(err, offsite.ErrRequestPending) {
		return err
	}
	info, lerr := os.Lstat(h.requestPath())
	if lerr != nil || h.opts.Now().Sub(info.ModTime()) < SetupTimeout {
		return err
	}
	if rerr := os.Remove(h.requestPath()); rerr != nil {
		return err
	}
	return offsite.WriteRequest(h.requestDir(), req)
}
