package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/vereinos/vereinos/core/internal/audit"
	"github.com/vereinos/vereinos/core/internal/certs"
	"github.com/vereinos/vereinos/core/internal/config"
)

// runTLS is `vos-core tls status|retry [<host>]`: it shows the
// certificates the core orders itself with tls "acme" and lifts backoff
// and pause (docs/tls.md). Like ingress it runs on the server as the owner
// of the database; hints and errors go to stderr, the table to stdout.
// Exit codes: 0 on success, 1 if the database fails, 2 for invalid usage
// or configuration, an unknown host (retry), a missing or unusable
// core.key (retry writes an audit entry; status needs no key) and when run
// as the wrong user.
func runTLS(ctx context.Context, args []string, env recoverEnv) int {
	errf := func(format string, a ...any) { fmt.Fprintf(env.stderr, "vos-core tls: "+format+"\n", a...) }
	usage := func() { fmt.Fprint(env.stderr, tlsUsage) }
	if len(args) == 0 {
		usage()
		return exitConfig
	}
	if isFlagHelp(args[0]) {
		usage()
		return 0
	}
	switch args[0] {
	case "status":
		if len(args) != 1 {
			usage()
			return exitConfig
		}
		return tlsStatus(ctx, env, errf)
	case "retry":
		if len(args) > 2 || len(args) == 2 && (args[1] == "" || strings.HasPrefix(args[1], "-")) {
			usage()
			return exitConfig
		}
		host := ""
		if len(args) == 2 {
			host = strings.TrimSuffix(strings.ToLower(args[1]), ".")
		}
		return tlsRetry(ctx, host, env, errf)
	default:
		usage()
		return exitConfig
	}
}

const tlsUsage = `usage: vos-core tls status
       vos-core tls retry [<host>]
With tls "acme" the core orders and renews the certificates of its host and
of every module host itself. status shows host, state, reason, end of the
certificate and next attempt as stored in the database, with a hint for
every problem. retry clears waits and the pause of one host (or of all);
the running core tries again within a minute. Hosts with a valid
certificate not yet due for renewal get no new order.
Example:
  sudo -u vereinos vos-core tls retry verein.example
Details: docs/tls.md
`

func tlsStatus(ctx context.Context, env recoverEnv, errf func(string, ...any)) int {
	cfg, _, st, code := openCoreStore(ctx, env, "tls status", false, errf)
	if code != 0 {
		return code
	}
	defer st.Close()
	hosts, err := certs.Status(ctx, st)
	if err != nil {
		errf("%v", err)
		return exitRuntime
	}
	now := env.now()
	printTLSStatus(env.stdout, hosts, now)
	switch {
	case cfg.TLS != config.TLSACME:
		fmt.Fprintf(env.stderr, "tls is %q: the core orders no certificates. Set \"tls\": \"acme\" to let it (docs/tls.md).\n", cfg.TLS)
	case len(hosts) == 0:
		fmt.Fprintln(env.stderr, "No hosts yet: the running core lists them at its start and every 5 minutes.")
	default:
		printTLSHints(env.stderr, hosts)
		fmt.Fprintln(env.stderr, "This is the state stored in the database; the running core updates it at every attempt. If the core does not run, nothing changes.")
	}
	return 0
}

func printTLSStatus(w io.Writer, hosts []certs.HostStatus, now time.Time) {
	orDash := func(s string) string {
		if s == "" {
			return "-"
		}
		return s
	}
	when := func(t time.Time) string {
		if t.IsZero() {
			return "-"
		}
		s := t.UTC().Format(time.RFC3339)
		if d := t.Sub(now); d > 0 {
			s += " (in " + roughDuration(d) + ")"
		}
		return s
	}
	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, "HOST\tSTATE\tREASON\tVALID UNTIL\tNEXT ATTEMPT")
	for _, h := range hosts {
		fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\n", h.Host, h.State, orDash(h.Reason), when(h.NotAfter), when(h.NextAttempt))
	}
	_ = tw.Flush()
}

// printTLSHints writes, for every host that needs attention, what is wrong
// and what to do, from the central table in package certs.
func printTLSHints(w io.Writer, hosts []certs.HostStatus) {
	printed := false
	for _, h := range hosts {
		var lines []string
		if hint, ok := certs.Hints[h.Reason]; ok {
			lines = append(lines, hint)
		}
		switch {
		case h.State == "paused":
			lines = append(lines, certs.HintPaused)
		case h.State == "pending" && h.Reason == "":
			lines = append(lines, certs.HintFirstAttempt)
		}
		for _, l := range lines {
			if !printed {
				fmt.Fprintln(w, "")
				printed = true
			}
			fmt.Fprintf(w, "%s: %s\n", h.Host, strings.ReplaceAll(l, "<host>", h.Host))
		}
	}
	if printed {
		fmt.Fprintln(w, "More: docs/tls.md#fehlersuche")
	}
}

// roughDuration says d in its largest unit: "3 days", "5 h", "12 min".
func roughDuration(d time.Duration) string {
	switch {
	case d >= 48*time.Hour:
		return fmt.Sprintf("%d days", int(d/(24*time.Hour)))
	case d >= 2*time.Hour:
		return fmt.Sprintf("%d h", int(d/time.Hour))
	case d >= time.Minute:
		return fmt.Sprintf("%d min", int(d/time.Minute))
	}
	return "less than a minute"
}

func tlsRetry(ctx context.Context, host string, env recoverEnv, errf func(string, ...any)) int {
	_, key, st, code := openCoreStore(ctx, env, "tls retry", true, errf)
	if code != 0 {
		return code
	}
	defer st.Close()
	log, err := audit.New(st, audit.Options{Key: key})
	if err != nil {
		errf("%v", err)
		return exitRuntime
	}
	res, err := certs.Retry(ctx, st, log, cliActor, host, env.now())
	switch {
	case errors.Is(err, certs.ErrUnknownHost):
		errf("host %q is not known. `vos-core tls status` lists the hosts.", host)
		return exitConfig
	case err != nil:
		errf("%v", err)
		return exitRuntime
	}
	if len(res.Due)+len(res.Valid) == 0 {
		fmt.Fprintln(env.stderr, "No hosts yet, nothing to reset: the running core lists them at its start and every 5 minutes.")
		return 0
	}
	if len(res.Due) > 0 {
		fmt.Fprintf(env.stderr, "Reset %d host(s): %s. The running core tries again within a minute; `vos-core tls status` shows the outcome.\n", len(res.Due), strings.Join(res.Due, ", "))
	}
	if len(res.Valid) > 0 {
		fmt.Fprintf(env.stderr, "Valid certificate, not due for renewal: %s. Nothing is ordered now; the core renews it when a third of its lifetime is left.\n", strings.Join(res.Valid, ", "))
	}
	return 0
}
