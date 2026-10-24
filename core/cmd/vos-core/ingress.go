package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"strings"
	"text/tabwriter"
	"time"

	"codeberg.org/oerm/vereinos/core/internal/audit"
	"codeberg.org/oerm/vereinos/core/internal/ingress"
	"codeberg.org/oerm/vereinos/core/internal/manifest"
)

// runIngress is `vos-core ingress set|list|remove`: it tells the core
// where it reaches the surface of a module, which then opens under
// /m/<id>/ (docs/ingress.md). Like oidc-client it runs on the server as
// the owner of the database; hints and errors go to stderr, the list to
// stdout. Exit codes: 0 on success, 1 if the database fails, 2 for invalid
// usage or configuration, a module that is not registered as OIDC client
// or has no ingress entry (remove), an invalid upstream, a manifest
// without ingress, a missing or unusable core.key (set and remove write
// audit entries; list needs no key) and when run as the wrong user.
func runIngress(ctx context.Context, args []string, env recoverEnv) int {
	errf := func(format string, a ...any) { fmt.Fprintf(env.stderr, "vos-core ingress: "+format+"\n", a...) }
	usage := func() {
		fmt.Fprintln(env.stderr, "usage: vos-core ingress set <id> --upstream http://<host>:<port>|unix:<absolute path>")
		fmt.Fprintln(env.stderr, "       vos-core ingress list")
		fmt.Fprintln(env.stderr, "       vos-core ingress remove <id>")
		fmt.Fprintln(env.stderr, "Makes the surface of a module reachable under /m/<id>/ of the core.")
	}
	if len(args) == 0 {
		usage()
		return exitConfig
	}
	switch args[0] {
	case "set":
		return ingressSet(ctx, args[1:], env, errf)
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
	case "-h", "--help", "help":
		usage()
		return 0
	default:
		usage()
		return exitConfig
	}
}

func ingressSet(ctx context.Context, args []string, env recoverEnv, errf func(string, ...any)) int {
	fset := flag.NewFlagSet("vos-core ingress set", flag.ContinueOnError)
	fset.SetOutput(env.stderr)
	upstream := fset.String("upstream", "", "where the core reaches the module: http://<host>:<port> or unix:<absolute path>")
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
		return exitConfig
	}
	if _, err := ingress.ParseUpstream(*upstream); err != nil {
		errf("%v", err)
		return exitConfig
	}
	if !manifest.ValidID(id) {
		errf("%q is not a module ID. `vos-core oidc-client list` shows the registered modules.", id)
		return exitConfig
	}
	cfg, key, st, code := openCoreStore(ctx, env, "ingress set", true, errf)
	if code != 0 {
		return code
	}
	defer st.Close()
	log, err := audit.New(st, audit.Options{Key: key})
	if err != nil {
		errf("%v", err)
		return exitRuntime
	}
	switch err := ingress.Set(ctx, st, log, cliActor, id, *upstream, env.now()); {
	case errors.Is(err, ingress.ErrUnknownClient):
		errf("module %q is not registered for sign-in. Run `vos-core oidc-client set --manifest modules/%s/module.json --redirect-uri %s/m/%s/…` first.",
			id, id, strings.TrimSuffix(cfg.PublicURL, "/"), id)
		return exitConfig
	case errors.Is(err, ingress.ErrNoIngress):
		errf("%v: module %q has no surface (\"ingress\" in module.json).", err, id)
		return exitConfig
	case errors.Is(err, ingress.ErrInvalidUpstream):
		errf("%v", err)
		return exitConfig
	case err != nil:
		errf("%v", err)
		return exitRuntime
	}
	fmt.Fprintf(env.stderr, "Module %q is set. Restart vos-core; then it opens under %s/m/%s/.\n", id, strings.TrimSuffix(cfg.PublicURL, "/"), id)
	return 0
}

func ingressList(ctx context.Context, env recoverEnv, errf func(string, ...any)) int {
	_, _, st, code := openCoreStore(ctx, env, "ingress list", false, errf)
	if code != 0 {
		return code
	}
	defer st.Close()
	routes, err := ingress.List(ctx, st)
	if err != nil {
		errf("%v", err)
		return exitRuntime
	}
	printRoutes(env.stdout, routes)
	return 0
}

func printRoutes(w io.Writer, routes []ingress.Route) {
	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, "ID\tPATH\tUPSTREAM\tUPDATED")
	for _, r := range routes {
		fmt.Fprintf(tw, "%s\t%s/%s/\t%s\t%s\n", r.ModuleID, ingress.Prefix, r.ModuleID, r.Upstream, r.UpdatedAt.UTC().Format(time.RFC3339))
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
	fmt.Fprintf(env.stderr, "Module %q is removed. Restart vos-core; then /m/%s/ answers 404.\n", id, id)
	return 0
}
