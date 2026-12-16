package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"slices"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/vereinos/vereinos/core/internal/audit"
	"github.com/vereinos/vereinos/core/internal/ingress"
	"github.com/vereinos/vereinos/core/internal/manifest"
	"github.com/vereinos/vereinos/core/internal/oidc"
	"github.com/vereinos/vereinos/core/internal/store"
)

// runIngress is `vos-core ingress set|list|remove`: it tells the core
// where it reaches the surface of a module, which then opens under the
// address of the module, <id>-<random part>.<host of public_url>
// (docs/ingress.md). Like oidc-client
// it runs on the server as the owner of the database; hints and errors go
// to stderr, the list to stdout. Exit codes: 0 on success, 1 if the
// database fails, 2 for invalid usage or configuration, a module that is
// not registered as OIDC client or has no ingress entry (remove), an
// invalid upstream, a manifest without ingress, an ID that is no DNS
// label, a public_url with an IP address (set), a missing or unusable
// core.key (set and remove write audit entries; list needs no key) and
// when run as the wrong user.
func runIngress(ctx context.Context, args []string, env recoverEnv) int {
	errf := func(format string, a ...any) { fmt.Fprintf(env.stderr, "vos-core ingress: "+format+"\n", a...) }
	usage := func() { fmt.Fprint(env.stderr, ingressUsage) }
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
		return ingressSet(ctx, args[1:], env, errf, usage)
	case "list":
		if len(args) != 1 {
			usage()
			return exitConfig
		}
		return ingressList(ctx, env, errf)
	case "remove":
		if len(args) != 2 || args[1] == "" || strings.HasPrefix(args[1], "-") {
			usage()
			return exitConfig
		}
		return ingressRemove(ctx, args[1], env, errf)
	default:
		usage()
		return exitConfig
	}
}

// ingressUsage is the help of `vos-core ingress`, with an example: wrong
// usage is the common case here.
const ingressUsage = `usage: vos-core ingress set <id> --upstream http://<host>:<port>|unix:<absolute path>
       vos-core ingress list
       vos-core ingress remove <id>
Makes the web surface of a module reachable under its address,
<id>-<random part>.<host of public_url>; set prints it.
<id> is the module ID from module.json (2-32 characters: lowercase letters,
digits and dashes, starting with a letter, not ending with a dash). The
module must be registered first:
  sudo -u vereinos vos-core oidc-client set --manifest modules/<id>/module.json --redirect-uri /callback
Example:
  sudo -u vereinos vos-core ingress set imkerei --upstream http://imkerei:3000
vos-core reads the entries at start: restart it after set and remove,
e.g. sudo systemctl restart <service>. Details: docs/ingress.md
`

// restartHint ends the messages of set and remove.
const restartHint = "Restart vos-core (e.g. sudo systemctl restart <service>, or stop and start it again)"

