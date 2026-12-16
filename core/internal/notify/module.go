package notify

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"regexp"
	"slices"

	"github.com/vereinos/vereinos/core/internal/access"
	"github.com/vereinos/vereinos/core/internal/manifest"
	"github.com/vereinos/vereinos/core/internal/oidc"
	"github.com/vereinos/vereinos/core/internal/pace"
)

// ModulePath is where modules send notifications (sdk/notifications.md).
const ModulePath = "/api/v1/module/notifications"

// Clients authenticates modules with the secret of their OIDC client and
// computes their pairwise subjects (oidc.Provider).
type Clients interface {
	// VerifyClient returns oidc.ErrInvalidClient (possibly wrapped) for an
	// unknown client or a wrong secret.
	VerifyClient(ctx context.Context, id, secret string) (oidc.Client, error)
	Subject(clientID, accountID string) string
}

var (
	// subjectPattern: base64url of an HMAC-SHA256 (oidc pairwise).
	subjectPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{43}$`)
	// rolePattern: a role ID (roles.checkRoleID).
	rolePattern = regexp.MustCompile(`^[a-z][a-z0-9-]{1,31}$`)
)

// ModuleHandler answers POST ModulePath. A module authenticates with HTTP
// Basic and the client_id and client_secret of its OIDC client; cookies do
// not count and there is no CORS. It sends only under its own ID, only
// kinds its stored manifest declares and only to accounts that may see
// it, and the answer never says how many accounts got the notification.
type ModuleHandler struct {
	s       *Service
	clients Clients
	log     *slog.Logger
	// floor gives every authenticated answer the same minimum duration,
	// so the time says nothing about the recipient.
	floor *pace.Floor
}

// NewModuleHandler builds the module endpoint on s.
func NewModuleHandler(s *Service, clients Clients) (*ModuleHandler, error) {
	if s == nil || clients == nil {
		return nil, errors.New("notify: service and clients are required")
	}
	return &ModuleHandler{s: s, clients: clients, log: s.log, floor: pace.New(pace.Module, pace.WithLogger(s.log))}, nil
}

// moduleRequest is the body of POST ModulePath (notification.v1).
type moduleRequest struct {
	To *struct {
		Subject *string `json:"subject"`
		Role    *string `json:"role"`
	} `json:"to"`
	Kind       string            `json:"kind"`
	Importance Importance        `json:"importance"`
	Title      map[string]string `json:"title"`
	Text       map[string]string `json:"text"`
	URL        string            `json:"url"`
	Key        string            `json:"key"`
}

func (h *ModuleHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if r.URL.Path != ModulePath {
		writeError(w, http.StatusNotFound, "not_found", nil)
		return
	}
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", nil)
		return
	}
	ctx := r.Context()
	id, secret, ok := oidc.BasicCredentials(r)
	var c oidc.Client
	err := oidc.ErrInvalidClient
	if ok {
		c, err = h.clients.VerifyClient(ctx, id, secret)
	}
	if err != nil {
		if !errors.Is(err, oidc.ErrInvalidClient) {
			h.log.ErrorContext(ctx, "notify: module: client check failed", "err", err)
			writeError(w, http.StatusInternalServerError, "internal", nil)
			return
		}
		h.log.WarnContext(ctx, "notify: module: invalid client", "client", clientForLog(id))
		w.Header().Set("WWW-Authenticate", `Basic realm="vereinos"`)
		writeError(w, http.StatusUnauthorized, "invalid_client", nil)
		return
	}
	// raw only limits the body: http.MaxBytesReader marks the connection
	// for closing on 413 only through the server's own writer.
	raw := w
	w = h.floor.Writer(ctx, w, c.ID)
	m := c.Manifest
	if m == nil || !slices.Contains(m.Permissions, manifest.NotificationsSend) {
		h.log.WarnContext(ctx, "notify: module: notification refused", "source", c.ID, "reason", "no_permission")
		access.WriteForbidden(w, access.Forbidden(access.Right(manifest.NotificationsSend)))
		return
	}
	var body moduleRequest
	if status, code := decodeJSON(raw, r, &body); status != 0 {
		h.log.WarnContext(ctx, "notify: module: notification refused", "source", m.ID, "reason", code)
		writeError(w, status, code, nil)
		return
	}
	n := Notification{Source: m.ID, Kind: body.Kind, Importance: body.Importance, Title: body.Title, Text: body.Text, URL: body.URL, Key: body.Key}
	fields := h.s.check(&n, m)
	switch {
	case body.To == nil:
		fields["to"] = "required"
	case (body.To.Subject == nil) == (body.To.Role == nil):
		fields["to"] = "invalid"
	case body.To.Subject != nil && !subjectPattern.MatchString(*body.To.Subject):
		fields["to.subject"] = "invalid"
	case body.To.Role != nil && !rolePattern.MatchString(*body.To.Role):
		fields["to.role"] = "invalid"
	}
	if len(fields) > 0 {
		h.log.WarnContext(ctx, "notify: module: notification refused", "source", m.ID, "kind", logSafe(n.Kind), "reason", "invalid", "fields", len(fields))
		writeError(w, http.StatusBadRequest, "invalid", fields)
		return
	}
	var accounts []string
	var key string
	if body.To.Subject != nil {
		accounts, err = h.subject(ctx, m, *body.To.Subject)
		key = recipientKey(n.Key, "subject", *body.To.Subject)
	} else {
		accounts, err = h.role(ctx, m, *body.To.Role)
		key = recipientKey(n.Key, "role", *body.To.Role)
	}
	if err == nil {
		err = h.s.deliver(ctx, n, key, accounts)
	}
	if errors.Is(err, ErrTooManyRecipients) {
		writeError(w, http.StatusBadRequest, "too_many_recipients", nil)
		return
	}
	if err != nil {
		h.log.ErrorContext(ctx, "notify: module: send failed", "source", m.ID, "kind", n.Kind, "err", err)
		writeError(w, http.StatusInternalServerError, "internal", nil)
		return
	}
	writeJSON(w, http.StatusAccepted, struct{}{})
}

// clientForLog returns the claimed client ID if it could be a module ID,
// so the log never carries what someone typed.
func clientForLog(id string) string {
	if manifest.ValidID(id) {
		return id
	}
	return "invalid"
}

// subject returns the active account whose pairwise subject for m is sub,
// if it may see m. The subject is computed anew for every account: it is
// never stored (docs/module-anmeldung.md).
func (h *ModuleHandler) subject(ctx context.Context, m *manifest.Manifest, sub string) ([]string, error) {
	all, err := h.s.activeAccounts(ctx)
	if err != nil {
		return nil, err
	}
	found := ""
	for _, acc := range all {
		// Every account is compared, so the time says nothing about where
		// the subject is.
		if h.clients.Subject(m.ID, acc) == sub && found == "" {
			found = acc
		}
	}
	if found == "" {
		return nil, nil
	}
	return h.s.visibleOnly(ctx, m, []string{found})
}

// role returns the active accounts holding role that may see m.
func (h *ModuleHandler) role(ctx context.Context, m *manifest.Manifest, role string) ([]string, error) {
	accounts, err := h.s.roleAccounts(ctx, role)
	if err != nil {
		return nil, err
	}
	return h.s.visibleOnly(ctx, m, accounts)
}

// visibleOnly returns the accounts that may see m.
func (s *Service) visibleOnly(ctx context.Context, m *manifest.Manifest, accounts []string) ([]string, error) {
	out := accounts[:0]
	for _, acc := range accounts {
		ok, err := s.visible(ctx, acc, m)
		if err != nil {
			return nil, err
		}
		if ok {
			out = append(out, acc)
		}
	}
	return out, nil
}
