package main

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"regexp"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/vereinos/vereinos/core/internal/audit"
	"github.com/vereinos/vereinos/core/internal/auth"
	"github.com/vereinos/vereinos/core/internal/auth/extoidc"
)

// Presets of `external-login set --preset`.
const (
	googleIssuer    = "https://accounts.google.com"
	microsoftIssuer = "https://login.microsoftonline.com/%s/v2.0"
)

// tenantPattern is a Microsoft Entra tenant ID (GUID). "common" and
// "organizations" are refused: their ID tokens name the tenant of each
// person as issuer, which the exact issuer check cannot accept.
var tenantPattern = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

// uiMissing is the hint of enable until the web UI has the buttons.
const uiMissing = "Note: the web UI does not offer external sign-in yet; the API (/api/v1/auth/external) is ready for it."

// runExternalLogin is `vos-core external-login
// set|enable|disable|list|remove|identities`: it registers external OpenID
// providers for signing in, switched off until `enable` has checked the
// provider. Like recover it runs on the server as the owner of the
// database, with the actor system/cli. The client secret is read from
// stdin only, never from an argument. `identities` prints the links of one
// account with their subjects, for the information of a person (Art. 15
// GDPR); it only reads. Exit codes: 0 on success, 1 if the database fails,
// the provider or account is unknown or the discovery fails, 2 for invalid
// usage, input or configuration, a missing or unusable core.key (all but
// list and identities write audit entries) and when run as the wrong user.
func runExternalLogin(ctx context.Context, args []string, env recoverEnv) int {
	errf := func(format string, a ...any) { fmt.Fprintf(env.stderr, "vos-core external-login: "+format+"\n", a...) }
	usage := func() {
		fmt.Fprintln(env.stderr, "usage: vos-core external-login set --id <id> (--preset google | --preset microsoft --tenant <guid> | --issuer <url>) --client-id <id> --client-secret-stdin [--name <name>]")
		fmt.Fprintln(env.stderr, "       vos-core external-login enable <id>")
		fmt.Fprintln(env.stderr, "       vos-core external-login disable <id>")
		fmt.Fprintln(env.stderr, "       vos-core external-login list")
		fmt.Fprintln(env.stderr, "       vos-core external-login remove <id>")
		fmt.Fprintln(env.stderr, "       vos-core external-login identities --account <id>")
		fmt.Fprintln(env.stderr, "Lets members sign in through an external OpenID provider. New providers are switched off.")
	}
	if len(args) == 0 {
		usage()
		return exitConfig
	}
	oneID := func() (string, bool) {
		if len(args) != 2 || args[1] == "" || strings.HasPrefix(args[1], "-") {
			usage()
			return "", false
		}
		return args[1], true
	}
	if isFlagHelp(args[0]) {
		usage()
		return 0
	}
	switch args[0] {
	case "set":
		return externalSet(ctx, args[1:], env, errf)
	case "enable", "disable":
		id, ok := oneID()
		if !ok {
			return exitConfig
		}
		return externalSwitch(ctx, id, args[0] == "enable", env, errf)
	case "list":
		if len(args) != 1 {
			usage()
			return exitConfig
		}
		return externalList(ctx, env, errf)
	case "remove":
		id, ok := oneID()
		if !ok {
			return exitConfig
		}
		return externalRemove(ctx, id, env, errf)
	case "identities":
		return externalIdentities(ctx, args[1:], env, errf)
	default:
		usage()
		return exitConfig
	}
}

