// Package api is the JSON API of the chat for signed-in people, under
// /api/v1. Every call needs a session. Writing calls need
// Content-Type: application/json and Origin = the module's address (no
// cross-site requests), may carry at most 16 KiB and at most 10 per second
// and subject (burst 30). Who is not a member of a conversation gets 404
// for it, as if it did not exist. Answers carry error codes, no texts.
// Files come in pieces as application/octet-stream (files.go).
//
// After a new message the members who are not present and have not muted
// the conversation hear of it through the core, at most once per
// NoticeInterval and conversation, without its text (notify.go). Whatever
// changes someone's sum of unread messages marks them for the counter of
// the top bar (Options.Counter), which reports in the background.
package api

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/vereinos/vereinos/modules/chat/internal/counter"
	"github.com/vereinos/vereinos/modules/chat/internal/directory"
	"github.com/vereinos/vereinos/modules/chat/internal/events"
	"github.com/vereinos/vereinos/modules/chat/internal/files"
	"github.com/vereinos/vereinos/modules/chat/internal/notify"
	"github.com/vereinos/vereinos/modules/chat/internal/roles"
	"github.com/vereinos/vereinos/modules/chat/internal/store"
	subj "github.com/vereinos/vereinos/modules/chat/internal/subject"
)

// Limits of the API.
const (
	MaxBody        = 16 << 10
	MaxMessage     = 4000
	MaxName        = 80
	MaxDescription = 500
	MaxMembers     = 1000
	DefaultPage    = 50
	MaxPage        = 200
	// Hits of a search page.
	DefaultSearchPage = 20
	MaxSearchPage     = 50
	// SearchTimeout bounds one search query.
	SearchTimeout = 2 * time.Second
)

// Authenticator finds the subject of a request's session.
type Authenticator interface {
	Subject(r *http.Request) (string, bool)
}

// Directory is the member directory of the core (*directory.Directory).
type Directory interface {
	People(ctx context.Context) ([]directory.Person, bool)
	Name(ctx context.Context, subject string) (name string, found, available bool)
	Check(ctx context.Context, subjects []string) (found, available bool)
}

// Roles is the role directory of the core (*roles.Directory).
type Roles interface {
	Of(ctx context.Context, subject string) ([]roles.Role, bool)
	Lookup(ctx context.Context, id, subject string) (r roles.Role, found, available bool)
}

// Options of the API; zero values take the defaults.
type Options struct {
	ModuleURL string    // the only Origin allowed to write
	CoreURL   string    // public address of the core, for the top bar (GET /me)
	Directory Directory // nil: no directory, only accounts that signed in can be added
	Roles     Roles     // nil: no role groups (roles_unavailable)
	Now       func() time.Time
	Rate      float64 // writes per second and subject, default 10
	Burst     int     // default 30
	// Files is the storage of attachments (required).
	Files        *files.Dir
	MaxFileBytes int64 // largest file, default DefaultMaxFileBytes
	QuotaBytes   int64 // all files together, default DefaultQuotaBytes
	// Notify sends notices of new messages to the core; nil: none.
	Notify *notify.Sender
	// Counter reports the sums of unread messages to the core; nil: none.
	Counter *counter.Reporter
	// SearchTimeout bounds one search query, default SearchTimeout.
	SearchTimeout time.Duration
}

// API serves /api/v1.
type API struct {
	store *store.Store
	hub   *events.Hub
	auth  Authenticator
	opts  Options
	limit *limiter
	slots *uploadSlots
}

// New returns the API.
func New(st *store.Store, hub *events.Hub, auth Authenticator, opts Options) *API {
	if opts.Now == nil {
		opts.Now = time.Now
	}
	if opts.Rate <= 0 {
		opts.Rate = 10
	}
	if opts.Burst <= 0 {
		opts.Burst = 30
	}
	if opts.MaxFileBytes <= 0 {
		opts.MaxFileBytes = DefaultMaxFileBytes
	}
	if opts.QuotaBytes <= 0 {
		opts.QuotaBytes = DefaultQuotaBytes
	}
	if opts.SearchTimeout <= 0 {
		opts.SearchTimeout = SearchTimeout
	}
	return &API{
		store: st, hub: hub, auth: auth, opts: opts,
		limit: newLimiter(opts.Rate, opts.Burst, opts.Now), slots: newUploadSlots(),
	}
}

