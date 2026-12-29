package oidc

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"vereinos.org/vereinos/core/internal/audit"
	"vereinos.org/vereinos/core/internal/importgate"
	"vereinos.org/vereinos/core/internal/manifest"
	"vereinos.org/vereinos/core/internal/store"
)

// Audit actions of the provider.
const (
	ActionClientSet    = "oidc.client_set"
	ActionClientRemove = "oidc.client_remove"
	ActionLogin        = "oidc.login"
)

// TargetClient is the audit target type of a client; its ID is the module ID.
const TargetClient = "oidc_client"

const (
	maxRedirectURIs   = 10
	maxRedirectURILen = 2048
)

var (
	// ErrUnknownClient means there is no client with that ID.
	ErrUnknownClient = errors.New("oidc: unknown client")
	// ErrInvalidRedirectURI wraps every problem with a redirect URI.
	ErrInvalidRedirectURI = errors.New("oidc: invalid redirect URI")
	// ErrCounterTaken means another registered client provides a counter
	// of the manifest (provides.counters): one module per key.
	ErrCounterTaken = errors.New("oidc: counter already provided by another module")
)

// Client is a registered module.
type Client struct {
	ID string
	// Manifest is nil if the stored manifest no longer validates (for
	// example after an update reserved its ID); such a client cannot sign
	// anyone in until it is set again or removed.
	Manifest *manifest.Manifest
	// TooNew: the stored manifest needs a newer VereinOS (a higher module
	// contract, manifest.ErrContractTooNew); Manifest is nil then.
	TooNew       bool
	RedirectURIs []string
	CreatedAt    time.Time
	UpdatedAt    time.Time
	secretHash   []byte
}

// CheckRedirectURI accepts an absolute https URI without fragment or user
// info; plain http only for localhost and its subdomains (module hosts of
// a local core, RFC 6761 §6.3), 127.0.0.1 and ::1 (RFC 8252 §7.3).
func CheckRedirectURI(raw string) error {
	fail := func(problem string) error { return fmt.Errorf("%w %q: %s", ErrInvalidRedirectURI, raw, problem) }
	if raw == "" || len(raw) > maxRedirectURILen {
		return fail(fmt.Sprintf("must have 1–%d characters", maxRedirectURILen))
	}
	u, err := url.Parse(raw)
	if err != nil || u.Opaque != "" || u.Host == "" {
		return fail("is not an absolute URL")
	}
	if strings.Contains(raw, "#") {
		return fail("must not have a fragment")
	}
	if u.User != nil {
		return fail("must not contain user info")
	}
	switch u.Scheme {
	case "https":
	case "http":
		if !loopback(u.Hostname()) {
			return fail("must use https:// (plain http only for localhost, *.localhost, 127.0.0.1 and ::1)")
		}
	default:
		return fail("must use https://")
	}
	return nil
}

func loopback(host string) bool {
	host = strings.ToLower(host)
	if host == "localhost" {
		return true
	}
	if sub, ok := strings.CutSuffix(host, ".localhost"); ok {
		return dnsLabels(sub)
	}
	ip := net.ParseIP(host)
	return ip != nil && (ip.Equal(net.IPv4(127, 0, 0, 1)) || ip.Equal(net.IPv6loopback))
}

// dnsLabels reports whether name is one or more dot-separated DNS labels:
// 1–63 characters a–z, 0–9 and '-', not starting or ending with '-'.
func dnsLabels(name string) bool {
	if name == "" {
		return false
	}
	for _, l := range strings.Split(name, ".") {
		if l == "" || len(l) > 63 || l[0] == '-' || l[len(l)-1] == '-' {
			return false
		}
		for _, c := range l {
			if (c < 'a' || c > 'z') && (c < '0' || c > '9') && c != '-' {
				return false
			}
		}
	}
	return true
}

// SetClient registers the module of m as client with the given redirect
// URIs, or replaces the registration. It returns a new client secret (32
// random bytes, base64url) that is stored only as SHA-256; every call
// makes the previous secret invalid. Codes and tokens already issued stay
// valid until they expire.
func SetClient(ctx context.Context, st *store.Store, log *audit.Log, by audit.Actor, m *manifest.Manifest, redirectURIs []string, now time.Time) (string, error) {
	secret := NewClientSecret()
	err := st.Tx(ctx, func(tx *sql.Tx) error {
		return SetClientTx(ctx, tx, log, by, m, redirectURIs, secret, now)
	})
	if errors.Is(err, ErrInvalidRedirectURI) || errors.Is(err, errInvalidClient) || errors.Is(err, ErrCounterTaken) {
		return "", err
	}
	if err != nil {
		return "", fmt.Errorf("oidc: set client: %w", err)
	}
	return secret, nil
}

