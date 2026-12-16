package tiles

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"time"

	"github.com/vereinos/vereinos/core/internal/access"
	"github.com/vereinos/vereinos/core/internal/desk"
	"github.com/vereinos/vereinos/core/internal/manifest"
	"github.com/vereinos/vereinos/core/internal/oidc"
)

// ModulePath is where modules send their tile data (sdk/tiles.md).
const ModulePath = "/api/v1/module/tiles"

// maxBody is the size limit of a request body.
const maxBody = 16 << 10

// subjectPattern: base64url of an HMAC-SHA256 (oidc pairwise).
var subjectPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{43}$`)

// ModuleHandler returns the handler of POST ModulePath. A module
// authenticates with HTTP Basic and the client_id and client_secret of its
// OIDC client; cookies do not count and there is no CORS. It writes only
// under its own ID, only declared types and only for accounts that may see
// it, and the answer is the same whatever happened to the account.
func (s *Service) ModuleHandler() http.Handler { return moduleHandler{s} }

type moduleHandler struct{ s *Service }

// request is the body of POST ModulePath (tile.v1).
type request struct {
	To *struct {
		Subject *string `json:"subject"`
	} `json:"to"`
	TTL *int `json:"ttl"`
	// Tile is kept raw, so a missing tile is told apart from null.
	Tile json.RawMessage `json:"tile"`
}

type tileJSON struct {
	Type  string            `json:"type"`
	Title map[string]string `json:"title"`
	Count *int              `json:"count"`
	Rows  *[]rowJSON        `json:"rows"`
	At    *string           `json:"at"`
	URL   string            `json:"url"`
}

type rowJSON struct {
	Title map[string]string `json:"title"`
	URL   string            `json:"url"`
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
			s.log.ErrorContext(ctx, "tiles: module: client check failed", "err", err)
			writeError(w, http.StatusInternalServerError, "internal", nil)
			return
		}
		s.log.WarnContext(ctx, "tiles: module: invalid client", "client", clientForLog(id))
		w.Header().Set("WWW-Authenticate", `Basic realm="vereinos"`)
		writeError(w, http.StatusUnauthorized, "invalid_client", nil)
		return
	}
	// raw only limits the body: http.MaxBytesReader marks the connection
	// for closing on 413 only through the server's own writer.
	raw := w
	w = s.floor.Writer(ctx, w, c.ID)
	m := c.Manifest
	if m == nil || !slices.Contains(m.Permissions, manifest.TilesWrite) {
		s.log.WarnContext(ctx, "tiles: module: tile refused", "module", c.ID, "reason", "no_permission")
		access.WriteForbidden(w, access.Forbidden(access.Right(manifest.TilesWrite)))
		return
	}
	var body request
	if status, code := decodeJSON(raw, r, &body); status != 0 {
		s.log.WarnContext(ctx, "tiles: module: tile refused", "module", m.ID, "reason", code)
		writeError(w, status, code, nil)
		return
	}
	fields := map[string]string{}
	switch {
	case body.To == nil:
		fields["to"] = "required"
	case body.To.Subject == nil:
		fields["to.subject"] = "required"
	case !subjectPattern.MatchString(*body.To.Subject):
		fields["to.subject"] = "invalid"
	}
	remove := string(body.Tile) == "null"
	var tile tileJSON
	switch {
	case len(body.Tile) == 0:
		fields["tile"] = "required"
	case remove:
	default:
		if status, code := decodeStrict(body.Tile, &tile); status != 0 {
			s.log.WarnContext(ctx, "tiles: module: tile refused", "module", m.ID, "reason", code)
			writeError(w, status, code, nil)
			return
		}
	}
	var data []byte
	ttl := DefaultTTL
	if !remove && len(body.Tile) > 0 {
		if body.TTL != nil {
			ttl = *body.TTL
		}
		if ttl < MinTTL || ttl > MaxTTL {
			fields["ttl"] = "invalid"
		}
		data = s.check(m, &tile, fields)
	}
	if len(fields) > 0 {
		s.log.WarnContext(ctx, "tiles: module: tile refused", "module", m.ID, "reason", "invalid", "fields", len(fields))
		writeError(w, http.StatusBadRequest, "invalid", fields)
		return
	}
	accountID, err := s.account(ctx, m, *body.To.Subject)
	if err == nil {
		// A miss (unknown subject, locked account, no right) runs the same
		// statement with the account ID "", which no account has: it changes
		// nothing, but waits for the write lock like a hit, so a busy
		// database does not tell them apart.
		if remove {
			err = s.remove(ctx, accountID, m.ID)
		} else {
			err = s.put(ctx, accountID, m.ID, Type(tile.Type), data, s.now().Add(time.Duration(ttl)*time.Second))
		}
	}
	if err != nil {
		s.log.ErrorContext(ctx, "tiles: module: store failed", "module", m.ID, "err", err)
		writeError(w, http.StatusInternalServerError, "internal", nil)
		return
	}
	s.log.DebugContext(ctx, "tiles: module: call taken", "module", m.ID)
	writeJSON(w, http.StatusAccepted, struct{}{})
}

// check validates t for module m, adds the invalid fields to fields and
// returns the content to store as JSON, nil if a field is invalid.
func (s *Service) check(m *manifest.Manifest, t *tileJSON, fields map[string]string) []byte {
	typ := Type(t.Type)
	switch {
	case t.Type == "":
		fields["tile.type"] = "required"
	case !slices.Contains(manifest.TileTypes, t.Type):
		fields["tile.type"] = "invalid"
	case !m.HasTileType(t.Type):
		fields["tile.type"] = "unknown"
	}
	switch {
	case len(t.Title) == 0:
		fields["tile.title"] = "required"
	case !desk.ValidText(desk.Text{ByLang: t.Title}, desk.MaxTitleLen):
		fields["tile.title"] = "invalid"
	}
	if t.URL != "" && !s.validURL(m.ID, t.URL) {
		fields["tile.url"] = "invalid"
	}
	c := content{Title: t.Title, URL: t.URL}
	// Fields that do not belong to the type are refused, so a module
	// notices a mistake instead of losing data silently.
	only := func(name string, set bool, want Type) {
		if set && typ != want && fields["tile.type"] == "" {
			fields["tile."+name] = "invalid"
		}
	}
	only("count", t.Count != nil, desk.KindCount)
	only("rows", t.Rows != nil, desk.KindList)
	only("at", t.At != nil, desk.KindEvent)
	switch typ {
	case desk.KindCount:
		switch {
		case t.Count == nil:
			fields["tile.count"] = "required"
		case *t.Count < 0 || *t.Count > MaxCount:
			fields["tile.count"] = "invalid"
		}
		c.Count = t.Count
	case desk.KindList:
		switch {
		case t.Rows == nil:
			fields["tile.rows"] = "required"
		case len(*t.Rows) == 0 || len(*t.Rows) > desk.MaxRows:
			fields["tile.rows"] = "invalid"
		default:
			for i, r := range *t.Rows {
				key := "tile.rows." + strconv.Itoa(i)
				switch {
				case len(r.Title) == 0:
					fields[key+".title"] = "required"
				case !desk.ValidText(desk.Text{ByLang: r.Title}, desk.MaxTitleLen):
					fields[key+".title"] = "invalid"
				}
				if r.URL != "" && !s.validURL(m.ID, r.URL) {
					fields[key+".url"] = "invalid"
				}
				c.Rows = append(c.Rows, row{Title: r.Title, URL: r.URL})
			}
		}
	case desk.KindEvent:
		if t.At == nil {
			fields["tile.at"] = "required"
			break
		}
		at, err := time.Parse(time.RFC3339, *t.At)
		if err != nil {
			fields["tile.at"] = "invalid"
			break
		}
		c.At = formatTime(at)
	}
	if len(fields) > 0 {
		return nil
	}
	data, err := json.Marshal(c)
	if err != nil || len(data) > MaxContent {
		fields["tile"] = "too_large"
		return nil
	}
	return data
}

// account returns the active account whose pairwise subject for m is sub,
// if it may see m, else "". The subject is computed anew for every
// account: it is never stored (docs/module-anmeldung.md).
func (s *Service) account(ctx context.Context, m *manifest.Manifest, sub string) (string, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id FROM accounts WHERE disabled_at IS NULL`)
	if err != nil {
		return "", err
	}
	defer rows.Close()
	found := ""
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return "", err
		}
		// Every account is compared, so the time says nothing about where
		// the subject is.
		if s.clients.Subject(m.ID, id) == sub && found == "" {
			found = id
		}
	}
	if err := rows.Err(); err != nil {
		return "", err
	}
	if found == "" {
		return "", nil
	}
	if ok, err := s.visible(ctx, found, m); err != nil || !ok {
		return "", err
	}
	return found, nil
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
// body over the limit closes the connection. It returns 0 on success, else the status and error code:
// 415 for another Content-Type, 413 "too_large", 400 "invalid_body".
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
	return decodeStrict(data, v)
}

// decodeStrict decodes exactly one JSON value without unknown fields.
func decodeStrict(data []byte, v any) (int, string) {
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
