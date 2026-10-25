package main

import (
	"context"
	"fmt"
	"io"

	"codeberg.org/oerm/vereinos/core/internal/inbox"
)

// runInbox is `vos-core inbox verify`: it checks the proof of the inbox
// (see inbox.Verify) on the server, as the owner of core.db, with the
// existing core.key: the MAC of every document row, the PDFs under
// <data_dir>/inbox, the chain of events and that every delivery matches
// its events. It changes nothing. The result goes to stdout and names
// only sequence numbers, IDs and the reason, never content. Exit codes as
// `vos-core audit verify`: 0 intact, 1 runtime error, 2 invalid usage,
// configuration, key or user, 3 broken.
func runInbox(ctx context.Context, args []string, env recoverEnv) int {
	errf := func(format string, a ...any) {
		fmt.Fprintf(env.stderr, "vos-core inbox verify: "+format+"\n", a...)
	}
	usage := func(w io.Writer) {
		fmt.Fprintln(w, "usage: vos-core inbox verify")
		fmt.Fprintln(w, "Checks that no inbox document, PDF or event was changed, inserted or removed (except the newest events).")
		fmt.Fprintln(w, "Exit codes: 0 intact, 1 runtime error, 2 invalid usage, configuration, core.key or user, 3 broken.")
	}
	if len(args) == 1 && (args[0] == "-h" || args[0] == "--help" || args[0] == "help") {
		usage(env.stdout)
		return 0
	}
	if len(args) != 1 || args[0] != "verify" {
		usage(env.stderr)
		return exitConfig
	}
	cfg, key, st, code := openCoreStore(ctx, env, "inbox verify", true, errf)
	if code != 0 {
		return code
	}
	defer st.Close()

	rep, err := inbox.Verify(ctx, st.DB(), key, inboxDir(cfg.DataDir))
	if err != nil {
		errf("%v", err)
		return exitRuntime
	}
	if rep.Break != nil {
		fmt.Fprintf(env.stdout, "inbox broken at %s: %s\n", rep.Break.Where, rep.Break.Reason)
		fmt.Fprintln(env.stderr, inboxBreakHint)
		return exitBroken
	}
	fmt.Fprintf(env.stdout, "inbox intact: %s, %s, %s, %s\n", plural(rep.Documents, "document", "documents"),
		plural(rep.Files, "file", "files"), plural(rep.Deliveries, "delivery", "deliveries"), plural(rep.Events, "event", "events"))
	return 0
}

// inboxBreakHint is the next step after a broken proof.
const inboxBreakHint = `Next: keep a copy of core.db, core.key and the directory inbox and change or delete nothing. ` +
	`See docs/postfach.md, section "Was tun bei Bruch?".`