type handler func(w http.ResponseWriter, r *http.Request, subject string)

// Register adds the routes to mux.
func (a *API) Register(mux *http.ServeMux) {
	mux.Handle("GET /api/v1/me", a.read(a.me))
	mux.Handle("GET /api/v1/people", a.read(a.people))
	mux.Handle("GET /api/v1/roles", a.read(a.roles))
	mux.Handle("GET /api/v1/conversations", a.read(a.conversations))
	mux.Handle("POST /api/v1/conversations/direct", a.write(a.createDirect))
	mux.Handle("POST /api/v1/conversations/groups", a.write(a.createGroup))
	mux.Handle("PATCH /api/v1/conversations/{id}", a.write(a.updateGroup))
	mux.Handle("POST /api/v1/conversations/{id}/members", a.write(a.addMember))
	mux.Handle("DELETE /api/v1/conversations/{id}/members/{subject}", a.write(a.removeMember))
	mux.Handle("PUT /api/v1/conversations/{id}/lead", a.write(a.transferLead))
	mux.Handle("GET /api/v1/conversations/{id}/messages", a.read(a.messages))
	mux.Handle("POST /api/v1/conversations/{id}/messages", a.write(a.postMessage))
	mux.Handle("POST /api/v1/conversations/{id}/read", a.write(a.markRead))
	mux.Handle("PUT /api/v1/conversations/{id}/mute", a.write(a.mute))
	mux.Handle("PATCH /api/v1/messages/{id}", a.write(a.editMessage))
	mux.Handle("DELETE /api/v1/messages/{id}", a.write(a.deleteMessage))
	mux.Handle("POST /api/v1/conversations/{id}/uploads", a.write(a.createUpload))
	mux.Handle("PUT /api/v1/uploads/{id}", a.upload(a.putChunk))
	mux.Handle("PUT /api/v1/uploads/{id}/thumbnail", a.upload(a.putThumbnail))
	mux.Handle("DELETE /api/v1/uploads/{id}", a.write(a.deleteUpload))
	mux.Handle("GET /api/v1/files/{id}", a.read(a.getFile(false)))
	mux.Handle("GET /api/v1/files/{id}/thumbnail", a.read(a.getFile(true)))
	mux.Handle("GET /api/v1/search", a.read(a.search))
	mux.Handle("POST /api/v1/presence", a.write(a.presence))
	mux.Handle("GET /api/v1/events", a.read(func(w http.ResponseWriter, r *http.Request, subject string) {
		// A long stream asks at every heartbeat whether its session still
		// holds: sign-out and expiry end it within one heartbeat.
		a.hub.Serve(w, r, subject, func() bool { s, ok := a.auth.Subject(r); return ok && s == subject })
	}))
	mux.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) { writeError(w, http.StatusNotFound, "not_found") })
}

func (a *API) read(h handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		subject, ok := a.auth.Subject(r)
		if !ok {
			writeError(w, http.StatusUnauthorized, "not_signed_in")
			return
		}
		h(w, r, subject)
	})
}

func (a *API) write(h handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if a.opts.ModuleURL == "" || r.Header.Get("Origin") != a.opts.ModuleURL {
			writeError(w, http.StatusForbidden, "origin_not_allowed")
			return
		}
		if mt, _, err := mime.ParseMediaType(r.Header.Get("Content-Type")); err != nil || mt != "application/json" {
			writeError(w, http.StatusForbidden, "json_required")
			return
		}
		subject, ok := a.auth.Subject(r)
		if !ok {
			writeError(w, http.StatusUnauthorized, "not_signed_in")
			return
		}
		if !a.limit.allow(subject) {
			w.Header().Set("Retry-After", "1")
			writeError(w, http.StatusTooManyRequests, "rate_limited")
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, MaxBody)
		h(w, r, subject)
	})
}

