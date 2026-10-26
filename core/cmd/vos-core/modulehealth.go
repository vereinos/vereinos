package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"

	"codeberg.org/oerm/vereinos/core/internal/ingress"
	"codeberg.org/oerm/vereinos/core/internal/modcall"
	"codeberg.org/oerm/vereinos/core/internal/oidc"
)

const moduleHealthUsage = `usage: vos-core module-health <id>
Calls GET /vos/health of a module at its upstream (vos-core ingress set),
with a call token of the core, and prints status code and duration.
`

// runModuleHealth is `vos-core module-health <id>`. Like oidc-client it
// runs on the server as the owner of the database and needs core.key: the
// call token is signed with the OIDC signing key. The result goes to
// stdout, hints and errors to stderr. Exit codes: 0 for a 2xx answer, 1
// for any other answer, an unreachable module, a missing signing key or a
// database error, 2 for invalid usage or configuration, an unknown module,
// a module without upstream, a missing or unusable core.key and when run
// as the wrong user.
func runModuleHealth(ctx context.Context, args []string, env recoverEnv, opts modcall.Options) int {
	errf := func(format string, a ...any) { fmt.Fprintf(env.stderr, "vos-core module-health: "+format+"\n", a...) }
	if len(args) == 1 && slices.Contains([]string{"-h", "--help", "help"}, args[0]) {
		fmt.Fprint(env.stderr, moduleHealthUsage)
		return 0
	}
	if len(args) != 1 || args[0] == "" || strings.HasPrefix(args[0], "-") {
		fmt.Fprint(env.stderr, moduleHealthUsage)
		return exitConfig
	}
	id := args[0]

	cfg, key, st, code := openCoreStore(ctx, env, "module-health "+id, true, errf)
	if code != 0 {
		return code
	}
	defer st.Close()
	clients, err := oidc.ListClients(ctx, st)
	if err != nil {
		errf("%v", err)
		return exitRuntime
	}
	if !slices.ContainsFunc(clients, func(c oidc.Client) bool { return c.ID == id }) {
		errf("there is no module %q. `vos-core oidc-client list` shows the modules.", id)
		return exitConfig
	}
	routes, err := ingress.List(ctx, st)
	if err != nil {
		errf("%v", err)
		return exitRuntime
	}
	i := slices.IndexFunc(routes, func(r ingress.Route) bool { return r.ModuleID == id })
	if i < 0 {
		errf("module %q has no upstream. Set it with `vos-core ingress set %s --upstream …`.", id, id)
		return exitConfig
	}
	signer, err := oidc.NewCallSigner(ctx, st, oidc.CallSignerOptions{PublicURL: cfg.PublicURL, Key: key, Now: env.now})
	if errors.Is(err, oidc.ErrNoSigningKey) {
		errf("there is no signing key for this core.key yet. Start vos-core once, then try again.")
		return exitRuntime
	}
	if err != nil {
		errf("%v", err)
		return exitRuntime
	}
	res, err := modcall.New(signer, opts).Health(ctx, id, routes[i].Upstream)
	if err != nil {
		errf("%v", err)
		return exitRuntime
	}
	fmt.Fprintf(env.stdout, "%s: %d %s in %s\n", id, res.Status, http.StatusText(res.Status), res.Duration.Round(time.Millisecond))
	if res.Status >= 200 && res.Status < 300 {
		return 0
	}
	if res.Status == http.StatusUnauthorized {
		iss := signer.Issuer()
		errf("the module refused the call token. Check that the clocks of server and module agree (at most 30 seconds apart), that the module expects the issuer %s and the module ID %q, and that it loads the keys from %s%s.",
			iss, id, iss, oidc.JWKSPath)
	}
	return exitRuntime
}
