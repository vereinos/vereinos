package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"vereinos.org/vereinos/core/internal/access"
	"vereinos.org/vereinos/core/internal/audit"
	"vereinos.org/vereinos/core/internal/backup"
	"vereinos.org/vereinos/core/internal/capability"
	"vereinos.org/vereinos/core/internal/certs"
	"vereinos.org/vereinos/core/internal/erasure"
	"vereinos.org/vereinos/core/internal/ingress"
	"vereinos.org/vereinos/core/internal/manifest"
	"vereinos.org/vereinos/core/internal/modules"
	"vereinos.org/vereinos/core/internal/oidc"
	"vereinos.org/vereinos/packaging"
)

// newModulesAPI builds /api/v1/modules: the modules of the supervisor (if
// supervisor_socket is set) joined with the OIDC clients, the addresses
// the ingress serves now and its circuit breakers; and the catalog and
// jobs of the supervisor, recorded in the audit log. With the supervisor
// the core sets up address, sign-in and upstream of the modules it
// installs and drops them when it removes one. Start, stop and backup
// asked for in a web terminal wait for the confirmation in the browser
// (c.terminal, built before).
func newModulesAPI(c *core, authz access.Authorizer) (*modules.Handler, error) {
	published, err := capability.ParsePublished(packaging.PublishedModuleDigests)
	if err != nil {
		return nil, fmt.Errorf("published module digests: %w", err)
	}
	opts := modules.Options{
		Registered: func(ctx context.Context) ([]modules.Registered, error) { return registeredModules(ctx, c) },
		URLs:       c.mods.urls,
		// With tls "acme" the page of a new module waits for its
		// certificate; the certificate manager keeps it in the store.
		TLS: c.tlsMode,
		CertState: func(ctx context.Context, host string) (certs.HostStatus, bool, error) {
			return certs.HostState(ctx, c.st, host)
		},
		Disturbed: c.ingress.Disturbed,
		// The setup wizards come from the cache; an install or update
		// that succeeded asks the module again.
		SetupState: func(id string) string { return c.setup.Status(id).State },
		Rights:     c.roles,
		Succeeded:  func(_, id string) { c.setup.Refresh(id) },
		Audit:      c.audit,
		// The erasures waiting for a removed module end with its data.
		Purged:    c.erasure.ModulePurged,
		Store:     c.st,
		Published: published,
		Reload: func(ctx context.Context) {
			if err := c.reloadModules(ctx); err != nil {
				slog.ErrorContext(ctx, "vos-core: building the ingress after a capability changed failed; it takes effect with the next reload", "err", err)
			}
		},
		Roles: c.roles,
		// The supervisor reads the same file for the backup of an update.
		BackupRecipients: backup.DefaultRecipients,
		// The core knows the manifest of a module it registered; only
		// such a module has rights in the catalog of the roles.
		InstalledManifest: func(ctx context.Context, id string) (*manifest.Manifest, error) {
			return installedManifest(ctx, c, id)
		},
	}
	// Everybody who manages modules hears of a publisher added or removed.
	opts.Notifier = c.notify
	opts.Managers = func(ctx context.Context) ([]string, error) {
		holders, err := c.roles.HoldersOfAny(ctx, []access.Right{access.ModulesManage})
		if err != nil {
			return nil, err
		}
		return slices.Sorted(maps.Keys(holders)), nil
	}
	if c.supervisorSocket != "" {
		client := modules.NewClient(c.supervisorSocket, slog.Default())
		opts.Supervisor = client
		opts.Publishers = client
		opts.Provisioner = provisioner{c: c, ingressDir: ingressDirOf(c.supervisorSocket)}
		// Only the key of the module asked for leaves the core, never core.key.
		opts.DataKey = c.moduleDataKey
		opts.Confirmations = c.terminal
		// A rollback with data brings back what was erased in the module
		// since its update began: those erasures are done again at once.
		opts.QueueReplays = func(ctx context.Context, tx *sql.Tx, by audit.Actor, module string, since time.Time) error {
			return queueModuleReplays(ctx, tx, c.audit, by, module, since)
		}
		opts.RunReplays = func(ctx context.Context) error { return replayErasures(ctx, c.members, c.auth, c.erasure) }
	}
	return modules.NewHandler(opts, authz)
}