// errInvalidClient marks a manifest or secret SetClientTx refuses.
var errInvalidClient = errors.New("oidc: invalid client")

// NewClientSecret returns a new client secret: 32 random bytes, base64url
// without padding (43 characters).
func NewClientSecret() string { return NewSecret() }

// SetClientTx is SetClient in the transaction tx with a secret the caller
// made with NewClientSecret, so it can hand the secret on before the
// registration is stored (the supervisor gives it to the module).
func SetClientTx(ctx context.Context, tx *sql.Tx, log *audit.Log, by audit.Actor, m *manifest.Manifest, redirectURIs []string, secret string, now time.Time) error {
	if m == nil {
		return fmt.Errorf("%w: manifest is nil", errInvalidClient)
	}
	if err := m.Validate(); err != nil {
		return fmt.Errorf("%w: manifest: %w", errInvalidClient, err)
	}
	if raw, err := b64.DecodeString(secret); err != nil || len(raw) != 32 {
		return fmt.Errorf("%w: the secret is not 32 bytes in base64url", errInvalidClient)
	}
	if len(redirectURIs) == 0 || len(redirectURIs) > maxRedirectURIs {
		return fmt.Errorf("%w: give 1–%d redirect URIs", ErrInvalidRedirectURI, maxRedirectURIs)
	}
	var errs []error
	for _, u := range redirectURIs {
		errs = append(errs, CheckRedirectURI(u))
	}
	if err := errors.Join(errs...); err != nil {
		return err
	}
	uris := slices.Compact(slices.Sorted(slices.Values(redirectURIs)))
	if err := checkCountersFree(ctx, tx, m); err != nil {
		return err
	}
	manifestJSON, err := json.Marshal(m)
	if err != nil {
		return fmt.Errorf("oidc: encode manifest: %w", err)
	}
	urisJSON, err := json.Marshal(uris)
	if err != nil {
		return fmt.Errorf("oidc: encode redirect URIs: %w", err)
	}
	hash := sha256.Sum256([]byte(secret))
	ts := formatTime(now)
	if _, err := tx.ExecContext(ctx, `INSERT INTO oidc_clients (id, manifest, redirect_uris, secret_sha256, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?)
		ON CONFLICT (id) DO UPDATE SET manifest = excluded.manifest, redirect_uris = excluded.redirect_uris,
			secret_sha256 = excluded.secret_sha256, updated_at = excluded.updated_at`,
		m.ID, string(manifestJSON), string(urisJSON), hash[:], ts, ts); err != nil {
		return err
	}
	_, err = log.AppendTx(ctx, tx, audit.Entry{
		Actor:   by,
		Action:  ActionClientSet,
		Target:  audit.Target{Type: TargetClient, ID: m.ID},
		Details: clientSetDetails(m, len(uris)),
	})
	return err
}

// SetManifestTx replaces the stored manifest of the client m.ID with m in
// the transaction tx, after an update of the module: its secret and
// redirect URIs stay. It checks m like SetClientTx and records
// oidc.client_set with the same details. ErrUnknownClient if there is no
// such client.
func SetManifestTx(ctx context.Context, tx *sql.Tx, log *audit.Log, by audit.Actor, m *manifest.Manifest, now time.Time) error {
	if m == nil {
		return fmt.Errorf("%w: manifest is nil", errInvalidClient)
	}
	if err := m.Validate(); err != nil {
		return fmt.Errorf("%w: manifest: %w", errInvalidClient, err)
	}
	var rawURIs string
	err := tx.QueryRowContext(ctx, `SELECT redirect_uris FROM oidc_clients WHERE id = ?`, m.ID).Scan(&rawURIs)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrUnknownClient
	}
	if err != nil {
		return fmt.Errorf("oidc: client: %w", err)
	}
	var uris []string
	if err := json.Unmarshal([]byte(rawURIs), &uris); err != nil {
		return fmt.Errorf("oidc: client %s: redirect_uris: %w", m.ID, err)
	}
	if err := checkCountersFree(ctx, tx, m); err != nil {
		return err
	}
	manifestJSON, err := json.Marshal(m)
	if err != nil {
		return fmt.Errorf("oidc: encode manifest: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `UPDATE oidc_clients SET manifest = ?, updated_at = ? WHERE id = ?`,
		string(manifestJSON), formatTime(now), m.ID); err != nil {
		return err
	}
	_, err = log.AppendTx(ctx, tx, audit.Entry{
		Actor:   by,
		Action:  ActionClientSet,
		Target:  audit.Target{Type: TargetClient, ID: m.ID},
		Details: clientSetDetails(m, len(uris)),
	})
	return err
}

