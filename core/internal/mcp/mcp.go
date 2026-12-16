// Package mcp is the MCP gateway of the core (docs/mcp.md): AI
// applications (Claude, ChatGPT, IDEs) connect with an account over OAuth
// and call a few reading tools of the core and the reading tools active
// modules declare in provides.tools under /mcp.
//
// Protocol and transport come from the official MCP Go SDK, stateless and
// with JSON answers. The package itself is the authorization server with
// the issuer <public_url>/mcp/oauth: clients register only through their
// client ID metadata document (CIMD), fetched with a dialer that refuses
// private addresses; the person agrees once on the page /verbinden.
// Access and refresh tokens are opaque and stored only as SHA-256. Every
// call checks the account, core.mcp.use and the right of the tool again
// and lands in the audit log without arguments or results.
//
// The package reaches sign-in and rights only through access.Identifier,
// Accounts and Rights, which vos-core wires to auth and roles. Its tables
// belong to it alone; modules see nothing of MCP: a module tool is an
// ordinary call of /vos/mcp-tool/{name} with a call token and the
// pairwise subject of the account.
package mcp

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/vereinos/vereinos/core/internal/access"
	"github.com/vereinos/vereinos/core/internal/audit"
	"github.com/vereinos/vereinos/core/internal/config"
	"github.com/vereinos/vereinos/core/internal/members"
	"github.com/vereinos/vereinos/core/internal/routes"
	"github.com/vereinos/vereinos/core/internal/store"
)

// Paths.
const (
	// Path is the MCP endpoint (Streamable HTTP) and the resource.
	Path = "/mcp"
	// OAuthPrefix is the issuer path of the authorization server.
	OAuthPrefix   = Path + "/oauth"
	AuthorizePath = OAuthPrefix + "/authorize"
	TokenPath     = OAuthPrefix + "/token"
	RevokePath    = OAuthPrefix + "/revoke"
	// ResourceMetadataPath is the protected resource metadata of Path
	// (RFC 9728 §3.1).
	ResourceMetadataPath = "/.well-known/oauth-protected-resource" + Path
	// AuthServerMetadataPath is the metadata of the authorization server
	// (RFC 8414 §3.1, path of the issuer appended).
	AuthServerMetadataPath = "/.well-known/oauth-authorization-server" + OAuthPrefix
	// RequestsPrefix serves the consent page: GET {id}, POST {id}/approve
	// and {id}/deny.
	RequestsPrefix = "/api/v1/mcp/requests"
	// ConnectionsPrefix lists and ends the connections of the own account.
	ConnectionsPrefix = "/api/v1/me/mcp/connections"
	// ConsentPage is the page of the UI that asks the person.
	ConsentPage      = "/verbinden"
	consentParameter = "anfrage"
	defaultSignIn    = "/anmelden"
	signInParameter  = "weiter"
)

// Scope is the only scope of the gateway.
const Scope = "mcp"

// Lifetimes.
const (
	CodeTTL    = 60 * time.Second
	AccessTTL  = 10 * time.Minute
	RefreshTTL = 30 * 24 * time.Hour
	RequestTTL = 10 * time.Minute
	// ClientCacheTTL is how long a fetched metadata document counts.
	ClientCacheTTL = 24 * time.Hour
	// callTimeout bounds one request to Path.
	callTimeout = 10 * time.Second
)

// Audit actions. The actor is always the account.
const (
	// ActionConnect: the person decided on the consent page; target the
	// client, details outcome ok (agreed) or denied.
	ActionConnect = "mcp.connect"
	// ActionDisconnect: a connection ended; target the client, details
	// reason (user, revoked, refresh_reuse).
	ActionDisconnect = "mcp.disconnect"
	// ActionToolCall: a tool was called; target the tool, details the
	// outcome (ok, denied, error) and, for a module tool, the module, never
	// arguments, results or the subject.
	ActionToolCall = "mcp.tool_call"

	TargetClient = "mcp_client"
	TargetTool   = "mcp_tool"

	OutcomeOK     = "ok"
	OutcomeDenied = "denied"
	OutcomeError  = "error"
)

// ErrNoAccount is what Accounts returns for an account that does not
// exist (any more).
var ErrNoAccount = errors.New("mcp: no such account")

// Account is what the gateway needs to know about an account.
type Account struct {
	// Name is the display name (tool whoami).
	Name string
	// Active is false for a locked account: no token, no call.
	Active bool
}

// Accounts looks accounts up; ErrNoAccount (possibly wrapped) for an
// unknown one.
type Accounts interface {
	Account(ctx context.Context, id string) (Account, error)
}

