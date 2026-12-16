package terminal

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/vereinos/vereinos/core/internal/access"
	"github.com/vereinos/vereinos/core/internal/auth"
)

// ConfirmPath is the prefix of the confirmations: the shell asks for an
// action through the API (e.g. POST /api/v1/modules/{id}/stop), the
// browser that opened the terminal confirms it at ConfirmPath+{id}
// (docs/terminal.md, "Supervisor-Befehle in der Shell").
const ConfirmPath = Path + "/confirmations/"

// States of a confirmation.
const (
	ConfirmPending   = "pending"
	ConfirmConfirmed = "confirmed"
	ConfirmRejected  = "rejected"
	ConfirmExpired   = "expired"
	ConfirmCancelled = "cancelled"
	ConfirmFailed    = "failed"
)

const (
	// confirmTTL is how long a confirmation waits for the browser.
	confirmTTL = 2 * time.Minute
	// confirmKeep is how long a closed confirmation stays for GET.
	confirmKeep = 2 * time.Minute
	// confirmGap is the least time between two requests of a terminal; it
	// bounds a loop of requests and cancels that floods the browser with
	// dialogs.
	confirmGap = 2 * time.Second
	// maxConfirmBody bounds the body of a POST: for a transport the
	// confirmed reach of up to MaxStructureSteps steps.
	maxConfirmBody = 64 << 10
	// noteQueue is how many messages for the browser wait at most.
	noteQueue = 8
)

var (
	// ErrConfirmationPending: the terminal has an open confirmation.
	ErrConfirmationPending = errors.New("terminal: a confirmation is pending")
	// ErrTooSoon: the terminal asked for a confirmation a moment ago.
	ErrTooSoon = errors.New("terminal: confirmations asked for too fast")
	// ErrNoTerminal: no session of this core holds the terminal.
	ErrNoTerminal = errors.New("terminal: no such terminal")
)

// ActionTransport is the action of a transport (package transport): the
// module updates in Steps and the role steps in Roles, bound to their
// plan by PlanID.
const ActionTransport = "transport"

// MaxStructureSteps is the most structure steps a confirmation in the
// browser shows; a transport with more is applied on the transport page.
const MaxStructureSteps = 200

// Action is what a confirmation stands for: start, stop or backup of
// Module, with All a backup of every module, or a transport with PlanID,
// Steps, Roles, Structure and WithDepartments (no Module). Target is the
// target stand of a transport: it never goes to the browser, the runner
// plans with it once more. ConfirmStructure and ConfirmReach are what the
// browser confirmed: the runner checks them against its new plan.
type Action struct {
	Action          string          `json:"action"`
	Module          string          `json:"module"`
	All             bool            `json:"all"`
	PlanID          string          `json:"plan_id,omitempty"`
	Steps           []Step          `json:"steps,omitempty"`
	Roles           []RoleStep      `json:"roles,omitempty"`
	Structure       []StructureStep `json:"structure,omitempty"`
	WithDepartments bool            `json:"with_departments,omitempty"`
	Target          []byte          `json:"-"`

	ConfirmStructure bool           `json:"-"`
	ConfirmReach     map[string]int `json:"-"`
}

// Step is one module update of a transport as the browser shows it.
type Step struct {
	Module string `json:"module"`
	From   string `json:"from"`
	To     string `json:"to"`
}

// RoleStep is one role step of a transport as the browser shows it: Kind
// "role_create" or "role_update", Name the new name ("" if it stays),
// the rights the role gains and loses, and for a role that loses rights
// the number of its holders, never who they are; a role_update that adds
// a sensitive right to a role bound to a rule group has the reach and the
// confirm key as a StructureStep.
type RoleStep struct {
	Kind    string   `json:"kind"`
	Role    string   `json:"role"`
	Name    string   `json:"name"`
	Add     []string `json:"add"`
	Remove  []string `json:"remove"`
	Holders *int     `json:"holders,omitempty"`
	Reach   *int     `json:"reach,omitempty"`
	Confirm string   `json:"confirm,omitempty"`
}

