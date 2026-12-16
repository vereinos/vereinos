// fab keeps the factory's state files: board.json, the backlog, job ids,
// the archive selection and the scan for secrets and private data.
// Run it from the repository root: go run ./factory/tools/fab <command>.
// The shell tools next to it (new-job, set-status, merge-job, archive) do
// the Git work and call fab for everything else.
package main

import (
	"errors"
	"fmt"
	"io"
	"os"
)

const (
	boardPath   = "factory/board.json"
	backlogPath = "factory/backlog.md"
	jobsDir     = "factory/jobs"
	allowPath   = "factory/scan-allow.txt"
	privatePath = "factory/scan-private.txt"
)

const usage = `Aufruf (im Wurzelverzeichnis des Repos):
  fab board add <id> "<Titel>" [backlog=<Zeile>] [migration=NNNN]
  fab board set <id> <status> [round=N] [reviews.<lens>=ok|changes|skip|null] [note=…] [decision=merge|human|null] [merge_commit=…]
  fab board get <id> <feld>
  fab backlog start <id> "<Suchtext>"
  fab backlog done <id> [--review "<Kategorien>"] [--commit <Commit>]
  fab backlog reset <id>
  fab id "<Titel>"
  fab select --all | <id>…
  fab scan [--redact] [--require-private] [--private-only] [Pfade]
  fab pr rules <Datei> | list <Datei> <Owner> <Commit> | check <Check> <check-runs-Datei> <statuses-Datei>

Exit: 0 ok, 1 Treffer (scan) oder keine passende Zeile (backlog start), 2 Fehler.
`

// usageError makes run exit with 2 and print the usage.
type usageError struct{ msg string }

func (e usageError) Error() string { return e.msg }

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

// run executes one command and returns the exit code: 0 ok, 1 findings
// (scan) or no matching backlog line (backlog start), 2 everything else:
// wrong use, a refused change, an error reading or writing files. new-job
// relies on 1 meaning only "no line".
func run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprint(stderr, usage)
		return 2
	}
	var err error
	switch args[0] {
	case "board":
		err = cmdBoard(args[1:], stdout)
	case "backlog":
		err = cmdBacklog(args[1:], stdout, stderr)
	case "id":
		if len(args) != 2 {
			err = usageError{"fab id braucht genau einen Titel"}
			break
		}
		var id string
		id, err = NewID(args[1])
		if err == nil {
			fmt.Fprintln(stdout, id)
		}
	case "select":
		err = cmdSelect(args[1:], stdout)
	case "scan":
		return cmdScan(args[1:], stdout, stderr)
	case "pr":
		err = cmdPR(args[1:], stdout)
	case "-h", "--help", "help":
		fmt.Fprint(stdout, usage)
		return 0
	default:
		err = usageError{"unbekannter Befehl: " + args[0]}
	}
	if err == nil {
		return 0
	}
	fmt.Fprintln(stderr, "fab:", err)
	var ue usageError
	if errors.As(err, &ue) {
		fmt.Fprint(stderr, usage)
	}
	if errors.Is(err, errNoLine) {
		return 1
	}
	return 2
}
