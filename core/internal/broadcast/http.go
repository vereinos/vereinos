package broadcast

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"math"
	"mime"
	"net/http"
	"net/netip"
	"strconv"
	"time"

	"github.com/vereinos/vereinos/core/internal/access"
	"github.com/vereinos/vereinos/core/internal/audit"
	"github.com/vereinos/vereinos/core/internal/clientaddr"
	"github.com/vereinos/vereinos/core/internal/mail"
	"github.com/vereinos/vereinos/core/internal/routes"
)

// Where the API is mounted.
const (
	Prefix          = "/api/v1/mail/broadcasts"
	UnsubscribePath = "/api/v1/mail/unsubscribe"
	// ObjectionsPrefix shows the objection of a member to the register.
	ObjectionsPrefix = "/api/v1/mail/objections"
	// MyObjectionPath is the objection of the signed-in member itself.
	MyObjectionPath = "/api/v1/me/mail-objection"
)

// maxBody limits the request bodies (a text of MaxTextLen characters in
// JSON with escapes).
const maxBody = 160 << 10

// unsubscriber is the actor of an objection set through the link.
var unsubscriber = audit.Actor{Type: audit.ActorSystem, ID: "mail.unsubscribe"}

type handler struct {
	svc  *Service
	auth access.Authorizer
	id   access.Identifier
	mux  *routes.Mux
	// addrs limits invalid unsubscribe tokens per client address,
	// members limits valid ones per member.
	addrs   *limiter
	members *limiter
}

// NewHandler serves the runs under Prefix (core.mail.broadcast with its
// scope; sending needs a freshly confirmed session, a mandatory notice the
// right club-wide or core.mail.mandatory as well, see MandatoryAllowed),
// the unsubscribe link under UnsubscribePath (no
// session; invalid tokens are rate-limited per address, valid ones per
// member), the objection of a member under ObjectionsPrefix (read only,
// core.members.read with its scope) and the own objection under
// MyObjectionPath (a session of an account linked to a member). Under
// ObjectionsPrefix the club also records an objection on the member's
// request (PUT, core.members.write with its scope) and withdraws one it
// recorded (DELETE, core.members.write club-wide, freshly confirmed).
func NewHandler(svc *Service, auth access.Authorizer, id access.Identifier) (http.Handler, error) {
	if svc == nil || auth == nil || id == nil {
		return nil, errors.New("broadcast: handler needs a service, an authorizer and an identifier")
	}
	h := &handler{svc: svc, auth: auth, id: id, mux: routes.NewMux(), addrs: newLimiter(unsubscribePerMin, svc.now, false),
		members: newLimiter(unsubscribePerMin, svc.now, true)}
	h.mux.HandleFunc("GET "+Prefix+"/targets", h.authorized(h.targets))
	h.mux.HandleFunc("POST "+Prefix+"/preview", h.authorized(h.preview))
	h.mux.HandleFunc("POST "+Prefix, h.authorized(h.create))
	h.mux.HandleFunc("GET "+Prefix, h.authorized(h.list))
	h.mux.HandleFunc("POST "+Prefix+"/{id}/cancel", h.authorized(h.cancel))
	h.mux.HandleFunc("POST "+Prefix+"/{id}/pause", h.authorized(h.pause))
	h.mux.HandleFunc("POST "+Prefix+"/{id}/resume", h.authorized(h.resume))
	h.mux.HandleFunc("POST "+UnsubscribePath, h.unsubscribeJSON)
	h.mux.HandleFunc("POST "+UnsubscribePath+"/{token}", h.unsubscribeOneClick)
	h.mux.HandleFunc("GET "+ObjectionsPrefix+"/{member_id}", h.memberObjection)
	h.mux.HandleFunc("PUT "+ObjectionsPrefix+"/{member_id}", h.objectForMember)
	h.mux.HandleFunc("DELETE "+ObjectionsPrefix+"/{member_id}", h.withdrawForMember)
	h.mux.HandleFunc("GET "+MyObjectionPath, h.mine(h.myObjection))
	h.mux.HandleFunc("PUT "+MyObjectionPath, h.mine(h.objectMyself))
	h.mux.HandleFunc("DELETE "+MyObjectionPath, h.mine(h.withdrawMine))
	return h, nil
}