// StructureStep is one structure step of a transport as the browser
// shows it: keys, the kind and rule of a new group, the new rule of a
// group_update (nil if it stays), Name from the stand file (the browser masks hidden
// characters as for roles), and for a step that hands out roles through a
// group its reach, confirm key and sensitive rights; never a member or an
// account.
type StructureStep struct {
	Kind       string     `json:"kind"`
	Department string     `json:"department"`
	FeeType    string     `json:"fee_type"`
	Group      string     `json:"group"`
	Parent     string     `json:"parent"`
	GroupKind  string     `json:"group_kind"`
	Role       string     `json:"role"`
	Name       string     `json:"name"`
	Rule       []RuleLine `json:"rule"`
	Reach      *int       `json:"reach,omitempty"`
	Confirm    string     `json:"confirm,omitempty"`
	// Sensitive are the sensitive rights a binding hands out, for the
	// warning next to its reach.
	Sensitive []string `json:"sensitive"`
}

// RuleLine is a line of the rule of a group, by keys.
type RuleLine struct {
	Department string `json:"department"`
	Subtree    bool   `json:"subtree"`
	FeeType    string `json:"fee_type"`
}

// matches reports whether the browser confirmed exactly a: action,
// module, all and the plan of a transport.
func (a Action) matches(b Action) bool {
	return a.Action == b.Action && a.Module == b.Module && a.All == b.All && a.PlanID == b.PlanID
}

// right is what confirming a needs besides access.TerminalUse.
func (a Action) right() access.Right {
	if a.Action == ActionTransport {
		return access.TransportApply
	}
	return access.ModulesManage
}

// Confirmation is an open confirmation as Request returns it.
type Confirmation struct {
	ID        string
	Action    Action
	ExpiresAt time.Time
}

func nonNil[T any](list []T) []T {
	if list == nil {
		return []T{}
	}
	return list
}

// structureSteps is list with [] for no sensitive rights, as the browser
// expects them; a rule stays null when the step sets none.
func structureSteps(list []StructureStep) []StructureStep {
	out := make([]StructureStep, 0, len(list))
	for _, s := range list {
		s.Sensitive = nonNil(s.Sensitive)
		out = append(out, s)
	}
	return out
}

// roleSteps is list with [] for no rights, as the browser expects them.
func roleSteps(list []RoleStep) []RoleStep {
	out := make([]RoleStep, 0, len(list))
	for _, r := range list {
		r.Add, r.Remove = nonNil(r.Add), nonNil(r.Remove)
		out = append(out, r)
	}
	return out
}

// RunFunc runs action a, confirmed by p in the browser, for the terminal
// session with audit ID session. It returns the ID and the answer of the
// job, or the status and code of the refusal. jobID is "" for an action
// that ended without a job, as a transport of role steps only.
type RunFunc func(ctx context.Context, p access.Principal, session string, a Action) (jobID string, job any, status int, code string)

// confirmation is the one confirmation of a session; its fields change
// under Manager.mu.
type confirmation struct {
	id      string
	action  Action
	asked   time.Time
	expires time.Time
	state   string
	// job is the ID of the job once it started; code why it failed.
	job, code string
	// closed is zero while the confirmation is pending or its confirmed
	// action is being started.
	closed time.Time
	timer  *time.Timer
}

// SetRunner sets what runs a confirmed action; until then every
// confirmation fails with 503 unavailable.
func (m *Manager) SetRunner(run RunFunc) {
	m.mu.Lock()
	m.run = run
	m.mu.Unlock()
}

func (m *Manager) now() time.Time {
	if m.opts.Now != nil {
		return m.opts.Now()
	}
	return time.Now()
}