// Rights are the rights of an account (roles.Service).
type Rights interface {
	HasRight(ctx context.Context, principalID string, right access.Right) (bool, error)
	// CoreGrants returns the core rights the account holds (tool whoami).
	CoreGrants(ctx context.Context, principalID string) (admin bool, rights []access.Right, err error)
}

// Members counts members by status (members.Service).
type Members interface {
	Count(ctx context.Context, status members.Status) (int, error)
}

// Options configures a Service.
type Options struct {
	// PublicURL is public_url; resource and issuer lie below it.
	PublicURL string
	// Sessions identifies the signed-in account of a browser request.
	Sessions access.Identifier
	Accounts Accounts
	Rights   Rights
	Members  Members
	// ClubName returns the name of the club (tool club_info).
	ClubName func(ctx context.Context) (string, error)
	// Version is the version of the core (tool club_info).
	Version string
	// SignInPath is the page of the UI that signs in; "" means /anmelden.
	SignInPath string
	// Now returns the current time; nil means time.Now.
	Now func() time.Time
	// Logger receives errors; nil means slog.Default(). It never gets
	// tokens, arguments, results or subjects.
	Logger *slog.Logger
	// Modules lists the registered modules, also inactive ones, for their
	// tools (provides.tools); nil means no module tools. Module tools also
	// need Caller and Subjects.
	Modules  func(ctx context.Context) ([]Module, error)
	Caller   Caller
	Subjects Subjects
	// Calendar serves the tool my_events, Unread the tool my_unread; nil
	// leaves the tool out.
	Calendar Calendar
	Unread   Unread
}

// Service is the gateway. It is safe for concurrent use.
type Service struct {
	st       *store.Store
	db       *sql.DB
	log      *audit.Log
	opts     Options
	now      func() time.Time
	logger   *slog.Logger
	origin   string
	resource string
	issuer   string
	signIn   string
	fetch    *fetcher
	// anon limits requests to Path without a valid token per client
	// address and overall, calls those with one per account and overall;
	// oauth limits authorize, token and revoke per client address and
	// overall, refreshes a refresh with a live token per connection.
	anon, calls, oauth, refreshes *limiter
	schemas                       *sdk.SchemaCache
	transport                     http.Handler
	// moduleTimeout bounds a call of a module tool; tests shorten it.
	moduleTimeout time.Duration
}

// New returns a Service.
func New(st *store.Store, log *audit.Log, opts Options) (*Service, error) {
	if st == nil || log == nil {
		return nil, errors.New("mcp: store and audit log are required")
	}
	if opts.Sessions == nil || opts.Accounts == nil || opts.Rights == nil || opts.Members == nil || opts.ClubName == nil {
		return nil, errors.New("mcp: sessions, accounts, rights, members and club name are required")
	}
	if opts.Modules != nil && (opts.Caller == nil || opts.Subjects == nil) {
		return nil, errors.New("mcp: module tools need a caller and subjects")
	}
	u, err := config.ParsePublicURL(opts.PublicURL)
	if err != nil {
		return nil, fmt.Errorf("mcp: public_url %q %w", opts.PublicURL, err)
	}
	s := &Service{
		st:      st,
		db:      st.DB(),
		log:     log,
		opts:    opts,
		now:     opts.Now,
		logger:  opts.Logger,
		origin:  u.Scheme + "://" + u.Host,
		signIn:  opts.SignInPath,
		fetch:   newFetcher(),
		schemas: sdk.NewSchemaCache(),

		moduleTimeout: moduleCallTimeout,
	}
	s.resource = s.origin + Path
	s.issuer = s.origin + OAuthPrefix
	if s.now == nil {
		s.now = time.Now
	}
	if s.logger == nil {
		s.logger = slog.Default()
	}
	if s.signIn == "" {
		s.signIn = defaultSignIn
	}
	s.anon = newLimiter(s.now, limit{perMin: anonPerMin, burst: anonBurst}, limit{perMin: allAnonPerMin, burst: allAnonBurst})
	s.calls = newLimiter(s.now, limit{perMin: callsPerMin, burst: callsBurst}, limit{perMin: allCallsPerMin, burst: allCallsBurst})
	s.oauth = newLimiter(s.now, limit{perMin: oauthPerMin, burst: oauthBurst}, limit{perMin: allOAuthPerMin, burst: allOAuthBurst})
	s.refreshes = newLimiter(s.now, limit{perMin: oauthPerMin, burst: oauthBurst}, limit{})
	s.transport = s.newTransport()
	return s, nil
}