// decode reads the JSON body into v. It answers the request itself and
// returns false if the body is too large, not UTF-8 or not the expected
// JSON. encoding/json would silently replace invalid UTF-8, so the raw
// bytes are checked first.
func decode(w http.ResponseWriter, r *http.Request, v any) bool {
	raw, err := io.ReadAll(r.Body)
	if err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			writeError(w, http.StatusRequestEntityTooLarge, "too_large")
			return false
		}
		writeError(w, http.StatusBadRequest, "invalid_json")
		return false
	}
	if !utf8.Valid(raw) {
		writeError(w, http.StatusBadRequest, "invalid_utf8")
		return false
	}
	dec := json.NewDecoder(strings.NewReader(string(raw)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil || dec.More() {
		writeError(w, http.StatusBadRequest, "invalid_json")
		return false
	}
	return true
}

// validText checks text typed by a person: valid UTF-8, between min and
// max characters (runes), no control characters except line feed and tab
// (only if multiline), and, if min > 0, not only white space.
func validText(s string, min, max int, multiline bool) bool {
	if !utf8.ValidString(s) {
		return false
	}
	if n := utf8.RuneCountInString(s); n < min || n > max {
		return false
	}
	for _, r := range s {
		if (r == '\n' || r == '\t') && multiline {
			continue
		}
		if unicode.IsControl(r) {
			return false
		}
	}
	return min == 0 || strings.TrimSpace(s) != ""
}

func pathID(r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	return id, err == nil && id > 0
}

// storeError answers the errors of the store.
func storeError(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, store.ErrNotFound):
		writeError(w, http.StatusNotFound, "not_found")
	case errors.Is(err, store.ErrForbidden):
		writeError(w, http.StatusForbidden, "forbidden")
	case errors.Is(err, store.ErrUnknownSubject):
		writeError(w, http.StatusBadRequest, "unknown_subject")
	case errors.Is(err, store.ErrSelf):
		writeError(w, http.StatusBadRequest, "self")
	case errors.Is(err, store.ErrNotGroup):
		writeError(w, http.StatusBadRequest, "not_a_group")
	case errors.Is(err, store.ErrNotMember):
		writeError(w, http.StatusBadRequest, "not_member")
	case errors.Is(err, store.ErrReplyTo):
		writeError(w, http.StatusBadRequest, "invalid_reply_to")
	case errors.Is(err, store.ErrRoleBound):
		writeError(w, http.StatusConflict, "role_bound")
	case errors.Is(err, store.ErrDeleted):
		writeError(w, http.StatusConflict, "message_deleted")
	case errors.Is(err, store.ErrQuota):
		writeError(w, http.StatusInsufficientStorage, "quota_exceeded")
	case errors.Is(err, store.ErrTooManyUploads):
		writeError(w, http.StatusTooManyRequests, "too_many_uploads")
	case errors.Is(err, store.ErrAttachments):
		writeError(w, http.StatusBadRequest, "invalid_attachments")
	case errors.Is(err, store.ErrNotImage):
		writeError(w, http.StatusUnsupportedMediaType, "unsupported_type")
	case errors.Is(err, store.ErrIncomplete):
		writeError(w, http.StatusConflict, "upload_incomplete")
	default:
		slog.ErrorContext(r.Context(), "api: store", "route", r.Pattern, "err", err)
		writeError(w, http.StatusInternalServerError, "internal")
	}
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	h := w.Header()
	h.Set("Content-Type", "application/json")
	h.Set("Cache-Control", "no-store")
	h.Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, code string) {
	writeJSON(w, status, map[string]string{"error": code})
}

// --- handlers ---