// Request opens a confirmation of a for terminal tid and shows it in the
// browser that opened the terminal. A closed one is replaced; one that is
// pending or whose confirmed action is being started is not.
func (m *Manager) Request(_ context.Context, tid string, a Action) (Confirmation, error) {
	id, err := newConfirmID()
	if err != nil {
		return Confirmation{}, err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	s := m.byTerminal(tid)
	if s == nil {
		return Confirmation{}, ErrNoTerminal
	}
	now := m.now()
	if c := s.confirm; c != nil && c.state == ConfirmPending {
		if now.Before(c.expires) {
			return Confirmation{}, ErrConfirmationPending
		}
		m.closeLocked(s, c, ConfirmExpired)
	}
	if c := s.confirm; c != nil {
		if c.closed.IsZero() {
			return Confirmation{}, ErrConfirmationPending
		}
		if now.Before(c.asked.Add(confirmGap)) {
			return Confirmation{}, ErrTooSoon
		}
	}
	c := &confirmation{id: id, action: a, asked: now, expires: now.Add(confirmTTL), state: ConfirmPending}
	c.timer = time.AfterFunc(confirmTTL, func() { m.expire(s, c) })
	s.confirm = c
	expires := c.expires.UTC().Format(time.RFC3339)
	if a.Action == ActionTransport {
		s.note(struct {
			Type            string          `json:"type"`
			ID              string          `json:"id"`
			Action          string          `json:"action"`
			Module          string          `json:"module"`
			All             bool            `json:"all"`
			ExpiresAt       string          `json:"expires_at"`
			PlanID          string          `json:"plan_id"`
			WithDepartments bool            `json:"with_departments"`
			Steps           []Step          `json:"steps"`
			Roles           []RoleStep      `json:"roles"`
			Structure       []StructureStep `json:"structure"`
		}{"confirm", c.id, a.Action, a.Module, a.All, expires, a.PlanID, a.WithDepartments, nonNil(a.Steps), roleSteps(a.Roles), structureSteps(a.Structure)})
	} else {
		s.note(struct {
			Type      string `json:"type"`
			ID        string `json:"id"`
			Action    string `json:"action"`
			Module    string `json:"module"`
			All       bool   `json:"all"`
			ExpiresAt string `json:"expires_at"`
		}{"confirm", c.id, a.Action, a.Module, a.All, expires})
	}
	m.log.Info("terminal: confirmation asked for", "session", s.id, "confirmation", c.id, "action", a.Action, "module", a.Module, "all", a.All)
	return Confirmation{ID: c.id, Action: a, ExpiresAt: c.expires}, nil
}

// expire closes c once its time is up, unless it is closed already.
func (m *Manager) expire(s *session, c *confirmation) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if s.confirm == c && c.state == ConfirmPending {
		m.closeLocked(s, c, ConfirmExpired)
	}
}

// closeLocked closes the pending confirmation c of s with state and tells
// the browser. The caller holds m.mu.
func (m *Manager) closeLocked(s *session, c *confirmation, state string) {
	c.state, c.closed = state, m.now()
	c.timer.Stop()
	s.note(struct {
		Type  string `json:"type"`
		ID    string `json:"id"`
		State string `json:"state"`
	}{"confirm_closed", c.id, state})
	if state != ConfirmConfirmed {
		m.log.Info("terminal: confirmation closed", "session", s.id, "confirmation", c.id, "state", state)
	}
}

// expireLocked closes c as expired if its time is up; the caller holds
// m.mu.
func (m *Manager) expireLocked(s *session, c *confirmation) {
	if c.state == ConfirmPending && !m.now().Before(c.expires) {
		m.closeLocked(s, c, ConfirmExpired)
	}
}

// cancelConfirmation cancels the pending confirmation of s at its end.
func (m *Manager) cancelConfirmation(s *session) {
	m.mu.Lock()
	defer m.mu.Unlock()
	s.ended = true
	if c := s.confirm; c != nil && c.state == ConfirmPending {
		m.closeLocked(s, c, ConfirmCancelled)
	}
}

// byTerminal returns the running session of terminal tid; the caller
// holds m.mu.
func (m *Manager) byTerminal(tid string) *session {
	for _, s := range m.active {
		if s.tid == tid && tid != "" && !s.ended {
			return s
		}
	}
	return nil
}

// byConfirmation returns the session with confirmation id; the caller
// holds m.mu.
func (m *Manager) byConfirmation(id string) (*session, *confirmation) {
	for _, s := range m.active {
		if c := s.confirm; c != nil && c.id == id {
			return s, c
		}
	}
	return nil, nil
}

// serveConfirmation answers ConfirmPath+{id}: GET and DELETE of the shell
// on core.sock of its own terminal, POST (confirm) and DELETE (reject) of
// the browser that opened the terminal.
func (m *Manager) serveConfirmation(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimPrefix(r.URL.Path, ConfirmPath)
	if !validConfirmID(id) {
		writeError(w, http.StatusNotFound, "not_found")
		return
	}
	if tid, ok := auth.TerminalOf(r.Context()); ok {
		m.serveShell(w, r, tid, id)
		return
	}
	switch r.Method {
	case http.MethodPost, http.MethodDelete:
		m.serveBrowser(w, r, id)
	default:
		writeError(w, http.StatusNotFound, "not_found")
	}
}