// Resource is the resource identifier of the MCP endpoint (<public_url>/mcp).
func (s *Service) Resource() string { return s.resource }

// Handler serves Path, the OAuth endpoints below OAuthPrefix, both
// metadata documents and the APIs of the consent page and the
// connections. vos-core mounts it at each of those prefixes.
func (s *Service) Handler() http.Handler {
	mux := routes.NewMux()
	mux.Handle(Path, s.endpoint())
	mux.Handle("GET "+ResourceMetadataPath, s.resourceMetadata())
	mux.HandleFunc("GET "+AuthServerMetadataPath, s.authServerMetadata)
	mux.HandleFunc("GET "+AuthorizePath, s.limitOAuth(s.authorize))
	mux.HandleFunc("POST "+TokenPath, s.token) // limits itself (limitToken)
	mux.HandleFunc("POST "+RevokePath, s.limitOAuth(s.revoke))
	mux.HandleFunc("GET "+RequestsPrefix+"/{id}", s.getRequest)
	mux.HandleFunc("POST "+RequestsPrefix+"/{id}/approve", s.approve)
	mux.HandleFunc("POST "+RequestsPrefix+"/{id}/deny", s.deny)
	mux.HandleFunc("GET "+ConnectionsPrefix, s.listConnections)
	mux.HandleFunc("DELETE "+ConnectionsPrefix+"/{id}", s.deleteConnection)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		mux.ServeHTTP(w, r)
	})
}

// PurgeExpired deletes expired codes, consent requests, tokens, cached
// metadata documents and connections 30 days after their last use, and
// returns how many rows went.
func (s *Service) PurgeExpired(ctx context.Context) (int, error) {
	now := formatTime(s.now())
	var total int64
	for _, q := range []string{
		`DELETE FROM mcp_codes WHERE expires_at <= ?`,
		`DELETE FROM mcp_requests WHERE expires_at <= ?`,
		`DELETE FROM mcp_tokens WHERE expires_at <= ?`,
		`DELETE FROM mcp_clients WHERE expires_at <= ?`,
		// A connection whose refresh token ran out has no valid one left.
		`DELETE FROM mcp_grants WHERE expires_at <= ?`,
	} {
		res, err := s.db.ExecContext(ctx, q, now)
		if err != nil {
			return int(total), fmt.Errorf("mcp: purge: %w", err)
		}
		n, _ := res.RowsAffected()
		total += n
	}
	return int(total), nil
}

// activeAccount returns the account and whether it exists and is active.
func (s *Service) activeAccount(ctx context.Context, id string) (Account, bool, error) {
	acc, err := s.opts.Accounts.Account(ctx, id)
	if errors.Is(err, ErrNoAccount) {
		return Account{}, false, nil
	}
	if err != nil {
		return Account{}, false, err
	}
	return acc, acc.Active, nil
}

// clientHost is the host of a client ID URL as the consent page and the
// list of connections show it: only after checkClientID, in lower case and
// in full. A shortened host could hide the registrable domain at its end
// (claude.ai.<long label>.attacker.example).
func clientHost(clientID string) string {
	u, err := checkClientID(clientID, "")
	if err != nil {
		return "unknown"
	}
	return strings.ToLower(u.Hostname())
}

// auditHost is clientHost as an audit target ID (at most 64 characters).
// A longer host loses its start, so the domain at the end stays.
func auditHost(clientID string) string {
	h := clientHost(clientID)
	if len(h) > maxAuditID {
		h = "\u2026" + h[len(h)-(maxAuditID-1):]
	}
	return h
}

const maxAuditID = 64

// wellFormedSecret reports whether s can be a token of oidc.NewSecret (32
// bytes as base64url). Anything else is invalid without a database query.
func wellFormedSecret(s string) bool {
	if len(s) != secretLen {
		return false
	}
	for i := range len(s) {
		c := s[i]
		if !('a' <= c && c <= 'z' || 'A' <= c && c <= 'Z' || '0' <= c && c <= '9' || c == '-' || c == '_') {
			return false
		}
	}
	return true
}

var secretLen = base64.RawURLEncoding.EncodedLen(32)

// newID returns 16 random bytes as hex: IDs of requests and connections.
func newID() string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	return hex.EncodeToString(b[:])
}

func formatTime(t time.Time) string { return t.UTC().Format(time.RFC3339) }

func parseTime(s string) (time.Time, error) { return time.Parse(time.RFC3339, s) }