// checkCountersFree returns ErrCounterTaken if another client than m
// provides one of the counters of m (sdk/counters.md: one module per
// key). It reads the stored manifests as JSON only: a stored manifest
// that no longer validates still holds its key until it is set again or
// removed.
func checkCountersFree(ctx context.Context, tx *sql.Tx, m *manifest.Manifest) error {
	if len(m.Provides.Counters) == 0 {
		return nil
	}
	rows, err := tx.QueryContext(ctx, `SELECT id, manifest FROM oidc_clients WHERE id <> ?`, m.ID)
	if err != nil {
		return fmt.Errorf("oidc: counters of other clients: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var id, raw string
		if err := rows.Scan(&id, &raw); err != nil {
			return fmt.Errorf("oidc: counters of other clients: %w", err)
		}
		var other struct {
			Provides struct {
				Counters []string `json:"counters"`
			} `json:"provides"`
		}
		if err := json.Unmarshal([]byte(raw), &other); err != nil {
			continue
		}
		for _, key := range m.Provides.Counters {
			if slices.Contains(other.Provides.Counters, key) {
				return fmt.Errorf("%w: %q is provided by %q", ErrCounterTaken, key, id)
			}
		}
	}
	return rows.Err()
}

// clientSetDetails names the counts of redirect URIs and rights and the
// core permissions the client was granted, sorted and joined by commas: the
// audit log is the only record of when a module got a permission, since a
// later set overwrites the stored manifest. A list too long for one detail
// value goes on in permissions_2, permissions_3, …
func clientSetDetails(m *manifest.Manifest, uris int) map[string]string {
	d := map[string]string{"redirect_uris": strconv.Itoa(uris), "rights": strconv.Itoa(len(m.Provides.Rights))}
	key, n, cur := "permissions", 1, ""
	for _, p := range slices.Compact(slices.Sorted(slices.Values(m.Permissions))) {
		if cur != "" && utf8.RuneCountInString(cur)+1+utf8.RuneCountInString(p) > audit.MaxDetailValue {
			d[key] = cur
			n++
			key, cur = "permissions_"+strconv.Itoa(n), ""
		}
		if cur != "" {
			cur += ","
		}
		cur += p
	}
	d[key] = cur
	return d
}

// RemoveClient deletes a client with its codes and tokens (cascade).
func RemoveClient(ctx context.Context, st *store.Store, log *audit.Log, by audit.Actor, id string) error {
	return RemoveClientWith(ctx, st, log, by, id, nil)
}

// RemoveClientWith is RemoveClient with details for its audit entry, such
// as who asked for the job when the core cleans up by itself. The consents
// for its import lists go with an entry each.
func RemoveClientWith(ctx context.Context, st *store.Store, log *audit.Log, by audit.Actor, id string, details map[string]string) error {
	err := st.Tx(ctx, func(tx *sql.Tx) error {
		if err := importgate.RevokeTx(ctx, tx, log, by, importgate.ReasonRemoved, `module_id = ?`, id); err != nil {
			return err
		}
		res, err := tx.ExecContext(ctx, `DELETE FROM oidc_clients WHERE id = ?`, id)
		if err != nil {
			return err
		}
		if n, err := res.RowsAffected(); err != nil {
			return err
		} else if n == 0 {
			return ErrUnknownClient
		}
		_, err = log.AppendTx(ctx, tx, audit.Entry{Actor: by, Action: ActionClientRemove, Target: audit.Target{Type: TargetClient, ID: id}, Details: details})
		return err
	})
	if errors.Is(err, ErrUnknownClient) {
		return ErrUnknownClient
	}
	if err != nil {
		return fmt.Errorf("oidc: remove client: %w", err)
	}
	return nil
}

const selectClient = `SELECT id, manifest, redirect_uris, secret_sha256, created_at, updated_at FROM oidc_clients`

// ListClients returns all clients, ordered by ID.
func ListClients(ctx context.Context, st *store.Store) ([]Client, error) {
	rows, err := st.DB().QueryContext(ctx, selectClient+` ORDER BY id`)
	if err != nil {
		return nil, fmt.Errorf("oidc: list clients: %w", err)
	}
	defer rows.Close()
	var out []Client
	for rows.Next() {
		c, err := scanClient(rows)
		if err != nil {
			return nil, fmt.Errorf("oidc: list clients: %w", err)
		}
		out = append(out, c)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("oidc: list clients: %w", err)
	}
	return out, nil
}

// ClientManifests returns the manifests of all clients, for the rights
// catalog. A client whose stored manifest no longer validates (for
// example the reserved ID "core", which could claim core rights) is left
// out with a warning, so one bad registration does not stop the core.
// Rights the catalog refuses for other reasons are left out by the caller
// (vos-core fittingModules).
func ClientManifests(ctx context.Context, st *store.Store, logger *slog.Logger) ([]*manifest.Manifest, error) {
	rows, err := st.DB().QueryContext(ctx, `SELECT id, manifest FROM oidc_clients ORDER BY id`)
	if err != nil {
		return nil, fmt.Errorf("oidc: client manifests: %w", err)
	}
	defer rows.Close()
	var out []*manifest.Manifest
	for rows.Next() {
		var id, raw string
		if err := rows.Scan(&id, &raw); err != nil {
			return nil, fmt.Errorf("oidc: client manifests: %w", err)
		}
		m, ignored, err := manifest.ParseInstalled([]byte(raw))
		if err != nil || m.ID != id {
			logger.WarnContext(ctx, "oidc: the stored manifest of a client is invalid; its rights are missing and it cannot sign anyone in. Run `vos-core oidc-client set` again or remove the client.", "client", id)
			continue
		}
		if len(ignored) > 0 {
			logger.WarnContext(ctx, "oidc: the stored manifest of a client breaks rules the core added later; it leaves out the fields named (names show as IDs, prerequisites and suggested roles are ignored). Update the module.", "client", id, "fields", ignored)
		}
		out = append(out, m)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("oidc: client manifests: %w", err)
	}
	return out, nil
}

func getClient(ctx context.Context, q interface {
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}, id string) (Client, error) {
	c, err := scanClient(q.QueryRowContext(ctx, selectClient+` WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return Client{}, ErrUnknownClient
	}
	if err != nil {
		return Client{}, fmt.Errorf("oidc: client: %w", err)
	}
	if c.Manifest == nil {
		// ClientManifests has warned at start; for sign-in it does not exist.
		return Client{}, ErrUnknownClient
	}
	return c, nil
}

func scanClient(sc interface{ Scan(dest ...any) error }) (Client, error) {
	var c Client
	var rawManifest, rawURIs, created, updated string
	if err := sc.Scan(&c.ID, &rawManifest, &rawURIs, &c.secretHash, &created, &updated); err != nil {
		return Client{}, err
	}
	if m, _, err := manifest.ParseInstalled([]byte(rawManifest)); err == nil && m.ID == c.ID {
		c.Manifest = m
	} else if errors.Is(err, manifest.ErrContractTooNew) {
		c.TooNew = true
	}
	var err error
	if err := json.Unmarshal([]byte(rawURIs), &c.RedirectURIs); err != nil {
		return Client{}, fmt.Errorf("client %s: redirect_uris: %w", c.ID, err)
	}
	if c.CreatedAt, err = parseTime(created); err != nil {
		return Client{}, fmt.Errorf("client %s: created_at: %w", c.ID, err)
	}
	if c.UpdatedAt, err = parseTime(updated); err != nil {
		return Client{}, fmt.Errorf("client %s: updated_at: %w", c.ID, err)
	}
	return c, nil
}

// NewSecret returns 32 random bytes as base64url; codes, tokens and client
// secrets all use it.
func NewSecret() string {
	var b [32]byte
	_, _ = rand.Read(b[:]) // never fails; crashes the program if the OS has no randomness
	return b64.EncodeToString(b[:])
}