func externalSet(ctx context.Context, args []string, env recoverEnv, errf func(string, ...any)) int {
	fset := flag.NewFlagSet("vos-core external-login set", flag.ContinueOnError)
	fset.SetOutput(env.stderr)
	id := fset.String("id", "", "short ID of the provider: 2–32 of a–z, 0–9 and -")
	preset := fset.String("preset", "", "google or microsoft")
	tenant := fset.String("tenant", "", "Microsoft Entra tenant ID (GUID), with --preset microsoft")
	issuer := fset.String("issuer", "", "issuer URL of another OpenID provider (https)")
	clientID := fset.String("client-id", "", "client ID at the provider")
	name := fset.String("name", "", "name on the sign-in button (default: from the preset, else the ID)")
	secretStdin := fset.Bool("client-secret-stdin", false, "read the client secret from stdin (required; never pass it as an argument)")
	if err := fset.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return exitConfig
	}
	if fset.NArg() > 0 || *id == "" || *clientID == "" {
		errf("--id and --client-id are required")
		return exitConfig
	}
	if !*secretStdin {
		errf("--client-secret-stdin is required: the client secret is read from stdin, never from an argument")
		return exitConfig
	}
	iss, defName, msg := resolveIssuer(*preset, *tenant, *issuer)
	if msg != "" {
		errf("%s", msg)
		return exitConfig
	}
	if *name == "" {
		*name = defName
		if *name == "" {
			*name = *id
		}
	}
	secret, err := readSecret(env)
	if err != nil {
		errf("%v", err)
		return exitConfig
	}

	cfg, key, st, code := openCoreStore(ctx, env, "external-login set", true, errf)
	if code != 0 {
		return code
	}
	defer st.Close()
	log, err := audit.New(st, audit.Options{Key: key})
	if err != nil {
		errf("%v", err)
		return exitRuntime
	}
	created, err := auth.SetExternalProvider(ctx, st, log, key, cliActor, auth.ExternalProviderInput{
		ID: *id, Name: *name, Issuer: iss, ClientID: *clientID, ClientSecret: secret,
	}, env.now())
	var verr *auth.ValidationError
	switch {
	case errors.As(err, &verr):
		for field, c := range verr.Fields {
			errf("%s is %s", field, c)
		}
		return exitConfig
	case errors.Is(err, auth.ErrTooManyProviders):
		errf("there are %d providers already; remove one first", auth.MaxExternalProviders)
		return exitConfig
	case errors.Is(err, auth.ErrIssuerChanged):
		errf("provider %q has another issuer. Its links belong to that issuer: `remove` it (deleting its links) and `set` it again.", *id)
		return exitConfig
	case err != nil:
		errf("%v", err)
		return exitRuntime
	}
	redirect := auth.ExternalRedirectURI(cfg.PublicURL)
	if created {
		fmt.Fprintf(env.stderr, "Provider %q is registered and switched off. Register this redirect URI at the provider, exactly:\n", *id)
	} else {
		fmt.Fprintf(env.stderr, "Provider %q is updated (switched on or off as before). Its redirect URI:\n", *id)
	}
	fmt.Fprintln(env.stdout, redirect)
	fmt.Fprintf(env.stderr, "Then switch it on: vos-core external-login enable %s\n", *id)
	return 0
}

// resolveIssuer returns issuer and default name for the preset or the
// issuer flag, or a message for invalid usage.
func resolveIssuer(preset, tenant, issuer string) (string, string, string) {
	switch {
	case preset != "" && issuer != "":
		return "", "", "use either --preset or --issuer"
	case preset == "google":
		if tenant != "" {
			return "", "", "--tenant is only for --preset microsoft"
		}
		return googleIssuer, "Google", ""
	case preset == "microsoft":
		if !tenantPattern.MatchString(tenant) {
			return "", "", "--preset microsoft needs --tenant with the tenant ID (a GUID); \"common\" and \"organizations\" do not work, because the issuer of their tokens differs per person"
		}
		return fmt.Sprintf(microsoftIssuer, strings.ToLower(tenant)), "Microsoft", ""
	case preset != "":
		return "", "", fmt.Sprintf("unknown preset %q (google, microsoft)", preset)
	case issuer == "":
		return "", "", "--preset or --issuer is required"
	case tenant != "":
		return "", "", "--tenant is only for --preset microsoft"
	}
	if err := extoidc.CheckIssuer(issuer); err != nil {
		return "", "", err.Error()
	}
	return issuer, "", ""
}

// readSecret reads the client secret: the first line of stdin.
func readSecret(env recoverEnv) (string, error) {
	in := env.stdin
	if in == nil {
		in = os.Stdin
	}
	line, err := bufio.NewReader(io.LimitReader(in, 4096)).ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return "", fmt.Errorf("read the client secret from stdin: %w", err)
	}
	secret := strings.TrimRight(line, "\r\n")
	if secret == "" {
		return "", errors.New("no client secret on stdin")
	}
	return secret, nil
}

// externalSwitch is enable and disable. Enable first checks the provider's
// discovery, so a typo shows here and not at the first sign-in.
func externalSwitch(ctx context.Context, id string, enable bool, env recoverEnv, errf func(string, ...any)) int {
	cmd := "external-login disable"
	if enable {
		cmd = "external-login enable"
	}
	_, key, st, code := openCoreStore(ctx, env, cmd, true, errf)
	if code != 0 {
		return code
	}
	defer st.Close()
	if enable {
		providers, err := auth.ListExternalProviders(ctx, st)
		if err != nil {
			errf("%v", err)
			return exitRuntime
		}
		var p *auth.ExternalProvider
		for i := range providers {
			if providers[i].ID == id {
				p = &providers[i]
			}
		}
		if p == nil {
			errf("there is no provider %q. `vos-core external-login list` shows the providers.", id)
			return exitRuntime
		}
		client, err := extoidc.New(p.Issuer, p.ClientID, "", extoidc.Options{HTTPClient: env.httpClient})
		if err != nil {
			errf("%v", err)
			return exitConfig
		}
		dctx, cancel := context.WithTimeout(ctx, extoidc.Timeout)
		_, err = client.Discover(dctx)
		cancel()
		if err != nil {
			errf("the provider does not answer as expected, so it stays switched off: %v", err)
			return exitRuntime
		}
	}
	log, err := audit.New(st, audit.Options{Key: key})
	if err != nil {
		errf("%v", err)
		return exitRuntime
	}
	if err := auth.SetExternalProviderEnabled(ctx, st, log, cliActor, id, enable, env.now()); err != nil {
		if errors.Is(err, auth.ErrNotFound) {
			errf("there is no provider %q. `vos-core external-login list` shows the providers.", id)
			return exitRuntime
		}
		errf("%v", err)
		return exitRuntime
	}
	if enable {
		fmt.Fprintf(env.stderr, "Provider %q is switched on.\n", id)
		fmt.Fprintln(env.stderr, uiMissing)
	} else {
		fmt.Fprintf(env.stderr, "Provider %q is switched off; its links stay.\n", id)
	}
	return 0
}