func (h *handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	h.mux.ServeHTTP(w, r)
}

type caller struct {
	p  access.Principal
	sc access.Scope
}

func (c caller) actor() audit.Actor { return audit.Actor{Type: audit.ActorUser, ID: c.p.ID} }

// authorized runs next for a principal who holds core.mail.broadcast
// somewhere, with the scope it holds it in.
func (h *handler) authorized(next func(http.ResponseWriter, *http.Request, caller)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p, sc, err := access.AuthorizeScope(h.auth, r, access.MailBroadcast)
		switch {
		case err == nil:
		case errors.Is(err, access.ErrForbidden):
			access.WriteForbidden(w, err)
			return
		case errors.Is(err, access.ErrUnauthenticated):
			writeError(w, http.StatusUnauthorized, "unauthenticated", nil)
			return
		default:
			slog.ErrorContext(r.Context(), "broadcast api: authorization failed", "err", err)
			writeError(w, http.StatusInternalServerError, "internal", nil)
			return
		}
		next(w, r, caller{p: p, sc: sc})
	}
}

type optionJSON struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

func options(os []Option) []optionJSON {
	out := make([]optionJSON, 0, len(os))
	for _, o := range os {
		out = append(out, optionJSON{ID: o.ID, Name: o.Name})
	}
	return out
}

// departmentJSON is a department as a target; mandatory says whether the
// caller may send a mandatory notice to it.
type departmentJSON struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Mandatory bool   `json:"mandatory"`
}

// Where the caller may send a mandatory notice, the field "mandatory" of
// GET Prefix/targets.
const (
	mandatoryClub        = "club"
	mandatoryDepartments = "departments"
	mandatoryNone        = "none"
)

// mandatoryScope returns where the caller holds core.mail.mandatory;
// nothing if it does not or the check fails (fail-closed). With
// core.mail.broadcast club-wide it is not needed and not asked.
func (h *handler) mandatoryScope(r *http.Request, c caller) access.Scope {
	if c.sc.All {
		return access.Scope{}
	}
	_, msc, err := access.AuthorizeScope(h.auth, r, access.MailMandatory)
	if err != nil {
		if !errors.Is(err, access.ErrForbidden) {
			slog.ErrorContext(r.Context(), "broadcast api: checking core.mail.mandatory failed", "err", err)
		}
		return access.Scope{}
	}
	return msc
}

func (h *handler) targets(w http.ResponseWriter, r *http.Request, c caller) {
	depts, grps, err := h.svc.Targets(r.Context(), c.sc, h.mandatoryScope(r, c))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	mailbox := "ready"
	switch err := h.svc.mailboxReady(r.Context()); {
	case errors.Is(err, mail.ErrNotConfigured):
		mailbox = "not_configured"
	case errors.Is(err, mail.ErrPasswordMissing):
		mailbox = "password_missing"
	case err != nil:
		h.fail(w, r, err)
		return
	}
	mandatory := mandatoryNone
	if c.sc.All {
		mandatory = mandatoryClub
	}
	deptsJSON := make([]departmentJSON, 0, len(depts))
	for _, d := range depts {
		deptsJSON = append(deptsJSON, departmentJSON(d))
		if d.Mandatory && mandatory == mandatoryNone {
			mandatory = mandatoryDepartments
		}
	}
	// mailbox says whether a run could go out at all, so the page shows a
	// hint instead of the form; the settings themselves need core.club.write.
	writeJSON(w, http.StatusOK, struct {
		Departments []departmentJSON `json:"departments"`
		Groups      []optionJSON     `json:"groups"`
		Mailbox     string           `json:"mailbox"`
		Mandatory   string           `json:"mandatory"`
	}{deptsJSON, options(grps), mailbox, mandatory})
}

// targetJSON is {"kind":"department"|"group","id":…} or {"kind":"club","id":""}.
type targetJSON struct {
	Kind string `json:"kind"`
	ID   string `json:"id"`
}

