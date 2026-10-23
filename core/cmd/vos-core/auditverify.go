package main

import (
	"context"
	"fmt"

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
	usage := func() {
		fmt.Fprintln(env.stderr, "usage: vos-core audit verify")
		fmt.Fprintln(env.stderr, "Checks that no audit log entry was changed, inserted or removed (except the newest ones).")
	}
	if len(args) == 1 && (args[0] == "-h" || args[0] == "--help" || args[0] == "help") {
		usage()
		return 0
	}
	if len(args) != 1 || args[0] != "verify" {
		usage()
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
		return exitBroken
	}
	fmt.Fprintln(env.stdout, intactLine(rep))
	return 0
}

// intactLine describes an intact chain in one line.
func intactLine(rep audit.Report) string {
	s := "audit log intact: no entries with MAC"
	if rep.Checked > 0 {
		s = fmt.Sprintf("audit log intact: %d entries (seq %d–%d)", rep.Checked, rep.FirstSeq, rep.LastSeq)
	}
	if rep.Legacy > 0 {
		s += fmt.Sprintf(", %d older entries without MAC", rep.Legacy)
	}
	return s
}