func (a *API) me(w http.ResponseWriter, r *http.Request, subject string) {
	var name *string
	if a.opts.Directory != nil {
		if n, found, _ := a.opts.Directory.Name(r.Context(), subject); found {
			name = &n
		}
	}
	type limits struct {
		MaxBytes   int64 `json:"max_bytes"`
		ChunkBytes int64 `json:"chunk_bytes"`
	}
	writeJSON(w, http.StatusOK, struct {
		Subject string  `json:"subject"`
		Name    *string `json:"name"`
		CoreURL string  `json:"core_url"`
		Files   limits  `json:"files"`
	}{subject, name, a.opts.CoreURL, limits{a.opts.MaxFileBytes, ChunkBytes}})
}

// people lists the active accounts of the club with their display names.
// Every signed-in account sees all of them: anyone may start a direct
// conversation with anyone (docs/datenschutz/chat.md).
func (a *API) people(w http.ResponseWriter, r *http.Request, _ string) {
	if a.opts.Directory == nil {
		writeError(w, http.StatusServiceUnavailable, "directory_unavailable")
		return
	}
	people, ok := a.opts.Directory.People(r.Context())
	if !ok {
		writeError(w, http.StatusServiceUnavailable, "directory_unavailable")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"people": people})
}

// admit decides how subjects being added to a conversation are checked.
// With an available directory they must be in it, and a missing account
// row is created; without one only accounts that signed in count (part
// 1). ok is false if a subject is not in the available directory. It asks
// the core and so must run outside InOrder.
func (a *API) admit(ctx context.Context, subjects []string) (mode store.Accounts, ok bool) {
	if a.opts.Directory == nil || len(subjects) == 0 {
		return store.KnownOnly, true
	}
	found, available := a.opts.Directory.Check(ctx, subjects)
	switch {
	case !available:
		return store.KnownOnly, true
	case !found:
		return store.KnownOnly, false
	}
	return store.CreateMissing, true
}

func (a *API) conversations(w http.ResponseWriter, r *http.Request, subject string) {
	list, err := a.store.Conversations(r.Context(), subject)
	if err != nil {
		storeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"conversations": list})
}

func (a *API) createDirect(w http.ResponseWriter, r *http.Request, subject string) {
	var in struct {
		Subject string `json:"subject"`
	}
	if !decode(w, r, &in) {
		return
	}
	if !subj.Valid(in.Subject) {
		writeError(w, http.StatusBadRequest, "invalid_subject")
		return
	}
	if in.Subject == subject {
		writeError(w, http.StatusBadRequest, "self")
		return
	}
	mode, ok := a.admit(r.Context(), []string{in.Subject})
	if !ok {
		writeError(w, http.StatusBadRequest, "unknown_subject")
		return
	}
	var c store.Conversation
	var created bool
	err := a.hub.InOrder(func() error {
		var changed bool
		var err error
		c, created, changed, err = a.store.CreateDirect(r.Context(), subject, in.Subject, a.opts.Now(), mode)
		if err == nil && changed {
			a.hub.Publish(events.ConversationUpdated, c, c.Subjects())
		}
		return err
	})
	if err != nil {
		storeError(w, r, err)
		return
	}
	status := http.StatusOK
	if created {
		status = http.StatusCreated
	}
	writeJSON(w, status, c)
}

func (a *API) createGroup(w http.ResponseWriter, r *http.Request, subject string) {
	var in struct {
		Name        string   `json:"name"`
		Description string   `json:"description"`
		Members     []string `json:"members"`
		Role        *string  `json:"role"`
	}
	if !decode(w, r, &in) {
		return
	}
	switch {
	case !validText(in.Name, 1, MaxName, false):
		writeError(w, http.StatusBadRequest, "invalid_name")
		return
	case !validText(in.Description, 0, MaxDescription, true):
		writeError(w, http.StatusBadRequest, "invalid_description")
		return
	case in.Role != nil:
		a.createRoleGroup(w, r, subject, in.Name, in.Description, *in.Role, in.Members)
		return
	case len(in.Members) > MaxMembers:
		writeError(w, http.StatusBadRequest, "too_many_members")
		return
	}
	others := make([]string, 0, len(in.Members))
	for _, m := range in.Members {
		if !subj.Valid(m) {
			writeError(w, http.StatusBadRequest, "invalid_subject")
			return
		}
		if m != subject {
			others = append(others, m)
		}
	}
	mode, ok := a.admit(r.Context(), others)
	if !ok {
		writeError(w, http.StatusBadRequest, "unknown_subject")
		return
	}
	var c store.Conversation
	err := a.hub.InOrder(func() error {
		var err error
		c, err = a.store.CreateGroup(r.Context(), subject, in.Name, in.Description, in.Members, a.opts.Now(), mode)
		if err == nil {
			a.hub.Publish(events.ConversationUpdated, c, c.Subjects())
		}
		return err
	})
	if err != nil {
		storeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, c)
}

