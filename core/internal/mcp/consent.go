package mcp

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"net/url"
	"time"

	"github.com/vereinos/vereinos/core/internal/access"
	"github.com/vereinos/vereinos/core/internal/audit"
	"github.com/vereinos/vereinos/core/internal/oidc"
)

// requestJSON is what the consent page shows. The host comes from the
// client ID, so a client cannot hide behind a name it chose itself.
type requestJSON struct {
	Client      clientJSON `json:"client"`
	RedirectURI string     `json:"redirect_uri"`
	// Tools are the names of the tools of the core the account may use
	// now.
	Tools []string `json:"tools"`
	// PersonalTools are those of Tools whose result may hold personal
	// data.
	PersonalTools []string `json:"personal_tools"`
	// ModuleTools are the tools of active modules the account may use now,
	// in the order of tools/list.
	ModuleTools []moduleToolJSON `json:"module_tools"`
	// Allowed is false without core.mcp.use: the page explains instead of
	// offering the buttons.
	Allowed bool `json:"allowed"`
}

type clientJSON struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Host string `json:"host"`
}

// pending is a consent request.
type pending struct {
	clientID, clientName, redirectURI, state, challenge string
}

// identify returns the signed-in account or answers 401/500 itself.
func (s *Service) identify(w http.ResponseWriter, r *http.Request) (access.Principal, bool) {
	p, err := s.opts.Sessions.Identify(r)
	if errors.Is(err, access.ErrUnauthenticated) {
		writeJSON(w, http.StatusUnauthorized, oauthError{Error: "unauthenticated"})
		return access.Principal{}, false
	}
	if err != nil {
		s.serverError(w, r, "identify", err)
		return access.Principal{}, false
	}
	return p, true
}

// loadRequest returns the open request id of accountID.
func (s *Service) loadRequest(ctx context.Context, q interface {
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}, query, id, accountID string) (pending, error) {
	var p pending
	err := q.QueryRowContext(ctx, query, id, accountID, formatTime(s.now())).
		Scan(&p.clientID, &p.clientName, &p.redirectURI, &p.state, &p.challenge)
	return p, err
}

const selectRequest = `SELECT client_id, client_name, redirect_uri, state, code_challenge FROM mcp_requests
	WHERE id = ? AND account_id = ? AND expires_at > ?`

const deleteRequest = `DELETE FROM mcp_requests WHERE id = ? AND account_id = ? AND expires_at > ?
	RETURNING client_id, client_name, redirect_uri, state, code_challenge`

// getRequest serves GET RequestsPrefix/{id}: only to the account that
// started the request.
func (s *Service) getRequest(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	p, ok := s.identify(w, r)
	if !ok {
		return
	}
	req, err := s.loadRequest(ctx, s.db, selectRequest, r.PathValue("id"), p.ID)
	if errors.Is(err, sql.ErrNoRows) {
		writeJSON(w, http.StatusNotFound, oauthError{Error: "not_found"})
		return
	}
	if err != nil {
		s.serverError(w, r, "request", err)
		return
	}
	allowed, err := s.opts.Rights.HasRight(ctx, p.ID, access.MCPUse)
	if err != nil {
		s.serverError(w, r, "request: right", err)
		return
	}
	tools, err := s.allowedTools(ctx, p.ID)
	if err != nil {
		s.serverError(w, r, "request: tools", err)
		return
	}
	names := make([]string, 0, len(tools))
	personal := make([]string, 0)
	modTools := make([]moduleToolJSON, 0)
	for _, t := range tools {
		if mt := t.module; mt != nil {
			modTools = append(modTools, moduleToolJSON{Name: t.name, Module: mt.module.ID, ModuleName: mt.module.Name, Title: mt.tool.Title, Personal: mt.tool.Personal})
			continue
		}
		names = append(names, t.name)
		if t.personal {
			personal = append(personal, t.name)
		}
	}
	writeJSON(w, http.StatusOK, requestJSON{
		Client:        clientJSON{ID: req.clientID, Name: req.clientName, Host: clientHost(req.clientID)},
		RedirectURI:   req.redirectURI,
		Tools:         names,
		PersonalTools: personal,
		ModuleTools:   modTools,
		Allowed:       allowed,
	})
}

type redirectJSON struct {
	Redirect string `json:"redirect"`
}

