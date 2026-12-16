package mcp

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/auth"
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/vereinos/vereinos/core/internal/access"
	"github.com/vereinos/vereinos/core/internal/audit"
	"github.com/vereinos/vereinos/core/internal/clientaddr"
	"github.com/vereinos/vereinos/core/internal/oidc"
)

// maxBody bounds a request to Path (413 above).
const maxBody = 64 << 10

// protocolVersions the gateway speaks, newest first.
var protocolVersions = []string{"2026-07-28", "2025-11-25", "2025-06-18"}

// caller is the account behind a request to Path, set by authorizeCall.
type caller struct {
	account, name, grant string
	// tools are the tools the account may use at this moment.
	tools []tool
}

func (c *caller) allows(name string) bool {
	return slices.ContainsFunc(c.tools, func(t tool) bool { return t.name == name })
}

type callerKey struct{}

// verified is the result of the token check before the SDK, so the
// verifier of the SDK does not query the database a second time.
type verified struct {
	token string
	info  *auth.TokenInfo
	err   error
}

type verifiedKey struct{}

// endpoint is Path: Origin, bearer token, then either the limits for
// requests without a valid token (per client address and overall) or,
// with one, account and right, the limits per account and overall, the
// time limit and the SDK.
func (s *Service) endpoint() http.Handler {
	bearer := auth.RequireBearerToken(s.checkedToken, &auth.RequireBearerTokenOptions{
		ResourceMetadataURL: s.origin + ResourceMetadataPath,
		Scopes:              []string{Scope},
	})
	inner := bearer(http.HandlerFunc(s.authorizeCall))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// The localhost protection of the SDK is off (the core runs behind
		// TLS or a proxy with another Host), so a browser page of another
		// origin is refused here.
		if o := r.Header.Get("Origin"); o != "" && o != s.origin {
			writeJSON(w, http.StatusForbidden, oauthError{Error: "forbidden_origin"})
			return
		}
		v := &verified{err: auth.ErrInvalidToken}
		if f := strings.Fields(r.Header.Get("Authorization")); len(f) == 2 && strings.EqualFold(f[0], "bearer") {
			v.token = f[1]
			v.info, v.err = s.verifyToken(r.Context(), v.token, r)
		}
		if v.err != nil {
			if ok, wait := s.anon.allow(addrKey(clientaddr.From(r))); !ok {
				tooMany(w, wait)
				return
			}
		}
		inner.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), verifiedKey{}, v)))
	})
}

// checkedToken is the TokenVerifier of the SDK: the result of endpoint.
func (s *Service) checkedToken(ctx context.Context, token string, r *http.Request) (*auth.TokenInfo, error) {
	if v, ok := ctx.Value(verifiedKey{}).(*verified); ok && v.token == token {
		return v.info, v.err
	}
	return s.verifyToken(ctx, token, r)
}

// verifyToken accepts only access tokens of the gateway for this
// resource. Session cookies, CLI tokens and the tokens of the module OIDC
// are unknown here, and a token not shaped like one is refused without a
// query. A database error is logged; the SDK writes the error text into
// the answer, so it carries no cause.
func (s *Service) verifyToken(ctx context.Context, token string, _ *http.Request) (*auth.TokenInfo, error) {
	if !wellFormedSecret(token) {
		return nil, auth.ErrInvalidToken
	}
	var grantID, expiresRaw, resource, accountID string
	err := s.db.QueryRowContext(ctx, `SELECT t.grant_id, t.expires_at, t.resource, g.account_id
		FROM mcp_tokens t JOIN mcp_grants g ON g.id = t.grant_id WHERE t.token_hash = ? AND t.kind = 'access'`,
		oidc.HashSecret(token)).Scan(&grantID, &expiresRaw, &resource, &accountID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, auth.ErrInvalidToken
	}
	if err != nil {
		s.logger.ErrorContext(ctx, "mcp: verify token", "err", err)
		return nil, errServer
	}
	expires, err := parseTime(expiresRaw)
	if err != nil || !s.now().Before(expires) || resource != s.resource {
		return nil, auth.ErrInvalidToken
	}
	return &auth.TokenInfo{Scopes: []string{Scope}, Expiration: expires, UserID: accountID, Extra: map[string]any{"grant": grantID}}, nil
}

// errServer is the only error text of a failed token check that reaches
// the client.
var errServer = errors.New("server_error")