func (h *handler) preview(w http.ResponseWriter, r *http.Request, c caller) {
	var in struct {
		Target    *targetJSON `json:"target"`
		Mandatory bool        `json:"mandatory"`
	}
	if !decode(w, r, &in) {
		return
	}
	if in.Target == nil {
		writeError(w, http.StatusBadRequest, "invalid", map[string]any{"target": CodeRequired})
		return
	}
	n, err := h.svc.Preview(r.Context(), c.sc, h.mandatoryScope(r, c), Target(*in.Target), in.Mandatory)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]int{"recipients": n.Recipients, "no_address": n.NoAddress, "objected": n.Objected})
}

func (h *handler) create(w http.ResponseWriter, r *http.Request, c caller) {
	if !c.p.Fresh {
		writeError(w, http.StatusForbidden, "reauth_required", nil)
		return
	}
	var in struct {
		Target    *targetJSON `json:"target"`
		Subject   string      `json:"subject"`
		Text      string      `json:"text"`
		Lang      string      `json:"lang"`
		Mandatory bool        `json:"mandatory"`
		Basis     string      `json:"basis"`
	}
	if !decode(w, r, &in) {
		return
	}
	if in.Target == nil {
		in.Target = &targetJSON{}
	}
	var msc access.Scope
	if in.Mandatory {
		msc = h.mandatoryScope(r, c)
	}
	id, err := h.svc.Create(r.Context(), c.actor(), c.sc, msc, NewRun{Target: Target(*in.Target), Subject: in.Subject, Text: in.Text, Lang: in.Lang,
		Mandatory: in.Mandatory, Basis: in.Basis})
	if err != nil {
		h.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]string{"id": id})
}

type runJSON struct {
	ID               string     `json:"id"`
	CreatedBy        string     `json:"created_by"`
	Target           targetJSON `json:"target"`
	TargetName       string     `json:"target_name"`
	Mandatory        bool       `json:"mandatory"`
	Lang             string     `json:"lang"`
	Status           string     `json:"status"`
	Recipients       int        `json:"recipients"`
	Sent             int        `json:"sent"`
	Failed           int        `json:"failed"`
	SkippedObjection int        `json:"skipped_objection"`
	SkippedNoAddress int        `json:"skipped_no_address"`
	CreatedAt        time.Time  `json:"created_at"`
	FinishedAt       *time.Time `json:"finished_at"`
	// RetryAt is when the next member waiting after a temporary failure
	// is tried again; null if none waits.
	RetryAt *time.Time `json:"retry_at"`
	// PausedAt is when the run was paused; null unless it is.
	PausedAt *time.Time `json:"paused_at"`
}

func (h *handler) list(w http.ResponseWriter, r *http.Request, c caller) {
	runs, err := h.svc.List(r.Context(), c.sc, c.p.ID)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	out := make([]runJSON, 0, len(runs))
	for _, run := range runs {
		j := runJSON{ID: run.ID, CreatedBy: run.CreatedBy, Target: targetJSON(run.Target), TargetName: run.TargetName, Mandatory: run.Mandatory, Lang: run.Lang,
			Status: run.Status, Recipients: run.Recipients, Sent: run.Sent, Failed: run.Failed, SkippedObjection: run.SkippedObjection,
			SkippedNoAddress: run.SkippedNoAddress, CreatedAt: run.CreatedAt}
		if !run.FinishedAt.IsZero() {
			j.FinishedAt = &run.FinishedAt
		}
		if !run.RetryAt.IsZero() {
			j.RetryAt = &run.RetryAt
		}
		if !run.PausedAt.IsZero() {
			j.PausedAt = &run.PausedAt
		}
		out = append(out, j)
	}
	writeJSON(w, http.StatusOK, map[string]any{"runs": out})
}