func (a *API) updateGroup(w http.ResponseWriter, r *http.Request, subject string) {
	id, ok := pathID(r)
	if !ok {
		writeError(w, http.StatusNotFound, "not_found")
		return
	}
	var in struct {
		Name        *string `json:"name"`
		Description *string `json:"description"`
	}
	if !decode(w, r, &in) {
		return
	}
	switch {
	case in.Name == nil && in.Description == nil:
		writeError(w, http.StatusBadRequest, "nothing_to_change")
		return
	case in.Name != nil && !validText(*in.Name, 1, MaxName, false):
		writeError(w, http.StatusBadRequest, "invalid_name")
		return
	case in.Description != nil && !validText(*in.Description, 0, MaxDescription, true):
		writeError(w, http.StatusBadRequest, "invalid_description")
		return
	}
	var c store.Conversation
	err := a.hub.InOrder(func() error {
		var err error
		c, err = a.store.UpdateGroup(r.Context(), subject, id, in.Name, in.Description)
		if err == nil {
			a.hub.Publish(events.ConversationUpdated, c, c.Subjects())
		}
		return err
	})
	if err != nil {
		storeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, c)
}

func (a *API) addMember(w http.ResponseWriter, r *http.Request, subject string) {
	id, ok := pathID(r)
	if !ok {
		writeError(w, http.StatusNotFound, "not_found")
		return
	}
	var in struct {
		Subject string `json:"subject"`
	}
	if !decode(w, r, &in) {
		return
	}
	if !subj.Valid(in.Subject) {
		writeError(w, http.StatusBadRequest, "invalid_subject")
		return
	}
	mode, ok := a.admit(r.Context(), []string{in.Subject})
	if !ok {
		writeError(w, http.StatusBadRequest, "unknown_subject")
		return
	}
	var c store.Conversation
	err := a.hub.InOrder(func() error {
		var added bool
		var err error
		c, added, err = a.store.AddMember(r.Context(), subject, id, in.Subject, a.opts.Now(), mode)
		if err == nil && added {
			a.hub.Publish(events.ConversationUpdated, c, c.Subjects())
			a.opts.Counter.Touch(in.Subject)
		}
		return err
	})
	if err != nil {
		storeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, c)
}

func (a *API) removeMember(w http.ResponseWriter, r *http.Request, subject string) {
	id, ok := pathID(r)
	if !ok {
		writeError(w, http.StatusNotFound, "not_found")
		return
	}
	target := r.PathValue("subject")
	if !subj.Valid(target) {
		writeError(w, http.StatusNotFound, "not_found")
		return
	}
	var deleted bool
	err := a.hub.InOrder(func() error {
		res, err := a.store.RemoveMember(r.Context(), subject, id, target)
		if err != nil {
			return err
		}
		deleted = res.Deleted
		a.hub.Publish(events.ConversationRemoved, map[string]int64{"id": id}, []string{target})
		if res.Deleted {
			// The messages went with the conversation: everyone's sum.
			a.opts.Counter.Touch(res.Before...)
		} else {
			a.hub.Publish(events.ConversationUpdated, res.Conversation, res.Conversation.Subjects())
			a.opts.Counter.Touch(target)
		}
		return nil
	})
	if err != nil {
		storeError(w, r, err)
		return
	}
	if deleted {
		a.collect(r) // the files of the conversation went with it
	}
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusNoContent)
}

