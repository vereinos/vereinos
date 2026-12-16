package counters

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"regexp"
	"slices"
	"strconv"

	"github.com/vereinos/vereinos/core/internal/access"
	"github.com/vereinos/vereinos/core/internal/manifest"
	"github.com/vereinos/vereinos/core/internal/oidc"
)

// ModulePath is where modules report their counters (sdk/counters.md).
const ModulePath = "/api/v1/module/counters"

// maxBody is the size limit of a request body.
const maxBody = 64 << 10

// subjectPattern: base64url of an HMAC-SHA256 (oidc pairwise).
var subjectPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{43}$`)

// ModuleHandler returns the handler of POST ModulePath. A module
// authenticates with HTTP Basic and the client_id and client_secret of its
// OIDC client; cookies do not count and there is no CORS. It writes only
// under its own ID, only declared keys and only for accounts that may see
// it, and the answer is the same whatever happened to the accounts.
func (s *Service) ModuleHandler() http.Handler { return moduleHandler{s} }

type moduleHandler struct{ s *Service }

// request is the body of POST ModulePath (counter.v1).
type request struct {
	Counter *string      `json:"counter"`
	Counts  *[]countJSON `json:"counts"`
}

type countJSON struct {
	Subject *string `json:"subject"`
	Unread  *int    `json:"unread"`
}

func (h moduleHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s := h.s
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
		c, err = s.clients.VerifyClient(ctx, id, secret)
	}
	if err != nil {
		if !errors.Is(err, oidc.ErrInvalidClient) {
			s.log.ErrorContext(ctx, "counters: module: client check failed", "err", err)
			writeError(w, http.StatusInternalServerError, "internal", nil)
			return
		}
		s.log.WarnContext(ctx, "counters: module: invalid client", "client", clientForLog(id))
		w.Header().Set("WWW-Authenticate", `Basic realm="vereinos"`)
		writeError(w, http.StatusUnauthorized, "invalid_client", nil)
		return
	}
	// raw only limits the body: http.MaxBytesReader marks the connection
	// for closing on 413 only through the server's own writer.
	raw := w
	w = s.floor.Writer(ctx, w, c.ID)
	m := c.Manifest
	if m == nil || !slices.Contains(m.Permissions, manifest.CountersWrite) {
		s.log.WarnContext(ctx, "counters: module: report refused", "module", c.ID, "reason", "no_permission")
		access.WriteForbidden(w, access.Forbidden(access.Right(manifest.CountersWrite)))
		return
	}
	var body request
	if status, code := decodeJSON(raw, r, &body); status != 0 {
		s.log.WarnContext(ctx, "counters: module: report refused", "module", m.ID, "reason", code)
		writeError(w, status, code, nil)
		return
	}
	fields := map[string]string{}
	switch {
	case body.Counter == nil:
		fields["counter"] = "required"
	case !m.HasCounter(*body.Counter):
		fields["counter"] = "unknown"
	}
	var counts []countJSON
	switch {
	case body.Counts == nil:
		fields["counts"] = "required"
	case len(*body.Counts) == 0 || len(*body.Counts) > MaxEntries:
		fields["counts"] = "invalid"
	default:
		counts = *body.Counts
	}
	seen := make(map[string]bool, len(counts))
	for i, e := range counts {
		key := "counts." + strconv.Itoa(i)
		switch {
		case e.Subject == nil:
			fields[key+".subject"] = "required"
		case !subjectPattern.MatchString(*e.Subject):
			fields[key+".subject"] = "invalid"
		case seen[*e.Subject]:
			fields[key+".subject"] = "duplicate"
		default:
			seen[*e.Subject] = true
		}
		switch {
		case e.Unread == nil:
			fields[key+".unread"] = "required"
		case *e.Unread < 0 || *e.Unread > MaxUnread:
			fields[key+".unread"] = "invalid"
		}
	}
	if len(fields) > 0 {
		s.log.WarnContext(ctx, "counters: module: report refused", "module", m.ID, "reason", "invalid", "fields", len(fields))
		writeError(w, http.StatusBadRequest, "invalid", fields)
		return
	}
	entries, err := s.resolve(r, m, counts)
	if err == nil {
		err = s.store(ctx, m.ID, *body.Counter, entries)
	}
	if err != nil {
		s.log.ErrorContext(ctx, "counters: module: store failed", "module", m.ID, "err", err)
		writeError(w, http.StatusInternalServerError, "internal", nil)
		return
	}
	s.log.DebugContext(ctx, "counters: module: report taken", "module", m.ID, "entries", len(entries))
	writeJSON(w, http.StatusAccepted, struct{}{})
}

// resolve maps the subjects of counts to account IDs: the subject of every
// active account is computed once per call. A miss (unknown subject,
// locked account, no sight of the module) keeps the account ID "".
func (s *Service) resolve(r *http.Request, m *manifest.Manifest, counts []countJSON) ([]entry, error) {
	ctx := r.Context()
	bySubject, err := s.subjects(ctx, m)
	if err != nil {
		return nil, err
	}
	entries := make([]entry, 0, len(counts))
	for _, c := range counts {
		e := entry{accountID: bySubject[*c.Subject], unread: *c.Unread}
		if e.accountID != "" {
			ok, err := s.visible(ctx, e.accountID, m)
			if err != nil {
				return nil, err
			}
			if !ok {
				e.accountID = ""
			}
		}
		entries = append(entries, e)
	}
	return entries, nil
}

// clientForLog returns the claimed client ID if it could be a module ID,
// so the log never carries what someone typed.
func clientForLog(id string) string {
	if manifest.ValidID(id) {
		return id
	}
	return "invalid"
}

// decodeJSON reads one JSON value of at most maxBody bytes without unknown
// fields into v. w must be the server's own writer, not one of pace, so a
// body over the limit closes the connection. It returns 0 on success, else
// the status and error code: 415 for another Content-Type, 413
// "too_large", 400 "invalid_body".
func decodeJSON(w http.ResponseWriter, r *http.Request, v any) (int, string) {
	mt, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mt != "application/json" {
		return http.StatusUnsupportedMediaType, "unsupported_media_type"
	}
	data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxBody))
	if err != nil {
		if mbe := (*http.MaxBytesError)(nil); errors.As(err, &mbe) {
			return http.StatusRequestEntityTooLarge, "too_large"
		}
		return http.StatusBadRequest, "invalid_body"
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		return http.StatusBadRequest, "invalid_body"
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return http.StatusBadRequest, "invalid_body"
	}
	return 0, ""
}

type errorJSON struct {
	Error  string            `json:"error"`
	Fields map[string]string `json:"fields,omitempty"`
}

func writeError(w http.ResponseWriter, status int, code string, fields map[string]string) {
	writeJSON(w, status, errorJSON{Error: code, Fields: fields})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
