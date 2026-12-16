package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net/url"
	"slices"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/vereinos/vereinos/core/internal/audit"
	"github.com/vereinos/vereinos/core/internal/ingress"
	"github.com/vereinos/vereinos/core/internal/manifest"
	"github.com/vereinos/vereinos/core/internal/oidc"
	"github.com/vereinos/vereinos/core/internal/roles"
	"github.com/vereinos/vereinos/core/internal/store"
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
		fmt.Fprintln(env.stderr, "usage: vos-core oidc-client set --manifest modules/<id>/module.json --redirect-uri </path>|<url> [--redirect-uri … ]")
		fmt.Fprintln(env.stderr, "       vos-core oidc-client list")
		fmt.Fprintln(env.stderr, "       vos-core oidc-client remove <id>")
		fmt.Fprintln(env.stderr, "Registers a module for sign-in through the core (OpenID Connect).")
		fmt.Fprintln(env.stderr, "For a module with a web surface give the callback path, e.g. --redirect-uri /callback:")
		fmt.Fprintln(env.stderr, "the core puts it on the address of the module (docs/ingress.md).")
	}
	if len(args) == 0 {
		usage()
		return exitConfig
	}
	if isFlagHelp(args[0]) {
		usage()
		return 0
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
	fset.Var(&uris, "redirect-uri", "redirect URI of the module: a path like /callback on the address of the module (needs ingress in module.json), or a full URL exactly as the module sends it (https; http only for localhost); repeat for several")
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
	paths := false
	for _, u := range uris {
		if strings.HasPrefix(u, "/") {
			paths = true
			if err := checkRedirectPath(u); err != nil {
				bad = append(bad, err)
			}
		} else if err := oidc.CheckRedirectURI(u); err != nil {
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
	// The redirect URIs of a module with a surface live on its address,
	// so the address comes first.
	ip, err := ingress.PublicIP(cfg.PublicURL)
	if err != nil {
		errf("%v", err)
		return exitConfig
	}
	var moduleURL string
	if m.Ingress != nil && ingress.ValidLabel(m.ID) && !ip {
		label, err := ingress.EnsureAddress(ctx, st, m.ID)
		if err != nil {
			errf("%v", err)
			return exitRuntime
		}
		if moduleURL, err = ingress.ModuleURL(cfg.PublicURL, label); err != nil {
			errf("%v", err)
			return exitConfig
		}
	}
	// A failed registration leaves no address behind.
	dropAddress := func() {
		if err := ingress.DropUnusedAddress(ctx, st, m.ID); err != nil {
			errf("%v", err)
		}
	}
	if paths && moduleURL == "" {
		dropAddress()
		errf("a redirect URI path like /callback needs a module with a web surface (\"ingress\" in module.json) and a public_url with a host name; give the full URL instead.")
		return exitConfig
	}
	resolved, bad := resolveRedirectURIs(cfg.PublicURL, moduleURL, uris)
	if len(bad) > 0 {
		dropAddress()
		for _, err := range bad {
			errf("%v", err)
		}
		return exitConfig
	}
	secret, err := oidc.SetClient(ctx, st, log, cliActor, m, resolved, env.now())
	if err != nil {
		dropAddress()
	}
	if errors.Is(err, oidc.ErrInvalidRedirectURI) {
		errf("%v", err)
		return exitConfig
	}
	if errors.Is(err, oidc.ErrCounterTaken) {
		errf("manifest %s: %v. Only one module may provide a counter of the top bar (sdk/counters.md): remove the other module first, or take the key out of provides.counters.", *path, err)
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
	if moduleURL != "" {
		fmt.Fprintf(env.stderr, "  module_url:    %s\n", moduleURL)
	}
	fmt.Fprintln(env.stderr, "  client_secret: the line on stdout. It is shown only now; `set` again makes a new one and the old one stops working.")
	if len(m.Provides.Rights) > 0 {
		fmt.Fprintln(env.stderr, "Restart vos-core so that roles can grant the rights of the module.")
	}
	fmt.Fprintln(env.stdout, secret)
	return 0
}

// checkRedirectPath accepts the path form of --redirect-uri: one leading
// slash, no backslash, fragment or control character. The full URI is
// checked once the address of the module is known.
func checkRedirectPath(p string) error {
	if strings.HasPrefix(p, "//") || strings.ContainsAny(p, `\#`) || strings.ContainsFunc(p, func(r rune) bool { return r < 0x20 || r == 0x7f }) {
		return fmt.Errorf("%w %q: a path must start with a single / and contain no backslash, # or control characters", oidc.ErrInvalidRedirectURI, p)
	}
	return nil
}

// resolveRedirectURIs puts paths on moduleURL and refuses absolute URIs on
// another subdomain of the core host than the module host, such as the
// address <id>.<host> of earlier versions. moduleURL is empty for a module
// without surface; then nothing is refused here.
func resolveRedirectURIs(publicURL, moduleURL string, uris []string) ([]string, []error) {
	out := make([]string, 0, len(uris))
	var bad []error
	coreHost, moduleHost := hostOf(publicURL), hostOf(moduleURL)
	for _, u := range uris {
		if strings.HasPrefix(u, "/") {
			u = moduleURL + strings.TrimPrefix(u, "/")
		}
		if err := oidc.CheckRedirectURI(u); err != nil {
			bad = append(bad, err)
			continue
		}
		if h := hostOf(u); moduleURL != "" && coreHost != "" && strings.HasSuffix(h, "."+coreHost) && h != moduleHost {
			bad = append(bad, fmt.Errorf("%w %q: the module opens under %s, not on %s. Give the path instead, e.g. --redirect-uri /callback",
				oidc.ErrInvalidRedirectURI, u, moduleURL, h))
			continue
		}
		out = append(out, u)
	}
	return out, bad
}

// hostOf returns the host name of raw, lowercased and without trailing
// dot, or "".
func hostOf(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	return strings.TrimSuffix(strings.ToLower(u.Hostname()), ".")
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
	cfg, _, st, code := openCoreStore(ctx, env, "oidc-client list", false, errf)
	if code != 0 {
		return code
	}
	defer st.Close()
	clients, err := oidc.ListClients(ctx, st)
	if err != nil {
		errf("%v", err)
		return exitRuntime
	}
	addrs, err := ingress.Addresses(ctx, st)
	if err != nil {
		errf("%v", err)
		return exitRuntime
	}
	printClients(env.stdout, cfg.PublicURL, clients, addrs)
	return 0
}

// printClients lists the clients with the URL of their surface, "-" for
// modules without address.
func printClients(w io.Writer, publicURL string, clients []oidc.Client, addrs map[string]string) {
	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, "ID\tURL\tREDIRECT_URIS\tUPDATED")
	for _, c := range clients {
		id := c.ID
		if c.Manifest == nil {
			id += " (invalid manifest: set again or remove)"
		}
		u := "-"
		if label, ok := addrs[c.ID]; ok {
			if mu, err := ingress.ModuleURL(publicURL, label); err == nil {
				u = mu
			}
		}
		fmt.Fprintf(tw, "%s\t%s\t%s\t%s\n", id, u, strings.Join(c.RedirectURIs, " "), c.UpdatedAt.UTC().Format(time.RFC3339))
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
	fmt.Fprintf(env.stderr, "Client %q is removed with its open codes, tokens and its address. The module can no longer sign anyone in; registered again, it gets a new address.\n", id)
	return 0
}
