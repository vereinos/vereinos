package main

import (
	"context"
	"fmt"
	"io"

	"codeberg.org/oerm/vereinos/core/internal/audit"
	"codeberg.org/oerm/vereinos/core/internal/config"
	"codeberg.org/oerm/vereinos/core/internal/store"
)

// exitBroken is the exit code of `vos-core audit verify` for a broken chain.
const exitBroken = 3

// runAudit is `vos-core audit verify`: it checks the HMAC chain of the
// audit log (see audit.Verify) on the server, as the owner of core.db, with
// the existing core.key. It writes no audit entry. The result goes to
// stdout and names only sequence numbers and the reason, never content.
// Exit codes: 0 intact, 1 runtime error (no database, say), 2 invalid
// usage, configuration, key or user, 3 broken chain. env.now is unused.
func runAudit(ctx context.Context, args []string, env recoverEnv) int {
	errf := func(format string, a ...any) {
		fmt.Fprintf(env.stderr, "vos-core audit verify: "+format+"\n", a...)
	}
	usage := func(w io.Writer) {
		fmt.Fprintln(w, "usage: vos-core audit verify")
		fmt.Fprintln(w, "Checks that no audit log entry was changed, inserted or removed (except the newest ones).")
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

	cfg, err := config.Load(env.environ)
	if err != nil {
		printConfigErrors(env.stderr, err)
		return exitConfig
	}
	dbPath, code := checkDatabase(cfg, "audit verify", env.euid(), errf)
	if code != 0 {
		return code
	}
	key, code := readCoreKey(cfg.DataDir, errf)
	if code != 0 {
		return code
	}
	st, err := store.Open(ctx, dbPath)
	if err != nil {
		errf("%v", err)
		return exitRuntime
	}
	defer st.Close()

	rep, err := audit.Verify(ctx, st.DB(), key)
	if err != nil {
		errf("%v", err)
		return exitRuntime
	}
	if rep.Break != nil {
		fmt.Fprintf(env.stdout, "audit log broken at seq %d: %s\n", rep.Break.Seq, rep.Break.Reason)
		fmt.Fprintln(env.stderr, breakHint)
		return exitBroken
	}
	fmt.Fprintln(env.stdout, intactLine(rep))
	return 0
}

// breakHint is the next step after a broken chain, on stderr so stdout
// keeps its one-line format.
const breakHint = `Next: keep a copy of core.db and core.key and change or delete nothing. ` +
	`See docs/konfiguration.md, section "Was tun bei Bruch?".`

// intactLine describes an intact chain in one line.
func intactLine(rep audit.Report) string {
	s := "audit log intact: no entries with checksum"
	if rep.Checked > 0 {
		s = fmt.Sprintf("audit log intact: %s (seq %d–%d)", plural(rep.Checked, "entry", "entries"), rep.FirstSeq, rep.LastSeq)
	}
	if rep.Legacy > 0 {
		s += fmt.Sprintf(", %s without checksum", plural(rep.Legacy, "older entry", "older entries"))
	}
	return s
}

func plural(n int64, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return fmt.Sprintf("%d %s", n, many)
}