// queueModuleReplays queues in tx the erasures of members and accounts
// recorded since since again (erasure_replays), recorded as
// erasure.replay_queued by by about module/<module>.
func queueModuleReplays(ctx context.Context, tx *sql.Tx, log *audit.Log, by audit.Actor, module string, since time.Time) error {
	deleted, err := deletionsSince(ctx, tx, since)
	if err != nil {
		return err
	}
	return erasure.QueueReplaysTx(ctx, tx, log, by, audit.Target{Type: "module", ID: module}, deleted)
}

// registeredModules lists the OIDC clients with name and version from
// their manifest, read at every request like the tiles do.
func registeredModules(ctx context.Context, c *core) ([]modules.Registered, error) {
	clients, err := oidc.ListClients(ctx, c.st)
	if err != nil {
		return nil, err
	}
	out := make([]modules.Registered, 0, len(clients))
	for _, cl := range clients {
		r := modules.Registered{ID: cl.ID, Manifest: cl.Manifest, TooNew: cl.TooNew}
		if cl.Manifest != nil {
			r.Name, r.Version, r.Setup = cl.Manifest.Name, cl.Manifest.Version, cl.Manifest.Provides.Setup
		}
		out = append(out, r)
	}
	return out, nil
}

// installedManifest returns the stored manifest of the OIDC client id,
// modules.ErrNotInstalled without one that validates.
func installedManifest(ctx context.Context, c *core, id string) (*manifest.Manifest, error) {
	clients, err := oidc.ListClients(ctx, c.st)
	if err != nil {
		return nil, err
	}
	for _, cl := range clients {
		if cl.ID == id && cl.Manifest != nil {
			return cl.Manifest, nil
		}
	}
	return nil, modules.ErrNotInstalled
}

// callbackPath is where a module installed through the core receives the
// answer of the sign-in (docs/module-anmeldung.md).
const callbackPath = "/callback"

// provisioner keeps in the core what a module installed through the
// supervisor needs: its address, its OIDC client and its upstream, the
// socket of its relay (with dev_relay_ports its port on 127.0.0.1).
type provisioner struct {
	c *core
	// ingressDir is <directory of supervisor_socket>/ingress, where the
	// supervisor puts the sockets of the relays.
	ingressDir string
}

var _ modules.Provisioner = provisioner{}

// upstream derives the socket of the relay of module id; the core never
// takes one from an answer of the supervisor, so no path it reports can
// lead to the supervisor's own socket.
func (p provisioner) upstream(id string) (string, error) {
	if !manifest.ValidID(id) {
		return "", fmt.Errorf("modules: %q is not a module ID", id)
	}
	up := "unix:" + filepath.Join(p.ingressDir, id, "http.sock")
	if _, err := ingress.ParseUpstream(up); err != nil {
		return "", fmt.Errorf("modules: the socket of the relay of %s: %w; choose a shorter supervisor_socket", id, err)
	}
	return up, nil
}

func (p provisioner) Prepare(ctx context.Context, m *manifest.Manifest) (*modules.SignIn, error) {
	if m.Ingress == nil {
		return nil, nil
	}
	if !ingress.ValidLabel(m.ID) {
		return p.noAddress(m.ID)
	}
	ip, err := ingress.PublicIP(p.c.publicURL)
	if err != nil {
		return nil, err
	}
	if ip {
		return p.noAddress(m.ID)
	}
	port := 0
	if p.c.devRelayPorts != 0 {
		if port, err = p.relayPort(ctx, m.ID); err != nil {
			return nil, err
		}
	} else if _, err := p.upstream(m.ID); err != nil {
		return nil, err
	}
	label, err := ingress.EnsureAddress(ctx, p.c.st, m.ID)
	if err != nil {
		return nil, err
	}
	u, err := ingress.ModuleURL(p.c.publicURL, label)
	if err != nil {
		return nil, err
	}
	return &modules.SignIn{ModuleURL: strings.TrimSuffix(u, "/"), Issuer: p.c.oidc.Issuer(), ClientSecret: oidc.NewClientSecret(), RelayPort: port}, nil
}