// transferLead makes another member the lead of a group; the caller, who
// must be the lead, becomes a member.
func (a *API) transferLead(w http.ResponseWriter, r *http.Request, subject string) {
	id, ok := pathID(r)
	if !ok {
		writeError(w, http.StatusNotFound, "not_found")
		return
	}
	var in struct {
		Subject string `json:"subject"`
	}
	if !decode(w, r, &in) {
		return
	}
	if !subj.Valid(in.Subject) {
		writeError(w, http.StatusBadRequest, "invalid_subject")
		return
	}
	var c store.Conversation
	err := a.hub.InOrder(func() error {
		var err error
		c, err = a.store.TransferLead(r.Context(), subject, id, in.Subject)
		if err == nil {
			a.hub.Publish(events.ConversationUpdated, c, c.Subjects())
		}
		return err
	})
	if err != nil {
		storeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, c)
}

// presence is a sign of life of the caller's device: the open page sends
// one every 25 seconds while it is visible.
func (a *API) presence(w http.ResponseWriter, r *http.Request, subject string) {
	var in struct{}
	if !decode(w, r, &in) {
		return
	}
	a.hub.Seen(subject)
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusNoContent)
}

func (a *API) messages(w http.ResponseWriter, r *http.Request, subject string) {
	id, ok := pathID(r)
	if !ok {
		writeError(w, http.StatusNotFound, "not_found")
		return
	}
	q := r.URL.Query()
	p := store.Page{Limit: DefaultPage}
	bad := false
	// num reads a whole number ≥ lowest; ok is false if key is absent.
	num := func(key string, lowest int64) (int64, bool) {
		v := q.Get(key)
		if v == "" {
			return 0, false
		}
		n, err := strconv.ParseInt(v, 10, 64)
		if err != nil || n < lowest {
			bad = true
		}
		return n, true
	}
	before, hasBefore := num("before", 1)
	after, hasAfter := num("after", 0)
	if l, ok := num("limit", 1); ok {
		p.Limit = int(min(l, MaxPage))
	}
	if bad || (hasBefore && hasAfter) {
		writeError(w, http.StatusBadRequest, "invalid_query")
		return
	}
	switch {
	case hasAfter:
		p.After = &after
	case hasBefore:
		p.Before = before
	}
	msgs, err := a.store.Messages(r.Context(), subject, id, p)
	if err != nil {
		storeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"messages": msgs})
}

func (a *API) postMessage(w http.ResponseWriter, r *http.Request, subject string) {
	id, ok := pathID(r)
	if !ok {
		writeError(w, http.StatusNotFound, "not_found")
		return
	}
	var in struct {
		Body        string  `json:"body"`
		ReplyTo     *int64  `json:"reply_to"`
		Attachments []int64 `json:"attachments"`
	}
	if !decode(w, r, &in) {
		return
	}
	// With attachments the text may be empty.
	least := 1
	if len(in.Attachments) > 0 {
		least = 0
	}
	if !validText(in.Body, least, MaxMessage, true) {
		writeError(w, http.StatusBadRequest, "invalid_body")
		return
	}
	if len(in.Attachments) > store.MaxAttachments {
		writeError(w, http.StatusBadRequest, "too_many_attachments")
		return
	}
	var replyTo int64
	if in.ReplyTo != nil {
		if *in.ReplyTo < 1 {
			writeError(w, http.StatusBadRequest, "invalid_reply_to")
			return
		}
		replyTo = *in.ReplyTo
	}
	a.hub.Seen(subject)
	var m store.Message
	var to []string
	err := a.hub.InOrder(func() error {
		var err error
		m, to, err = a.store.PostMessage(r.Context(), subject, id, in.Body, replyTo, a.opts.Now(), in.Attachments...)
		if err == nil {
			a.hub.Publish(events.MessageCreated, m, to)
			a.opts.Counter.Touch(others(to, subject)...)
		}
		return err
	})
	if err != nil {
		storeError(w, r, err)
		return
	}
	a.notice(r.Context(), m, to)
	writeJSON(w, http.StatusCreated, m)
}