type confirmStateJSON struct {
	ID        string `json:"id"`
	Action    string `json:"action"`
	Module    string `json:"module"`
	All       bool   `json:"all"`
	ExpiresAt string `json:"expires_at"`
	State     string `json:"state"`
	Job       string `json:"job,omitempty"`
	Code      string `json:"code,omitempty"`
	// Done: confirmed and run to its end without a job, as a transport
	// of role steps only.
	Done bool `json:"done,omitempty"`
}

func stateOf(c *confirmation) confirmStateJSON {
	return confirmStateJSON{ID: c.id, Action: c.action.Action, Module: c.action.Module, All: c.action.All,
		ExpiresAt: c.expires.UTC().Format(time.RFC3339), State: c.state, Job: c.job, Code: c.code,
		Done: c.state == ConfirmConfirmed && c.job == "" && !c.closed.IsZero()}
}

// serveShell answers GET (the state) and DELETE (cancel) of the shell of
// terminal tid; a confirmation of another terminal is not found.
func (m *Manager) serveShell(w http.ResponseWriter, r *http.Request, tid, id string) {
	if r.Method != http.MethodGet && r.Method != http.MethodDelete {
		writeError(w, http.StatusNotFound, "not_found")
		return
	}
	sess, err := m.opts.Sessions.CurrentSession(r)
	if err != nil {
		writeError(w, http.StatusUnauthorized, "unauthenticated")
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	s := m.byTerminal(tid)
	if s == nil || s.account != sess.AccountID || s.confirm == nil || s.confirm.id != id {
		writeError(w, http.StatusNotFound, "not_found")
		return
	}
	c := s.confirm
	m.expireLocked(s, c)
	// A confirmed action that is being started has no closed time yet: the
	// shell sees it as confirmed without a job and keeps waiting.
	if !c.closed.IsZero() && m.now().After(c.closed.Add(confirmKeep)) {
		writeError(w, http.StatusNotFound, "not_found")
		return
	}
	if r.Method == http.MethodDelete {
		if c.state != ConfirmPending {
			writeError(w, http.StatusConflict, "confirmation_closed")
			return
		}
		m.closeLocked(s, c, ConfirmCancelled)
	}
	writeJSON(w, http.StatusOK, stateOf(c))
}

// serveBrowser confirms (POST) or rejects (DELETE) confirmation id. The
// checks run in this order: origin, session, the terminal of this
// session, rights (core.modules.manage, for a transport
// core.transport.apply), fresh confirmation (POST), body (POST), state.
func (m *Manager) serveBrowser(w http.ResponseWriter, r *http.Request, id string) {
	if !m.sameOrigin(r) {
		writeError(w, http.StatusForbidden, "origin_mismatch")
		return
	}
	sess, p, ok := m.principal(w, r)
	if !ok {
		return
	}
	m.mu.Lock()
	s, c := m.byConfirmation(id)
	owned := s != nil && s.parent == sess.ID && s.account == sess.AccountID
	var right access.Right
	if owned {
		right = c.action.right()
	}
	m.mu.Unlock()
	if !owned {
		writeError(w, http.StatusNotFound, "not_found")
		return
	}
	switch _, err := m.opts.Authorizer.Authorize(r, right); {
	case errors.Is(err, access.ErrUnauthenticated):
		writeError(w, http.StatusUnauthorized, "unauthenticated")
		return
	case errors.Is(err, access.ErrForbidden):
		access.WriteForbidden(w, err)
		return
	case err != nil:
		m.log.ErrorContext(r.Context(), "terminal: authorization failed", "err", err)
		writeError(w, http.StatusInternalServerError, "internal")
		return
	}
	confirm := r.Method == http.MethodPost
	var confirmed Action
	if confirm {
		if !p.Fresh {
			writeError(w, http.StatusForbidden, "reauth_required")
			return
		}
		a, ok := readAction(w, r)
		if !ok {
			return
		}
		if !c.action.matches(a) {
			writeError(w, http.StatusConflict, "confirmation_mismatch")
			return
		}
		confirmed = a
	}
	m.mu.Lock()
	m.expireLocked(s, c)
	switch {
	case c.state == ConfirmExpired:
		m.mu.Unlock()
		writeError(w, http.StatusGone, "confirmation_expired")
		return
	case c.state != ConfirmPending:
		m.mu.Unlock()
		writeError(w, http.StatusConflict, "confirmation_closed")
		return
	case !confirm:
		m.closeLocked(s, c, ConfirmRejected)
		m.mu.Unlock()
		w.WriteHeader(http.StatusNoContent)
		return
	}
	// From here on c is confirmed: a second POST, a DELETE or the end of
	// the terminal finds it closed, so the action runs once.
	c.state = ConfirmConfirmed
	c.timer.Stop()
	run := m.run
	// The action as asked for, with what the browser confirmed of it.
	action := c.action
	action.ConfirmStructure, action.ConfirmReach = confirmed.ConfirmStructure, confirmed.ConfirmReach
	m.mu.Unlock()

	var startedID string
	var job any
	status, code := http.StatusServiceUnavailable, "unavailable"
	if run != nil {
		startedID, job, status, code = run(context.WithoutCancel(r.Context()), p, s.id, action)
	}
	m.mu.Lock()
	if code != "" {
		c.code = code
		m.closeLocked(s, c, ConfirmFailed)
	} else {
		c.job = startedID
		m.closeLocked(s, c, ConfirmConfirmed)
	}
	m.mu.Unlock()
	if code != "" {
		m.log.WarnContext(r.Context(), "terminal: a confirmed action was refused", "session", s.id, "confirmation", c.id, "code", code)
		writeError(w, status, code)
		return
	}
	m.log.InfoContext(r.Context(), "terminal: action confirmed", "session", s.id, "confirmation", c.id, "job", startedID)
	writeJSON(w, http.StatusAccepted, struct {
		Job any `json:"job"`
	}{job})
}

// readAction reads the body of a POST: exactly {"action","module","all"},
// for a transport with "plan_id" and, for the structure steps it showed,
// "confirm_structure" and "confirm_reach".
func readAction(w http.ResponseWriter, r *http.Request) (Action, bool) {
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxConfirmBody))
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request")
		return Action{}, false
	}
	var in struct {
		Action           *string        `json:"action"`
		Module           *string        `json:"module"`
		All              *bool          `json:"all"`
		PlanID           *string        `json:"plan_id"`
		ConfirmStructure *bool          `json:"confirm_structure"`
		ConfirmReach     map[string]int `json:"confirm_reach"`
	}
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&in); err != nil || in.Action == nil || in.Module == nil || in.All == nil ||
		(in.PlanID != nil) != (*in.Action == ActionTransport) ||
		(in.PlanID == nil && (in.ConfirmStructure != nil || in.ConfirmReach != nil)) || len(in.ConfirmReach) > MaxStructureSteps {
		writeError(w, http.StatusBadRequest, "invalid_request")
		return Action{}, false
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		writeError(w, http.StatusBadRequest, "invalid_request")
		return Action{}, false
	}
	a := Action{Action: *in.Action, Module: *in.Module, All: *in.All}
	if in.PlanID != nil {
		a.PlanID = *in.PlanID
		a.ConfirmStructure = in.ConfirmStructure != nil && *in.ConfirmStructure
		a.ConfirmReach = in.ConfirmReach
	}
	return a, true
}

// note queues msg for the browser; the pump sends the messages in order.
// A full queue drops it: the browser then misses a dialog, the shell
// still sees the state. The caller holds m.mu.
func (s *session) note(msg any) {
	b, err := json.Marshal(msg)
	if err != nil {
		return
	}
	select {
	case s.notes <- b:
	default:
		s.m.log.Warn("terminal: a message for the browser was dropped", "session", s.id)
	}
}

// newConfirmID returns 128 random bits, hex-encoded.
func newConfirmID() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(b[:]), nil
}

func validConfirmID(id string) bool {
	if len(id) != 32 {
		return false
	}
	_, err := hex.DecodeString(id)
	return err == nil && strings.ToLower(id) == id
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