// approve serves POST RequestsPrefix/{id}/approve: with core.mcp.use and
// a freshly confirmed session it creates the connection (or renews it) and
// a code, and answers with the redirect back to the client.
func (s *Service) approve(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	p, ok := s.identify(w, r)
	if !ok {
		return
	}
	allowed, err := s.opts.Rights.HasRight(ctx, p.ID, access.MCPUse)
	if err != nil {
		s.serverError(w, r, "approve: right", err)
		return
	}
	if !allowed {
		writeJSON(w, http.StatusForbidden, oauthError{Error: "insufficient_scope"})
		return
	}
	if !p.Fresh {
		writeJSON(w, http.StatusForbidden, oauthError{Error: "reauth_required"})
		return
	}
	code := oidc.NewSecret()
	now := s.now()
	var req pending
	err = s.st.Tx(ctx, func(tx *sql.Tx) error {
		var err error
		if req, err = s.loadRequest(ctx, tx, deleteRequest, r.PathValue("id"), p.ID); err != nil {
			return err
		}
		var grantID string
		if err := tx.QueryRowContext(ctx, `INSERT INTO mcp_grants (id, account_id, client_id, client_name, scope, created_at, expires_at)
			VALUES (?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT (account_id, client_id, scope) DO UPDATE SET client_name = excluded.client_name, expires_at = excluded.expires_at
			RETURNING id`,
			newID(), p.ID, req.clientID, req.clientName, Scope, formatTime(now), formatTime(now.Add(RefreshTTL))).Scan(&grantID); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO mcp_codes (code_hash, grant_id, redirect_uri, code_challenge, expires_at) VALUES (?, ?, ?, ?, ?)`,
			oidc.HashSecret(code), grantID, req.redirectURI, req.challenge, formatTime(now.Add(CodeTTL))); err != nil {
			return err
		}
		return s.recordConnect(ctx, tx, p.ID, req.clientID, OutcomeOK)
	})
	if errors.Is(err, sql.ErrNoRows) {
		writeJSON(w, http.StatusNotFound, oauthError{Error: "not_found"})
		return
	}
	if err != nil {
		s.serverError(w, r, "approve", err)
		return
	}
	s.answerRedirect(w, r, req, url.Values{"code": {code}})
}

// deny serves POST RequestsPrefix/{id}/deny: it needs no right, so a
// person without core.mcp.use can still send the client away.
func (s *Service) deny(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	p, ok := s.identify(w, r)
	if !ok {
		return
	}
	var req pending
	err := s.st.Tx(ctx, func(tx *sql.Tx) error {
		var err error
		if req, err = s.loadRequest(ctx, tx, deleteRequest, r.PathValue("id"), p.ID); err != nil {
			return err
		}
		return s.recordConnect(ctx, tx, p.ID, req.clientID, OutcomeDenied)
	})
	if errors.Is(err, sql.ErrNoRows) {
		writeJSON(w, http.StatusNotFound, oauthError{Error: "not_found"})
		return
	}
	if err != nil {
		s.serverError(w, r, "deny", err)
		return
	}
	s.answerRedirect(w, r, req, url.Values{"error": {"access_denied"}})
}

func (s *Service) answerRedirect(w http.ResponseWriter, r *http.Request, req pending, params url.Values) {
	to, err := s.redirectURL(req.redirectURI, params, req.state)
	if err != nil {
		s.serverError(w, r, "redirect", err)
		return
	}
	writeJSON(w, http.StatusOK, redirectJSON{Redirect: to})
}

func (s *Service) recordConnect(ctx context.Context, tx *sql.Tx, accountID, clientID, outcome string) error {
	_, err := s.log.AppendTx(ctx, tx, audit.Entry{
		Actor:   audit.Actor{Type: audit.ActorUser, ID: accountID},
		Action:  ActionConnect,
		Target:  audit.Target{Type: TargetClient, ID: auditHost(clientID)},
		Details: map[string]string{"outcome": outcome},
	})
	return err
}

// Connection is a connection of an account as the list and the access
// report show it.
type Connection struct {
	ID         string     `json:"id"`
	ClientID   string     `json:"client_id"`
	ClientName string     `json:"client_name"`
	ClientHost string     `json:"client_host"`
	CreatedAt  time.Time  `json:"created_at"`
	LastUsedAt *time.Time `json:"last_used_at"`
	Calls      int        `json:"calls"`
}

// Connections returns the connections of accountID, newest first.
func Connections(ctx context.Context, db *sql.DB, accountID string) ([]Connection, error) {
	rows, err := db.QueryContext(ctx, `SELECT id, client_id, client_name, created_at, last_used_at, calls FROM mcp_grants
		WHERE account_id = ? ORDER BY created_at DESC, id`, accountID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Connection{}
	for rows.Next() {
		var c Connection
		var created string
		var last sql.NullString
		if err := rows.Scan(&c.ID, &c.ClientID, &c.ClientName, &created, &last, &c.Calls); err != nil {
			return nil, err
		}
		if c.CreatedAt, err = parseTime(created); err != nil {
			return nil, err
		}
		if last.Valid {
			t, err := parseTime(last.String)
			if err != nil {
				return nil, err
			}
			c.LastUsedAt = &t
		}
		c.ClientHost = clientHost(c.ClientID)
		out = append(out, c)
	}
	return out, rows.Err()
}

// listConnections serves GET ConnectionsPrefix.
func (s *Service) listConnections(w http.ResponseWriter, r *http.Request) {
	p, ok := s.identify(w, r)
	if !ok {
		return
	}
	cs, err := Connections(r.Context(), s.db, p.ID)
	if err != nil {
		s.serverError(w, r, "connections", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"connections": cs})
}

// deleteConnection serves DELETE ConnectionsPrefix/{id}: it ends the
// connection with all its tokens. It needs no right: a person can always
// cut off a client, also after losing core.mcp.use.
func (s *Service) deleteConnection(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	p, ok := s.identify(w, r)
	if !ok {
		return
	}
	var id string
	err := s.db.QueryRowContext(ctx, `SELECT id FROM mcp_grants WHERE id = ? AND account_id = ?`, r.PathValue("id"), p.ID).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		writeJSON(w, http.StatusNotFound, oauthError{Error: "not_found"})
		return
	}
	if err != nil {
		s.serverError(w, r, "disconnect", err)
		return
	}
	if err := s.disconnect(ctx, id, "user"); err != nil {
		s.serverError(w, r, "disconnect", err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
