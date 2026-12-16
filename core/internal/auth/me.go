package auth

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"mime"
	"net/http"

	"github.com/vereinos/vereinos/core/internal/access"
)

// MePath is where the signed-in account reads itself and changes its
// display name (NewMeHandler); guests reach it as well (GuestRoutes).
const MePath = "/api/v1/me"

const actionAccountRename = "account.rename"

// SetDisplayName gives the account accountID a new display name (checked
// like at sign-up) and records account.rename without the name. It
// returns a *ValidationError and ErrNotFound.
func (s *Service) SetDisplayName(ctx context.Context, accountID, name string) (string, error) {
	name, verr := checkDisplayName(name)
	if verr != nil {
		return "", verr
	}
	err := s.st.Tx(ctx, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, `UPDATE accounts SET display_name = ? WHERE id = ?`, name, accountID)
		if err != nil {
			return err
		}
		if n, err := res.RowsAffected(); err != nil {
			return err
		} else if n == 0 {
			return ErrNotFound
		}
		_, err = s.log.AppendTx(ctx, tx, userEntry(accountID, actionAccountRename, nil))
		return err
	})
	if errors.Is(err, ErrNotFound) {
		return "", ErrNotFound
	}
	if err != nil {
		return "", fmt.Errorf("auth: set display name: %w", err)
	}
	return name, nil
}

type meHandler struct{ s *Service }

// NewMeHandler serves MePath: GET answers id, display name, kind
// ("regular" or "guest"), whether the account belongs to a member and the
// chosen language; PATCH {"display_name"} changes the display name. Only
// the account itself reads and changes it: it needs a session but no
// right, and PATCH comes only from the core's own origin and only as JSON.
func NewMeHandler(s *Service) http.Handler { return &meHandler{s: s} }

type meJSON struct {
	ID          string  `json:"id"`
	DisplayName string  `json:"display_name"`
	Kind        string  `json:"kind"`
	Member      bool    `json:"member"`
	Language    *string `json:"language"`
}

func (h *meHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if r.URL.Path != MePath {
		writeError(w, http.StatusNotFound, "not_found", nil)
		return
	}
	switch r.Method {
	case http.MethodGet, http.MethodHead:
	case http.MethodPatch:
		if !h.s.sameOrigin(r) {
			writeError(w, http.StatusForbidden, "forbidden_origin", nil)
			return
		}
		if mt, _, err := mime.ParseMediaType(r.Header.Get("Content-Type")); err != nil || mt != "application/json" {
			writeError(w, http.StatusUnsupportedMediaType, "unsupported_media_type", nil)
			return
		}
	default:
		w.Header().Set("Allow", "GET, HEAD, PATCH")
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
	if r.Method == http.MethodPatch {
		var in struct {
			DisplayName string `json:"display_name"`
		}
		if !decode(w, r, &in) {
			return
		}
		if _, err := h.s.SetDisplayName(r.Context(), p.ID, in.DisplayName); err != nil {
			var verr *ValidationError
			switch {
			case errors.As(err, &verr):
				writeError(w, http.StatusBadRequest, "invalid", verr.Fields)
			case errors.Is(err, ErrNotFound):
				writeError(w, http.StatusUnauthorized, "unauthenticated", nil)
			default:
				h.internal(w, r, err)
			}
			return
		}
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
	out := meJSON{ID: acc.ID, DisplayName: acc.DisplayName, Kind: acc.Kind, Member: acc.MemberID != ""}
	if acc.Language != "" {
		out.Language = &acc.Language
	}
	writeJSON(w, http.StatusOK, out)
}

func (h *meHandler) internal(w http.ResponseWriter, r *http.Request, err error) {
	slog.ErrorContext(r.Context(), "me api: request failed", "method", r.Method, "err", err)
	writeError(w, http.StatusInternalServerError, "internal", nil)
}