// authorizeCall limits the calls of the account behind a verified token
// and checks it on every request: a locked account ends at once (401),
// without core.mcp.use the answer is 403 insufficient_scope.
func (s *Service) authorizeCall(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	ti := auth.TokenInfoFromContext(ctx)
	grantID, _ := ti.Extra["grant"].(string)
	if ok, wait := s.calls.allow(ti.UserID); !ok {
		tooMany(w, wait)
		return
	}
	acc, active, err := s.activeAccount(ctx, ti.UserID)
	if err != nil {
		s.serverError(w, r, "call: account", err)
		return
	}
	if !active {
		w.Header().Set("WWW-Authenticate", fmt.Sprintf(`Bearer error="invalid_token", resource_metadata=%q`, s.origin+ResourceMetadataPath))
		writeJSON(w, http.StatusUnauthorized, oauthError{Error: "invalid_token"})
		return
	}
	ok, err := s.opts.Rights.HasRight(ctx, ti.UserID, access.MCPUse)
	if err != nil {
		s.serverError(w, r, "call: right", err)
		return
	}
	if !ok {
		w.Header().Set("WWW-Authenticate", fmt.Sprintf(`Bearer error="insufficient_scope", scope=%q, resource_metadata=%q`, Scope, s.origin+ResourceMetadataPath))
		writeJSON(w, http.StatusForbidden, oauthError{Error: "insufficient_scope"})
		return
	}
	tools, err := s.allowedTools(ctx, ti.UserID)
	if err != nil {
		s.serverError(w, r, "call: tools", err)
		return
	}
	ctx = context.WithValue(ctx, callerKey{}, &caller{account: ti.UserID, name: acc.Name, grant: grantID, tools: tools})
	ctx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	s.transport.ServeHTTP(w, r.WithContext(ctx))
}

// newTransport is the Streamable HTTP handler of the SDK: stateless (no
// Mcp-Session-Id, no SSE; GET and DELETE 405), JSON answers, at most
// maxBody, and without its own logs (personal data).
func (s *Service) newTransport() http.Handler {
	return sdk.NewStreamableHTTPHandler(s.server, &sdk.StreamableHTTPOptions{
		Stateless:                  true,
		JSONResponse:               true,
		MaxRequestBodyBytes:        maxBody,
		DisableLocalhostProtection: true,
		Logger:                     nil,
	})
}

// server builds the server of one request with the tools the account may
// use now.
func (s *Service) server(r *http.Request) *sdk.Server {
	srv := sdk.NewServer(&sdk.Implementation{Name: "vereinos", Title: "VereinOS", Version: s.opts.Version}, &sdk.ServerOptions{
		SupportedProtocolVersions: protocolVersions,
		SchemaCache:               s.schemas,
		Capabilities:              &sdk.ServerCapabilities{Tools: &sdk.ToolCapabilities{}},
	})
	c, ok := r.Context().Value(callerKey{}).(*caller)
	if !ok {
		return srv
	}
	for _, t := range c.tools {
		t.add(s, srv, c)
	}
	srv.AddReceivingMiddleware(s.refuseHidden(c))
	return srv
}

// refuseHidden answers a call of a known tool the account may not use
// with an error result and records it as denied; unknown tools, and those
// of a module that is not active, stay the SDK's error.
func (s *Service) refuseHidden(c *caller) sdk.Middleware {
	return func(next sdk.MethodHandler) sdk.MethodHandler {
		return func(ctx context.Context, method string, req sdk.Request) (sdk.Result, error) {
			if method != "tools/call" {
				return next(ctx, method, req)
			}
			p, ok := req.GetParams().(*sdk.CallToolParamsRaw)
			if !ok || c.allows(p.Name) {
				return next(ctx, method, req)
			}
			module := ""
			if !slices.ContainsFunc(s.coreTools(), func(t tool) bool { return t.name == p.Name }) {
				mt, known, err := s.activeModuleTool(ctx, p.Name)
				if err != nil {
					s.logger.ErrorContext(ctx, "mcp: tool: modules", "err", err)
				}
				if !known {
					return next(ctx, method, req)
				}
				module = mt.module.ID
			}
			s.recordCall(ctx, c, p.Name, module, OutcomeDenied)
			res := &sdk.CallToolResult{}
			res.SetError(errDenied)
			return res, nil
		}
	}
}

// errDenied is the error result of a tool the account may not use; it
// carries no data.
var errDenied = errors.New("permission denied: this account may not use this tool")

// errFailed is the error result of a tool that failed; details go to the
// log of the core only.
var errFailed = errors.New("the tool failed; please try again later")

// recordCall writes mcp.tool_call and counts the call on the connection:
// the tool, for a module tool its module, and the outcome, never input,
// result or subject. A failure is logged, the answer stays as it is.
func (s *Service) recordCall(ctx context.Context, c *caller, toolName, module, outcome string) {
	// The call's own deadline may be over; the record must still land.
	ctx = context.WithoutCancel(ctx)
	details := map[string]string{"outcome": outcome}
	if module != "" {
		details["module"] = module
	}
	err := s.st.Tx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `UPDATE mcp_grants SET calls = calls + 1, last_used_at = ? WHERE id = ?`, formatTime(s.now()), c.grant); err != nil {
			return err
		}
		_, err := s.log.AppendTx(ctx, tx, audit.Entry{
			Actor:   audit.Actor{Type: audit.ActorUser, ID: c.account},
			Action:  ActionToolCall,
			Target:  audit.Target{Type: TargetTool, ID: toolName},
			Details: details,
		})
		return err
	})
	if err != nil {
		s.logger.ErrorContext(ctx, "mcp: record tool call", "tool", toolName, "err", err)
	}
}
