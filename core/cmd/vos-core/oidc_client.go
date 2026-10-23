package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"slices"
	"strings"
	"text/tabwriter"
	"time"

	"codeberg.org/oerm/vereinos/core/internal/audit"
	"codeberg.org/oerm/vereinos/core/internal/manifest"
	"codeberg.org/oerm/vereinos/core/internal/oidc"
	"codeberg.org/oerm/vereinos/core/internal/roles"
	"codeberg.org/oerm/vereinos/core/internal/store"
)

// cliActor is the audit actor of server commands run on the host.
var cliActor = audit.Actor{Type: audit.ActorSystem, ID: "cli"}

// stringList is a flag that may be given several times.
type stringList []string

func (l *stringList) String() string     { return strings.Join(*l, ",") }
func (l *stringList) Set(v string) error { *l = append(*l, v); return nil }

// runOIDCClient is `vos-core oidc-client set|list|remove`: it registers
// modules as OIDC clients without the supervisor. Like recover it runs on
// the server as the owner of the database. The secret of `set` goes to
// stdout only, hints and errors to stderr. Exit codes: 0 on success, 1 if
// the database fails or the client is unknown, 2 for invalid usage,
// configuration, manifest or redirect URI, a missing or unusable core.key
// (set and remove write audit entries; list needs no key) and when run as
// the wrong user.
func runOIDCClient(ctx context.Context, args []string, env recoverEnv) int {
	errf := func(format string, a ...any) { fmt.Fprintf(env.stderr, "vos-core oidc-client: "+format+"\n", a...) }
	usage := func() {
		fmt.Fprintln(env.stderr, "usage: vos-core oidc-client set --manifest modules/<id>/module.json --redirect-uri <url> [--redirect-uri <url> …]")
		fmt.Fprintln(env.stderr, "       vos-core oidc-client list")
		fmt.Fprintln(env.stderr, "       vos-core oidc-client remove <id>")
		fmt.Fprintln(env.stderr, "Registers a module for sign-in through the core (OpenID Connect).")
	}
	if len(args) == 0 {
		usage()
		return exitConfig
	}
	switch args[0] {
	case "set":
		return oidcClientSet(ctx, args[1:], env, errf)
	case "list":
		if len(args) != 1 {
			usage()
			return exitConfig
		}
		return oidcClientList(ctx, env, errf)
	case "remove":
		if len(args) != 2 || args[1] == "" || strings.HasPrefix(args[1], "-") {
			usage()
			return exitConfig
		}
		return oidcClientRemove(ctx, args[1], env, errf)
	case "-h", "--help", "help":
		usage()
		return 0
	default:
		usage()
		return exitConfig
	}
}

func oidcClientSet(ctx context.Context, args []string, env recoverEnv, errf func(string, ...any)) int {
	fset := flag.NewFlagSet("vos-core oidc-client set", flag.ContinueOnError)
	fset.SetOutput(env.stderr)
	path := fset.String("manifest", "", "path of the module manifest (modules/<id>/module.json)")
	var uris stringList
	fset.Var(&uris, "redirect-uri", "redirect URI of the module, exactly as it sends it (https; http only for localhost); repeat for several")
	if err := fset.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return exitConfig
	}
	if fset.NArg() > 0 || *path == "" || len(uris) == 0 {
		errf("--manifest and at least one --redirect-uri are required")
		return exitConfig
	}
	m, err := manifest.Load(*path)
	if err != nil {
		errf("manifest %s: %v", *path, err)
		return exitConfig
	}
	var bad []error
	for _, u := range uris {
		if err := oidc.CheckRedirectURI(u); err != nil {
			bad = append(bad, err)
		}
	}
	if len(bad) > 0 {
		for _, err := range bad {
			errf("%v", err)
		}
		return exitConfig
	}

	cfg, key, st, code := openCoreStore(ctx, env, "oidc-client set", true, errf)
	if code != 0 {
		return code
	}
	defer st.Close()
	log, err := audit.New(st, audit.Options{Key: key})
	if err != nil {
		errf("%v", err)
		return exitRuntime
	}
	// The next start builds the roles catalog from all clients; a manifest
	// that would break it is refused here instead of stopping the core.
	if err := checkCatalog(ctx, st, m); errors.Is(err, errCatalog) {
		errf("manifest %s: %v", *path, err)
		return exitConfig
	} else if err != nil {
		errf("%v", err)
		return exitRuntime
	}
	secret, err := oidc.SetClient(ctx, st, log, cliActor, m, uris, env.now())
	if errors.Is(err, oidc.ErrInvalidRedirectURI) {
		errf("%v", err)
		return exitConfig
	}
	if err != nil {
		errf("%v", err)
		return exitRuntime
	}
	issuer := strings.TrimSuffix(cfg.PublicURL, "/")
	fmt.Fprintf(env.stderr, "Client %q is registered. Give the module these settings:\n", m.ID)
	fmt.Fprintf(env.stderr, "  issuer:        %s (discovery: %s%s)\n", issuer, issuer, oidc.DiscoveryPath)
	fmt.Fprintf(env.stderr, "  client_id:     %s\n", m.ID)
	fmt.Fprintln(env.stderr, "  client_secret: the line on stdout. It is shown only now; `set` again makes a new one and the old one stops working.")
	if len(m.Provides.Rights) > 0 {
		fmt.Fprintln(env.stderr, "Restart vos-core so that roles can grant the rights of the module.")
	}
	fmt.Fprintln(env.stdout, secret)
	return 0
}

