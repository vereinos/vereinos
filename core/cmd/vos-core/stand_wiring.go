package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"

	"github.com/vereinos/vereinos/core/internal/access"
	"github.com/vereinos/vereinos/core/internal/config"
	"github.com/vereinos/vereinos/core/internal/modules"
	"github.com/vereinos/vereinos/core/internal/routes"
	"github.com/vereinos/vereinos/core/internal/server"
	"github.com/vereinos/vereinos/core/internal/stand"
	"github.com/vereinos/vereinos/core/internal/transport"
	"github.com/vereinos/vereinos/core/internal/version"
)

// standPath serves the stand of this installation (docs/stand.md).
const standPath = "/api/v1/stand"

// standConfigKeys says for every key of the configuration file whether
// its value goes into the stand. A new key fails TestStandConfigKeys
// until it is added here: true only for a value that is neither secret
// nor personal.
var standConfigKeys = map[string]bool{
	"acme_directory_url":     true,
	"addr":                   true,
	"data_dir":               true,
	"dev_relay_ports":        true,
	"inbox_quota_mb":         true,
	"log_level":              true,
	"member_retention_years": true,
	"public_url":             true,
	"release_url":            true,
	"restore_upload_max_mb":  true,
	"supervisor_socket":      true,
	"tls":                    true,
	"tls_http_addr":          true,
	"tls_https_addr":         true,
	"trusted_proxies":        true,
}

// standURLKeys are the keys with a URL. The configuration checks
// acme_directory_url only with tls "acme", so it and public_url may carry
// user information or a token in the query; the stand keeps neither, for
// release_url as well.
var standURLKeys = map[string]bool{"acme_directory_url": true, "public_url": true, "release_url": true}

// standConfig returns the values of the keys standConfigKeys lets in.
func standConfig(cfg config.Config) (map[string]string, error) {
	out := map[string]string{}
	for key, in := range standConfigKeys {
		if !in {
			continue
		}
		v, err := cfg.Value(key)
		if err != nil {
			return nil, fmt.Errorf("stand: %w", err)
		}
		if standURLKeys[key] {
			v = standURL(v)
		}
		out[key] = v
	}
	return out, nil
}

// standURL returns u without user information, query and fragment; a
// value that is no URL becomes invalidURL, as it might be anything.
func standURL(u string) string {
	if u == "" {
		return ""
	}
	p, err := url.Parse(u)
	if err != nil {
		return invalidURL
	}
	p.User, p.RawQuery, p.ForceQuery, p.Fragment, p.RawFragment = nil, "", false, "", ""
	return p.String()
}

const invalidURL = "(not a valid URL)"

// errSupervisor means the supervisor is configured but did not answer as
// it should; the stand then has no modules to show and is not served.
var errSupervisor = errors.New("stand: the supervisor did not answer")

// buildStand collects the stand from the core: version, schema, the
// configuration of the positive list, the modules of the supervisor (nil
// without one), the role definitions without their assignments and the
// club structure by keys: departments with fee types, groups with their
// rule and bound roles, never who is in them.
func buildStand(ctx context.Context, c *core, sup *modules.Client) (stand.Stand, error) {
	schema, err := c.st.SchemaVersion(ctx)
	if err != nil {
		return stand.Stand{}, fmt.Errorf("stand: schema: %w", err)
	}
	cfg, err := standConfig(c.cfg)
	if err != nil {
		return stand.Stand{}, err
	}
	s := stand.Stand{Core: stand.Core{Version: version.Version, Schema: schema}, Config: cfg, Roles: []stand.Role{}}
	if sup != nil {
		installed, err := sup.Modules(ctx)
		if err != nil {
			return stand.Stand{}, fmt.Errorf("%w: %w", errSupervisor, err)
		}
		s.Modules = make([]stand.Module, 0, len(installed))
		for _, m := range installed {
			s.Modules = append(s.Modules, stand.Module{ID: m.ID, Version: m.Version, Digest: m.Digest})
		}
	}
	rs, err := c.roles.ListRoles(ctx)
	if err != nil {
		return stand.Stand{}, err
	}
	for _, r := range rs {
		rights := make([]string, 0, len(r.Rights))
		for _, right := range r.Rights {
			rights = append(rights, string(right))
		}
		s.Roles = append(s.Roles, stand.Role{ID: r.ID, Name: r.Name, Builtin: r.Builtin, Rights: rights})
	}
	if s.Departments, s.Groups, err = transport.Structure(ctx, c.st.DB()); err != nil {
		return stand.Stand{}, err
	}
	return s, nil
}

// wireStand serves GET standPath for core.system.read, core.roles.read
// and core.groups.read: the stand carries every role definition and the
// groups with their bindings, which system.read alone does not show. It
// changes nothing and never logs the content.
func wireStand(c *core, authz access.Authorizer) []server.Option {
	var sup *modules.Client
	if c.supervisorSocket != "" {
		sup = modules.NewClient(c.supervisorSocket, slog.Default())
	}
	mux := routes.NewMux()
	mux.HandleFunc("GET "+standPath, func(w http.ResponseWriter, r *http.Request) {
		_, err := access.AuthorizeAll(authz, r, access.SystemRead, access.RolesRead, access.GroupsRead)
		switch {
		case errors.Is(err, access.ErrUnauthenticated):
			writeStandError(w, http.StatusUnauthorized, "unauthenticated")
			return
		case errors.Is(err, access.ErrForbidden):
			access.WriteForbidden(w, err)
			return
		case err != nil:
			slog.ErrorContext(r.Context(), "stand: authorization failed", "err", err)
			writeStandError(w, http.StatusInternalServerError, "internal")
			return
		}
		s, err := buildStand(r.Context(), c, sup)
		switch {
		case errors.Is(err, errSupervisor):
			// Never a stand without its modules: it would look like none run.
			slog.WarnContext(r.Context(), "stand: not served", "err", err)
			writeStandError(w, http.StatusServiceUnavailable, "supervisor_unavailable")
			return
		case err != nil:
			slog.ErrorContext(r.Context(), "stand: building the stand failed", "err", err)
			writeStandError(w, http.StatusInternalServerError, "internal")
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(stand.Encode(s))
	})
	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		mux.ServeHTTP(w, r)
	})
	return []server.Option{server.WithAPI(standPath, h)}
}

func writeStandError(w http.ResponseWriter, status int, code string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": code})
}