func ingressSet(ctx context.Context, args []string, env recoverEnv, errf func(string, ...any), usage func()) int {
	fset := flag.NewFlagSet("vos-core ingress set", flag.ContinueOnError)
	fset.SetOutput(env.stderr)
	fset.Usage = func() {
		usage()
		fmt.Fprintln(env.stderr, "Options of set:")
		fset.PrintDefaults()
	}
	upstream := fset.String("upstream", "", "where the core reaches the web surface of the module: http://<host>:<port> or unix:<absolute path>")
	// The ID may come before or after the options.
	var id string
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		id, args = args[0], args[1:]
	}
	if err := fset.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return exitConfig
	}
	if id == "" && fset.NArg() == 1 {
		id = fset.Arg(0)
	} else if fset.NArg() > 0 {
		id = ""
	}
	if id == "" || *upstream == "" {
		errf("give the module ID and --upstream")
		usage()
		return exitConfig
	}
	if _, err := ingress.ParseUpstream(*upstream); err != nil {
		errf("%v", err)
		return exitConfig
	}
	if !manifest.ValidID(id) {
		errf("%q is not a module ID: 2-32 characters, lowercase letters, digits and dashes, starting with a letter (\"core\" is reserved). `vos-core oidc-client list` shows the registered modules.", id)
		return exitConfig
	}
	if !ingress.ValidLabel(id) {
		errf("%q cannot be part of a host name (it ends with \"-\"); the surface opens under <id>-<random part>.<host of public_url>.", id)
		return exitConfig
	}
	cfg, key, st, code := openCoreStore(ctx, env, "ingress set", true, errf)
	if code != 0 {
		return code
	}
	defer st.Close()
	// The config check refuses IP addresses as well; the ingress does not
	// rely on that: an IP address has no subdomains.
	if ip, err := ingress.PublicIP(cfg.PublicURL); err != nil || ip {
		errf("public_url %q needs a host name: module surfaces open under a subdomain of it, and an IP address has no subdomains.", cfg.PublicURL)
		return exitConfig
	}
	log, err := audit.New(st, audit.Options{Key: key})
	if err != nil {
		errf("%v", err)
		return exitRuntime
	}
	label, err := ingress.Set(ctx, st, log, cliActor, id, *upstream, env.now())
	switch {
	case errors.Is(err, ingress.ErrUnknownClient):
		errf("module %q is not registered for sign-in. Run `vos-core oidc-client set --manifest modules/%s/module.json --redirect-uri /callback` (or the callback path of the module) first.",
			id, id)
		return exitConfig
	case errors.Is(err, ingress.ErrNoIngress):
		errf("%v: module %q has no web surface (no \"ingress\" in module.json).", err, id)
		return exitConfig
	case errors.Is(err, ingress.ErrInvalidUpstream), errors.Is(err, ingress.ErrNotDNSLabel):
		errf("%v", err)
		return exitConfig
	case err != nil:
		errf("%v", err)
		return exitRuntime
	}
	moduleURL, err := ingress.ModuleURL(cfg.PublicURL, label)
	if err != nil {
		errf("%v", err)
		return exitConfig
	}
	fmt.Fprintf(env.stderr, "Module %q is set. %s; then it opens under %s (the host name needs DNS, see docs/ingress.md).\n", id, restartHint, moduleURL)
	switch ok, err := redirectOnHost(ctx, st, id, hostOf(moduleURL)); {
	case err != nil:
		errf("%v", err)
		return exitRuntime
	case !ok:
		fmt.Fprintf(env.stderr, "No redirect URI of the module is on %s, so sign-in fails there. Run `vos-core oidc-client set --manifest modules/%s/module.json --redirect-uri /callback` (or the callback path of the module) and give the module the new client_secret.\n",
			hostOf(moduleURL), id)
	}
	return 0
}

// redirectOnHost reports whether a redirect URI of client id is on host.
func redirectOnHost(ctx context.Context, st *store.Store, id, host string) (bool, error) {
	clients, err := oidc.ListClients(ctx, st)
	if err != nil {
		return false, err
	}
	for _, c := range clients {
		if c.ID == id {
			return slices.ContainsFunc(c.RedirectURIs, func(u string) bool { return hostOf(u) == host }), nil
		}
	}
	return false, nil
}

func ingressList(ctx context.Context, env recoverEnv, errf func(string, ...any)) int {
	cfg, _, st, code := openCoreStore(ctx, env, "ingress list", false, errf)
	if code != 0 {
		return code
	}
	defer st.Close()
	routes, err := ingress.List(ctx, st)
	if err != nil {
		errf("%v", err)
		return exitRuntime
	}
	printRoutes(env.stdout, cfg.PublicURL, routes)
	return 0
}

func printRoutes(w io.Writer, publicURL string, routes []ingress.Route) {
	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, "ID\tURL\tUPSTREAM\tUPDATED")
	for _, r := range routes {
		u := "- (run vos-core ingress set again)"
		if r.Label != "" {
			if mu, err := ingress.ModuleURL(publicURL, r.Label); err == nil {
				u = mu
			}
		}
		fmt.Fprintf(tw, "%s\t%s\t%s\t%s\n", r.ModuleID, u, r.Upstream, r.UpdatedAt.UTC().Format(time.RFC3339))
	}
	_ = tw.Flush()
}

func ingressRemove(ctx context.Context, id string, env recoverEnv, errf func(string, ...any)) int {
	_, key, st, code := openCoreStore(ctx, env, "ingress remove", true, errf)
	if code != 0 {
		return code
	}
	defer st.Close()
	log, err := audit.New(st, audit.Options{Key: key})
	if err != nil {
		errf("%v", err)
		return exitRuntime
	}
	if err := ingress.Remove(ctx, st, log, cliActor, id); err != nil {
		if errors.Is(err, ingress.ErrNotSet) {
			errf("module %q has no ingress entry. `vos-core ingress list` shows the entries.", id)
			return exitConfig
		}
		errf("%v", err)
		return exitRuntime
	}
	fmt.Fprintf(env.stderr, "Module %q is removed. %s; then its host answers 404.\n", id, restartHint)
	return 0
}