func (a *API) editMessage(w http.ResponseWriter, r *http.Request, subject string) {
	id, ok := pathID(r)
	if !ok {
		writeError(w, http.StatusNotFound, "not_found")
		return
	}
	var in struct {
		Body string `json:"body"`
	}
	if !decode(w, r, &in) {
		return
	}
	if !validText(in.Body, 1, MaxMessage, true) {
		writeError(w, http.StatusBadRequest, "invalid_body")
		return
	}
	var m store.Message
	err := a.hub.InOrder(func() error {
		var to []string
		var err error
		m, to, err = a.store.EditMessage(r.Context(), subject, id, in.Body, a.opts.Now())
		if err == nil {
			// The old text must not come back in a replay.
			a.hub.Forget()
			a.hub.Publish(events.MessageUpdated, m, to)
		}
		return err
	})
	if err != nil {
		storeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, m)
}

func (a *API) deleteMessage(w http.ResponseWriter, r *http.Request, subject string) {
	id, ok := pathID(r)
	if !ok {
		writeError(w, http.StatusNotFound, "not_found")
		return
	}
	var m store.Message
	err := a.hub.InOrder(func() error {
		var to []string
		var changed bool
		var err error
		m, to, changed, err = a.store.DeleteMessage(r.Context(), subject, id, a.opts.Now())
		if err == nil && changed {
			// The deleted text must not come back in a replay.
			a.hub.Forget()
			a.hub.Publish(events.MessageDeleted, m, to)
			a.opts.Counter.Touch(to...)
		}
		return err
	})
	if err != nil {
		storeError(w, r, err)
		return
	}
	a.collect(r)
	writeJSON(w, http.StatusOK, m)
}

func (a *API) markRead(w http.ResponseWriter, r *http.Request, subject string) {
	id, ok := pathID(r)
	if !ok {
		writeError(w, http.StatusNotFound, "not_found")
		return
	}
	var in struct {
		MessageID int64 `json:"message_id"`
	}
	if !decode(w, r, &in) {
		return
	}
	if in.MessageID < 1 {
		writeError(w, http.StatusBadRequest, "invalid_message_id")
		return
	}
	a.hub.Seen(subject)
	var st store.ReadState
	err := a.hub.InOrder(func() error {
		var changed bool
		var err error
		st, changed, err = a.store.MarkRead(r.Context(), subject, id, in.MessageID)
		if err == nil && changed {
			a.hub.Publish(events.Read, st, []string{subject})
			a.opts.Counter.Touch(subject)
		}
		return err
	})
	if err != nil {
		storeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, st)
}

// others returns subjects without me.
func others(subjects []string, me string) []string {
	out := make([]string, 0, len(subjects))
	for _, s := range subjects {
		if s != me {
			out = append(out, s)
		}
	}
	return out
}

// limiter is a token bucket per subject.
type limiter struct {
	mu      sync.Mutex
	rate    float64
	burst   float64
	now     func() time.Time
	buckets map[string]*bucket
}

type bucket struct {
	tokens float64
	last   time.Time
}

func newLimiter(rate float64, burst int, now func() time.Time) *limiter {
	return &limiter{rate: rate, burst: float64(burst), now: now, buckets: map[string]*bucket{}}
}

func (l *limiter) allow(subject string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	b := l.buckets[subject]
	if b == nil {
		if len(l.buckets) >= 4096 {
			l.sweep(now)
		}
		b = &bucket{tokens: l.burst, last: now}
		l.buckets[subject] = b
	}
	if d := now.Sub(b.last); d > 0 {
		b.tokens = min(l.burst, b.tokens+d.Seconds()*l.rate)
	}
	b.last = now
	if b.tokens < 1 {
		return false
	}
	b.tokens--
	return true
}

// sweep forgets buckets that are full again; they behave like new ones.
func (l *limiter) sweep(now time.Time) {
	for k, b := range l.buckets {
		if b.tokens+now.Sub(b.last).Seconds()*l.rate >= l.burst {
			delete(l.buckets, k)
		}
	}
}