func (h *handler) cancel(w http.ResponseWriter, r *http.Request, c caller) {
	if err := h.svc.Cancel(r.Context(), c.actor(), c.sc, r.PathValue("id")); err != nil {
		h.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *handler) pause(w http.ResponseWriter, r *http.Request, c caller) {
	if err := h.svc.Pause(r.Context(), c.actor(), c.sc, r.PathValue("id")); err != nil {
		h.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *handler) resume(w http.ResponseWriter, r *http.Request, c caller) {
	if err := h.svc.Resume(r.Context(), c.actor(), c.sc, r.PathValue("id")); err != nil {
		h.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// unsubscribePerMin is how many unsubscribe requests with an invalid token
// one address, and with a valid token one member, may send per minute.
const unsubscribePerMin = 10

// unsubscribeJSON answers POST UnsubscribePath {"token": "…"} from the page
// of the web app with 204, whatever the token.
func (h *handler) unsubscribeJSON(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Token string `json:"token"`
	}
	if !decode(w, r, &in) {
		return
	}
	h.unsubscribe(w, r, in.Token)
}

// unsubscribeOneClick answers the POST of a mail program (RFC 8058) to the
// URL of List-Unsubscribe with 204, whatever the token. The body
// ("List-Unsubscribe=One-Click") is not needed.
func (h *handler) unsubscribeOneClick(w http.ResponseWriter, r *http.Request) {
	_, _ = io.Copy(io.Discard, http.MaxBytesReader(w, r.Body, 1<<10))
	h.unsubscribe(w, r, r.PathValue("token"))
}

// unsubscribe checks the MAC before any limit. One-click requests of a
// large mail provider come from few addresses, so a valid token is only
// limited per member (it is idempotent and cannot be forged without the
// key); only invalid tokens count against the client address. A token that
// is not valid, of a member that no longer exists or who objected before
// changes nothing; the caller cannot tell these apart.
func (h *handler) unsubscribe(w http.ResponseWriter, r *http.Request, token string) {
	id, valid := h.svc.memberOf(token)
	if !valid {
		if h.allow(w, h.addrs, addrKey(clientaddr.From(r))) {
			w.WriteHeader(http.StatusNoContent)
		}
		return
	}
	if !h.allow(w, h.members, id) {
		return
	}
	if _, err := h.svc.Object(r.Context(), unsubscriber, id, SourceLink); err != nil {
		// Neither path nor token: the path holds the token.
		slog.ErrorContext(r.Context(), "broadcast: recording an objection failed", "err", err)
		writeError(w, http.StatusInternalServerError, "internal", nil)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *handler) allow(w http.ResponseWriter, l *limiter, key string) bool {
	ok, wait := l.allow(key)
	if !ok {
		w.Header().Set("Retry-After", strconv.Itoa(max(1, int(math.Ceil(wait.Seconds())))))
		writeError(w, http.StatusTooManyRequests, "too_many_requests", nil)
	}
	return ok
}

// fail answers a service error; nothing in it names an address, a
// subject, a text or a token.
func (h *handler) fail(w http.ResponseWriter, r *http.Request, err error) {
	var verr *ValidationError
	switch {
	case errors.As(err, &verr):
		fields := make(map[string]any, len(verr.Fields))
		for k, v := range verr.Fields {
			fields[k] = v
		}
		writeError(w, http.StatusBadRequest, "invalid", fields)
	case errors.Is(err, ErrNotFound), errors.Is(err, ErrNoMember):
		writeError(w, http.StatusNotFound, "not_found", nil)
	case errors.Is(err, ErrMandatoryScoped):
		// What is missing is core.mail.mandatory for the target (or
		// core.mail.broadcast club-wide).
		access.WriteForbidden(w, access.Forbidden(access.MailMandatory))
	case errors.Is(err, ErrRateLimited):
		var fields map[string]any
		var rerr *RateLimitError
		if errors.As(err, &rerr) {
			fields = map[string]any{"limit": rerr.Limit, "max": rerr.Max}
		}
		writeError(w, http.StatusTooManyRequests, "rate_limited", fields)
	case errors.Is(err, ErrNoRecipients):
		writeError(w, http.StatusConflict, "no_recipients", nil)
	case errors.Is(err, ErrFinished):
		writeError(w, http.StatusConflict, "finished", nil)
	case errors.Is(err, ErrNotAdminSource):
		writeError(w, http.StatusConflict, "not_admin_source", nil)
	case errors.Is(err, mail.ErrNotConfigured):
		writeError(w, http.StatusConflict, "not_configured", nil)
	case errors.Is(err, mail.ErrPasswordMissing):
		writeError(w, http.StatusConflict, "password_missing", nil)
	default:
		slog.ErrorContext(r.Context(), "broadcast api: request failed", "method", r.Method, "err", err)
		writeError(w, http.StatusInternalServerError, "internal", nil)
	}
}

// decode reads exactly one JSON object of at most maxBody bytes into v and
// rejects unknown fields. On failure it has written the response.
func decode(w http.ResponseWriter, r *http.Request, v any) bool {
	if mt, _, err := mime.ParseMediaType(r.Header.Get("Content-Type")); err != nil || mt != "application/json" {
		writeError(w, http.StatusUnsupportedMediaType, "unsupported_media_type", nil)
		return false
	}
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBody))
	dec.DisallowUnknownFields()
	err := dec.Decode(v)
	if err == nil {
		if _, tokErr := dec.Token(); tokErr != io.EOF {
			err = errors.New("data after the JSON object")
		}
	}
	if err == nil {
		return true
	}
	if mbe := (*http.MaxBytesError)(nil); errors.As(err, &mbe) {
		writeError(w, http.StatusRequestEntityTooLarge, "too_large", nil)
		return false
	}
	// The decoder's message may quote the input, so it is not passed on.
	writeError(w, http.StatusBadRequest, "invalid_body", nil)
	return false
}

type errorJSON struct {
	Error  string         `json:"error"`
	Fields map[string]any `json:"fields,omitempty"`
}

func writeError(w http.ResponseWriter, status int, code string, fields map[string]any) {
	writeJSON(w, status, errorJSON{Error: code, Fields: fields})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// addrKey is the bucket of a client address; IPv6 per /64, requests
// without a valid address share one bucket.
func addrKey(addr netip.Addr) string {
	if !addr.IsValid() {
		return ""
	}
	addr = addr.Unmap().WithZone("")
	if addr.Is6() {
		p, _ := addr.Prefix(64)
		return p.String()
	}
	return addr.String()
}

// objectionJSON is the objection of a member: since when and how it came
// in (link, admin or self).
type objectionJSON struct {
	Since  time.Time `json:"since"`
	Source string    `json:"source"`
}

func objectionOf(o *Objection) *objectionJSON {
	if o == nil {
		return nil
	}
	return &objectionJSON{Since: o.CreatedAt, Source: o.Source}
}

// memberObjection answers GET ObjectionsPrefix/{member_id} for
// core.members.read with a scope that covers the member (any other member
// is 404, as in the register): the objection of the member or null, and
// what the caller may do. can_set: core.members.write with a scope that
// covers the member; can_withdraw: core.members.write club-wide and an
// objection the club recorded. has_account, only with can_set, says
// whether the member can withdraw the objection itself.
func (h *handler) memberObjection(w http.ResponseWriter, r *http.Request) {
	id, _, ok := h.memberInScope(w, r, access.MembersRead)
	if !ok {
		return
	}
	o, err := h.svc.ObjectionOf(r.Context(), id)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	var out struct {
		Objection   *objectionJSON `json:"objection"`
		CanSet      bool           `json:"can_set"`
		CanWithdraw bool           `json:"can_withdraw"`
		HasAccount  bool           `json:"has_account"`
	}
	out.Objection = objectionOf(o)
	wsc := h.writeScope(r)
	if !wsc.Empty() {
		in, err := h.svc.InScope(r.Context(), wsc, id)
		if err != nil {
			h.fail(w, r, err)
			return
		}
		out.CanSet = in
		out.CanWithdraw = wsc.All && o != nil && o.Source == SourceAdmin
	}
	if out.CanSet {
		if out.HasAccount, err = h.svc.HasAccount(r.Context(), id); err != nil {
			h.fail(w, r, err)
			return
		}
	}
	writeJSON(w, http.StatusOK, out)
}

// writeScope returns where the caller holds core.members.write; nothing if
// it does not or the check fails (fail-closed).
func (h *handler) writeScope(r *http.Request) access.Scope {
	_, sc, err := access.AuthorizeScope(h.auth, r, access.MembersWrite)
	if err != nil {
		if !errors.Is(err, access.ErrForbidden) && !errors.Is(err, access.ErrUnauthenticated) {
			slog.ErrorContext(r.Context(), "broadcast api: checking core.members.write failed", "err", err)
		}
		return access.Scope{}
	}
	return sc
}

// objectForMember answers PUT ObjectionsPrefix/{member_id}: the club
// records the objection on the member's request (source admin), for
// core.members.write with a scope that covers the member. It only stops
// mail, so a scope is enough. An objection that is there already stays as
// it is; the answer is the objection as it stands.
func (h *handler) objectForMember(w http.ResponseWriter, r *http.Request) {
	id, c, ok := h.memberInScope(w, r, access.MembersWrite)
	if !ok {
		return
	}
	if _, err := h.svc.Object(r.Context(), c.actor(), id, SourceAdmin); err != nil {
		h.fail(w, r, err)
		return
	}
	o, err := h.svc.ObjectionOf(r.Context(), id)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	if o == nil {
		// Erased in between.
		writeError(w, http.StatusNotFound, "not_found", nil)
		return
	}
	writeJSON(w, http.StatusOK, objectionOf(o))
}

// withdrawForMember answers DELETE ObjectionsPrefix/{member_id}: the club
// takes back an objection it recorded. It opens mail again, so it needs
// core.members.write club-wide and a freshly confirmed session; one the
// member set itself is 409 not_admin_source. Without an objection it is
// 204 as well.
func (h *handler) withdrawForMember(w http.ResponseWriter, r *http.Request) {
	id, c, ok := h.memberInScope(w, r, access.MembersWrite)
	if !ok {
		return
	}
	switch {
	case !c.sc.All:
		access.WriteForbidden(w, access.Forbidden(access.MembersWrite))
		return
	case !c.p.Fresh:
		writeError(w, http.StatusForbidden, "reauth_required", nil)
		return
	}
	if _, err := h.svc.WithdrawAdmin(r.Context(), c.actor(), id); err != nil {
		h.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// memberInScope authorizes right with its scope and returns the member of
// the path if the scope covers it; else it has answered (404 for a member
// outside the scope, as in the register).
func (h *handler) memberInScope(w http.ResponseWriter, r *http.Request, right access.Right) (string, caller, bool) {
	p, sc, err := access.AuthorizeScope(h.auth, r, right)
	switch {
	case err == nil:
	case errors.Is(err, access.ErrForbidden):
		access.WriteForbidden(w, err)
		return "", caller{}, false
	case errors.Is(err, access.ErrUnauthenticated):
		writeError(w, http.StatusUnauthorized, "unauthenticated", nil)
		return "", caller{}, false
	default:
		h.fail(w, r, err)
		return "", caller{}, false
	}
	id := r.PathValue("member_id")
	in, err := h.svc.InScope(r.Context(), sc, id)
	if err != nil {
		h.fail(w, r, err)
		return "", caller{}, false
	}
	if !in {
		writeError(w, http.StatusNotFound, "not_found", nil)
		return "", caller{}, false
	}
	return id, caller{p: p, sc: sc}, true
}

// mine runs next for a signed-in account with the member it is linked
// to; an account without member gets 404.
func (h *handler) mine(next func(http.ResponseWriter, *http.Request, audit.Actor, string)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p, err := h.id.Identify(r)
		if errors.Is(err, access.ErrUnauthenticated) {
			writeError(w, http.StatusUnauthorized, "unauthenticated", nil)
			return
		}
		if err != nil {
			h.fail(w, r, err)
			return
		}
		member, err := h.svc.MemberOfAccount(r.Context(), p.ID)
		if err != nil {
			h.fail(w, r, err)
			return
		}
		next(w, r, audit.Actor{Type: audit.ActorUser, ID: p.ID}, member)
	}
}

func (h *handler) myObjection(w http.ResponseWriter, r *http.Request, _ audit.Actor, member string) {
	o, err := h.svc.ObjectionOf(r.Context(), member)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, objectionOf(o))
}

// objectMyself sets the objection with source self; an objection that
// is there already stays as it is.
func (h *handler) objectMyself(w http.ResponseWriter, r *http.Request, by audit.Actor, member string) {
	if _, err := h.svc.Object(r.Context(), by, member, SourceSelf); err != nil {
		h.fail(w, r, err)
		return
	}
	h.myObjection(w, r, by, member)
}

func (h *handler) withdrawMine(w http.ResponseWriter, r *http.Request, by audit.Actor, member string) {
	if _, err := h.svc.Withdraw(r.Context(), by, member); err != nil {
		h.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