func externalList(ctx context.Context, env recoverEnv, errf func(string, ...any)) int {
	_, _, st, code := openCoreStore(ctx, env, "external-login list", false, errf)
	if code != 0 {
		return code
	}
	defer st.Close()
	providers, err := auth.ListExternalProviders(ctx, st)
	if err != nil {
		errf("%v", err)
		return exitRuntime
	}
	tw := tabwriter.NewWriter(env.stdout, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, "ID\tNAME\tISSUER\tCLIENT_ID\tENABLED\tLINKS\tUPDATED")
	for _, p := range providers {
		enabled := "no"
		if p.Enabled {
			enabled = "yes"
		}
		fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\t%d\t%s\n", p.ID, p.Name, p.Issuer, p.ClientID, enabled, p.Identities, p.UpdatedAt.UTC().Format(time.RFC3339))
	}
	_ = tw.Flush()
	return 0
}

func externalRemove(ctx context.Context, id string, env recoverEnv, errf func(string, ...any)) int {
	_, key, st, code := openCoreStore(ctx, env, "external-login remove", true, errf)
	if code != 0 {
		return code
	}
	defer st.Close()
	log, err := audit.New(st, audit.Options{Key: key})
	if err != nil {
		errf("%v", err)
		return exitRuntime
	}
	n, err := auth.RemoveExternalProvider(ctx, st, log, cliActor, id)
	if errors.Is(err, auth.ErrNotFound) {
		errf("there is no provider %q. `vos-core external-login list` shows the providers.", id)
		return exitRuntime
	}
	if err != nil {
		errf("%v", err)
		return exitRuntime
	}
	fmt.Fprintf(env.stderr, "Provider %q is removed.\n", id)
	if n > 0 {
		fmt.Fprintf(env.stderr, "Warning: %d linked account(s) lost this way to sign in, and their links are deleted. An account without a passkey can no longer sign in; `vos-core recover --account <id>` gives it a link for a new passkey.\n", n)
	}
	return 0
}

// externalIdentities is `identities --account <id>`: the links of one
// account with provider, subject and times, on stdout. The subject is the
// only personal datum a provider leaves in the core; the API never shows
// it, so the administration answers a request for information with this.
// It only reads and needs no core.key.
func externalIdentities(ctx context.Context, args []string, env recoverEnv, errf func(string, ...any)) int {
	fset := flag.NewFlagSet("vos-core external-login identities", flag.ContinueOnError)
	fset.SetOutput(env.stderr)
	accountID := fset.String("account", "", "ID of the account")
	if err := fset.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return exitConfig
	}
	if fset.NArg() > 0 || *accountID == "" {
		errf("--account <id> is required")
		return exitConfig
	}
	_, _, st, code := openCoreStore(ctx, env, "external-login identities", false, errf)
	if code != 0 {
		return code
	}
	defer st.Close()
	links, err := auth.AccountExternalSubjects(ctx, st, *accountID)
	if errors.Is(err, auth.ErrNotFound) {
		errf("there is no account %q.", *accountID)
		return exitRuntime
	}
	if err != nil {
		errf("%v", err)
		return exitRuntime
	}
	tw := tabwriter.NewWriter(env.stdout, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, "PROVIDER\tNAME\tSUBJECT\tLINKED\tLAST_USED")
	for _, l := range links {
		used := "-"
		if !l.LastUsedAt.IsZero() {
			used = l.LastUsedAt.UTC().Format(time.RFC3339)
		}
		fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\n", l.Provider, l.Name, l.Subject, l.CreatedAt.UTC().Format(time.RFC3339), used)
	}
	_ = tw.Flush()
	if len(links) == 0 {
		fmt.Fprintf(env.stderr, "Account %s has no external links.\n", *accountID)
	}
	return 0
}
