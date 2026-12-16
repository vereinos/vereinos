package auth

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"mime"
	"net/http"

	"github.com/vereinos/vereinos/core/internal/access"
	"github.com/vereinos/vereinos/core/internal/i18n"
)

// LanguagePath is where the signed-in account reads and sets the language
// it chose (NewLanguageHandler).
const LanguagePath = "/api/v1/me/language"

// maxLanguageBody limits the body of PUT LanguagePath.
const maxLanguageBody = 1 << 10

// ErrInvalidLanguage: the code is not one of i18n.Codes.
var ErrInvalidLanguage = errors.New("auth: unknown language")

// SetLanguage stores the language the holder of accountID chose; "" clears
// the choice. It returns ErrInvalidLanguage for a code not in i18n.Codes
// and ErrNotFound if there is no such account. Neither the log nor the
// audit log learns of it: it is a personal setting.
func (s *Service) SetLanguage(ctx context.Context, accountID, code string) error {
	var value any
	if code != "" {
		if !i18n.Valid(code) {
			return ErrInvalidLanguage
		}
		value = code
	}
	res, err := s.db.ExecContext(ctx, `UPDATE accounts SET language = ? WHERE id = ?`, value, accountID)
	if err != nil {
		return fmt.Errorf("auth: set language: %w", err)
	}
	if n, err := res.RowsAffected(); err != nil {
		return fmt.Errorf("auth: set language: %w", err)
	} else if n == 0 {
		return ErrNotFound
	}
	return nil
}

type languageHandler struct{ s *Service }

// NewLanguageHandler serves LanguagePath: GET answers {"language": "<code>"}
// or {"language": null}, PUT takes the same body and answers 204. Only the
// account itself reads and changes its language: it needs a session but no
// right; guests reach it as well (GuestRoutes). PUT comes only from the core's own origin and only as JSON. It
// sends no CORS headers; modules learn the language from the top bar.
func NewLanguageHandler(s *Service) http.Handler {
	return &languageHandler{s: s}
}

type languageJSON struct {
	Language *string `json:"language"`
}

func (h *languageHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if r.URL.Path != LanguagePath {
		writeError(w, http.StatusNotFound, "not_found", nil)
		return
	}
	switch r.Method {
	case http.MethodGet, http.MethodHead:
	case http.MethodPut:
		if !h.s.sameOrigin(r) {
			writeError(w, http.StatusForbidden, "forbidden_origin", nil)
			return
		}
		if mt, _, err := mime.ParseMediaType(r.Header.Get("Content-Type")); err != nil || mt != "application/json" {
			writeError(w, http.StatusUnsupportedMediaType, "unsupported_media_type", nil)
			return
		}
	default:
		w.Header().Set("Allow", "GET, HEAD, PUT")
		writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", nil)
		return
	}
	p, err := h.s.IdentifyGuest(r)
	if errors.Is(err, access.ErrUnauthenticated) {
		writeError(w, http.StatusUnauthorized, "unauthenticated", nil)
		return
	}
	if err != nil {
		h.internal(w, r, err)
		return
	}
	if r.Method == http.MethodPut {
		h.put(w, r, p.ID)
		return
	}
	acc, err := h.s.Account(r.Context(), p.ID)
	if errors.Is(err, ErrNotFound) {
		writeError(w, http.StatusUnauthorized, "unauthenticated", nil)
		return
	}
	if err != nil {
		h.internal(w, r, err)
		return
	}
	out := languageJSON{}
	if acc.Language != "" {
		out.Language = &acc.Language
	}
	writeJSON(w, http.StatusOK, out)
}

func (h *languageHandler) put(w http.ResponseWriter, r *http.Request, accountID string) {
	code, ok := decodeLanguage(r.Body)
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid_body", nil)
		return
	}
	err := h.s.SetLanguage(r.Context(), accountID, code)
	switch {
	case errors.Is(err, ErrInvalidLanguage):
		writeError(w, http.StatusBadRequest, "invalid", map[string]string{"language": "unknown"})
	case errors.Is(err, ErrNotFound):
		writeError(w, http.StatusUnauthorized, "unauthenticated", nil)
	case err != nil:
		h.internal(w, r, err)
	default:
		w.WriteHeader(http.StatusNoContent)
	}
}

// decodeLanguage reads a body of at most maxLanguageBody bytes holding
// exactly {"language": <string or null>}; null gives "". A non-empty
// string is returned unchecked, SetLanguage checks it.
func decodeLanguage(body io.Reader) (string, bool) {
	raw, err := io.ReadAll(io.LimitReader(body, maxLanguageBody+1))
	if err != nil || len(raw) > maxLanguageBody {
		return "", false
	}
	var in struct {
		Language json.RawMessage `json:"language"`
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&in); err != nil || len(in.Language) == 0 {
		return "", false
	}
	if _, err := dec.Token(); err != io.EOF {
		return "", false
	}
	if string(in.Language) == "null" {
		return "", true
	}
	var code string
	if err := json.Unmarshal(in.Language, &code); err != nil {
		return "", false
	}
	if code == "" {
		// Clearing goes through null only.
		return "", false
	}
	return code, true
}

// internal logs err (never the language) and answers 500.
func (h *languageHandler) internal(w http.ResponseWriter, r *http.Request, err error) {
	slog.ErrorContext(r.Context(), "language api: request failed", "method", r.Method, "err", err)
	writeError(w, http.StatusInternalServerError, "internal", nil)
}