// noAddress is Prepare for a module with a surface that gets no address:
// the core sets up nothing. With dev_relay_ports that is an error, the
// supervisor needs the port of the relay, and it comes with the sign-in.
func (p provisioner) noAddress(id string) (*modules.SignIn, error) {
	if p.c.devRelayPorts != 0 {
		return nil, fmt.Errorf("modules: %s cannot get an address, which a module with a surface needs with dev_relay_ports", id)
	}
	return nil, nil
}

// errAddressChanged means the address of a module changed between
// Prepare and Register; the module got the old one.
var errAddressChanged = errors.New("modules: the address of the module changed while it was installed")

func (p provisioner) Register(ctx context.Context, by audit.Actor, m *manifest.Manifest, s modules.SignIn) error {
	up, err := p.upstream(m.ID)
	if p.c.devRelayPorts != 0 {
		// The port Prepare chose, checked again: never one outside the range.
		up, err = relayUpstream(s.RelayPort), nil
		if !relayPortOK(p.c.devRelayPorts, s.RelayPort) {
			err = fmt.Errorf("modules: relay port %d of %s is not in dev_relay_ports", s.RelayPort, m.ID)
		}
	}
	if err != nil {
		return err
	}
	now := time.Now()
	err = p.c.st.Tx(ctx, func(tx *sql.Tx) error {
		if err := oidc.SetClientTx(ctx, tx, p.c.audit, by, m, []string{s.ModuleURL + callbackPath}, s.ClientSecret, now); err != nil {
			return err
		}
		label, err := ingress.SetTx(ctx, tx, p.c.audit, by, m.ID, up, now)
		if err != nil {
			return err
		}
		if u, err := ingress.ModuleURL(p.c.publicURL, label); err != nil || strings.TrimSuffix(u, "/") != s.ModuleURL {
			return errAddressChanged
		}
		return nil
	})
	if err != nil {
		return fmt.Errorf("modules: register %s: %w", m.ID, err)
	}
	p.reload(ctx)
	return nil
}

func (p provisioner) Abort(ctx context.Context, id string) error {
	return ingress.DropUnusedAddress(ctx, p.c.st, id)
}

func (p provisioner) Unregister(ctx context.Context, by audit.Actor, id string, details map[string]string) error {
	// The client takes its upstream and address along (cascade).
	if err := oidc.RemoveClientWith(ctx, p.c.st, p.c.audit, by, id, details); err != nil && !errors.Is(err, oidc.ErrUnknownClient) {
		return err
	}
	if err := ingress.DropUnusedAddress(ctx, p.c.st, id); err != nil {
		return err
	}
	p.c.setup.Remove(id)
	p.reload(ctx)
	return nil
}

// UpdateManifest takes over the manifest of an updated module for its
// client; the upstream stays, ingress.path counts through the manifest.
func (p provisioner) UpdateManifest(ctx context.Context, by audit.Actor, m *manifest.Manifest) error {
	err := p.c.st.Tx(ctx, func(tx *sql.Tx) error {
		return oidc.SetManifestTx(ctx, tx, p.c.audit, by, m, time.Now())
	})
	if errors.Is(err, oidc.ErrUnknownClient) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("modules: update the manifest of %s: %w", m.ID, err)
	}
	p.reload(ctx)
	// The new version may bring or drop the wizard.
	p.c.setup.Refresh(m.ID)
	return nil
}

// reload logs a failed reload: what is stored stays and counts from the
// next reload or start.
func (p provisioner) reload(ctx context.Context) {
	if err := p.c.reloadModules(ctx); err != nil {
		slog.ErrorContext(ctx, "vos-core: reloading the modules failed; the change takes effect with the next restart", "err", err)
	}
}