// errCatalog marks a manifest the roles catalog would refuse.
var errCatalog = errors.New("the rights of the module do not fit the rights catalog")

// checkCatalog reports whether roles.NewCatalog accepts m together with
// the stored clients the next start will take (those fittingModules keeps,
// a stored manifest of m.ID replaced by m). Database errors are
// returned unwrapped, a refusal wraps errCatalog.
func checkCatalog(ctx context.Context, st *store.Store, m *manifest.Manifest) error {
	stored, err := oidc.ClientManifests(ctx, st, slog.New(slog.DiscardHandler))
	if err != nil {
		return err
	}
	ms := fittingModules(slices.DeleteFunc(stored, func(s *manifest.Manifest) bool { return s.ID == m.ID }), slog.New(slog.DiscardHandler))
	if _, err := roles.NewCatalog(append(ms, m)...); err != nil {
		return fmt.Errorf("%w: %v", errCatalog, err)
	}
	return nil
}

func oidcClientList(ctx context.Context, env recoverEnv, errf func(string, ...any)) int {
	_, _, st, code := openCoreStore(ctx, env, "oidc-client list", false, errf)
	if code != 0 {
		return code
	}
	defer st.Close()
	clients, err := oidc.ListClients(ctx, st)
	if err != nil {
		errf("%v", err)
		return exitRuntime
	}
	printClients(env.stdout, clients)
	return 0
}

func printClients(w io.Writer, clients []oidc.Client) {
	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, "ID\tREDIRECT_URIS\tUPDATED")
	for _, c := range clients {
		id := c.ID
		if c.Manifest == nil {
			id += " (invalid manifest: set again or remove)"
		}
		fmt.Fprintf(tw, "%s\t%s\t%s\n", id, strings.Join(c.RedirectURIs, " "), c.UpdatedAt.UTC().Format(time.RFC3339))
	}
	_ = tw.Flush()
}

func oidcClientRemove(ctx context.Context, id string, env recoverEnv, errf func(string, ...any)) int {
	_, key, st, code := openCoreStore(ctx, env, "oidc-client remove", true, errf)
	if code != 0 {
		return code
	}
	defer st.Close()
	log, err := audit.New(st, audit.Options{Key: key})
	if err != nil {
		errf("%v", err)
		return exitRuntime
	}
	if err := oidc.RemoveClient(ctx, st, log, cliActor, id); err != nil {
		if errors.Is(err, oidc.ErrUnknownClient) {
			errf("there is no client %q. `vos-core oidc-client list` shows the clients.", id)
			return exitRuntime
		}
		errf("%v", err)
		return exitRuntime
	}
	fmt.Fprintf(env.stderr, "Client %q is removed with its open codes and tokens. The module can no longer sign anyone in.\n", id)
	return 0
}
