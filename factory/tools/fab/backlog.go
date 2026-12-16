package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
)

const reviewHeading = "## Nachträglich prüfen"

// errNoLine means no backlog line belongs to the job; callers decide
// whether that matters.
var errNoLine = errors.New("keine passende Zeile im Backlog")

// BacklogStart marks the first open line "- [ ] …" containing match as
// "- [~] … (job <id>)" and returns the new line.
func BacklogStart(text, id, match string) (string, string, error) {
	if match == "" {
		return "", "", usageError{"backlog start braucht einen Suchtext"}
	}
	lines := strings.Split(text, "\n")
	for i, l := range lines {
		if rest, ok := strings.CutPrefix(l, "- [ ] "); ok && strings.Contains(l, match) {
			lines[i] = "- [~] " + rest + " (job " + id + ")"
			return strings.Join(lines, "\n"), lines[i], nil
		}
	}
	return "", "", fmt.Errorf("%w: offene Zeile mit %q", errNoLine, match)
}

// BacklogReset undoes BacklogStart: "- [~] … (job <id>)" becomes "- [ ] …"
// again. new-job uses it when it stops half way.
func BacklogReset(text, id string) string {
	tag := " (job " + id + ")"
	lines := strings.Split(text, "\n")
	for i, l := range lines {
		if rest, ok := strings.CutPrefix(l, "- [~] "); ok && strings.HasSuffix(rest, tag) {
			lines[i] = "- [ ] " + strings.TrimSuffix(rest, tag)
		}
	}
	return strings.Join(lines, "\n")
}

// BacklogDone ticks every "- [~]" line tagged "(job <id>)": the tag, not
// the title, finds the line, so a title edited in the meantime does not
// matter. With review set, a line "- [ ] <title> – <commit> – <review>" is
// put under the heading "## Nachträglich prüfen", above its first entry,
// unless it stands there already.
// found reports whether a job line was ticked.
func BacklogDone(text, id, title, commit, review string) (out string, found bool, err error) {
	tag := "(job " + id + ")"
	lines := strings.Split(text, "\n")
	for i, l := range lines {
		if rest, ok := strings.CutPrefix(l, "- [~] "); ok && strings.Contains(l, tag) {
			lines[i] = "- [x] " + rest
			found = true
		}
	}
	if review != "" {
		if title == "" || commit == "" {
			return "", found, errors.New("für die Nachprüfzeile fehlen Titel oder Merge-Commit")
		}
		entry := title + " – " + commit + " – " + review
		for i, l := range lines {
			mark, rest := l[:min(len(l), 6)], l[min(len(l), 6):]
			if (mark == "- [ ] " || mark == "- [x] ") && strings.HasPrefix(rest, title+" – ") && strings.HasSuffix(rest, " – "+review) {
				// A repeated merge-job run keeps one line; a later run (main
				// merged in again) names its newer commit.
				lines[i] = mark + entry
				return strings.Join(lines, "\n"), found, nil
			}
		}
		entry = "- [ ] " + entry
		h := -1
		for i, l := range lines {
			if strings.TrimSpace(l) == reviewHeading {
				h = i
				break
			}
		}
		if h < 0 {
			return "", found, fmt.Errorf("Überschrift %q fehlt im Backlog", reviewHeading)
		}
		// Before the first entry of the section; without entries after
		// its last line of text.
		at, insert := h+1, []string{"", entry}
		for j := h + 1; j < len(lines); j++ {
			l := lines[j]
			if strings.HasPrefix(l, "- [") {
				at, insert = j, []string{entry}
				break
			}
			if strings.HasPrefix(l, "#") {
				break
			}
			if strings.TrimSpace(l) != "" {
				at = j + 1
			}
		}
		lines = append(lines[:at], append(insert, lines[at:]...)...)
	}
	return strings.Join(lines, "\n"), found, nil
}

func cmdBacklog(args []string, stdout, stderr io.Writer) error {
	if len(args) < 2 {
		return usageError{"backlog braucht start, done oder reset und eine id"}
	}
	unlock, err := lock()
	if err != nil {
		return err
	}
	defer unlock()
	data, err := os.ReadFile(backlogPath)
	if err != nil {
		return err
	}
	id := args[1]
	switch args[0] {
	case "start":
		if len(args) != 3 {
			return usageError{"backlog start braucht id und Suchtext"}
		}
		out, line, err := BacklogStart(string(data), id, args[2])
		if err != nil {
			return err
		}
		if err := writeAtomic(backlogPath, []byte(out)); err != nil {
			return err
		}
		fmt.Fprintln(stdout, line)
		return nil
	case "reset":
		if len(args) != 2 {
			return usageError{"backlog reset braucht die id"}
		}
		return writeAtomic(backlogPath, []byte(BacklogReset(string(data), id)))
	case "done":
		review, commit, err := doneOptions(args[2:])
		if err != nil {
			return err
		}
		var title string
		if review != "" {
			b, err := LoadBoard(boardPath)
			if err != nil {
				return err
			}
			j := b.Job(id)
			if j == nil {
				return fmt.Errorf("job %s steht nicht auf dem Board", id)
			}
			title = j.str("title")
			if commit == "" {
				commit = j.str("merge_commit")
			}
		}
		out, found, err := BacklogDone(string(data), id, title, commit, review)
		if err != nil {
			return err
		}
		if !found {
			fmt.Fprintf(stderr, "fab: Hinweis: keine Zeile „(job %s)“ im Backlog, nichts abgehakt\n", id)
		}
		return writeAtomic(backlogPath, []byte(out))
	}
	return usageError{"unbekannter backlog-Befehl: " + args[0]}
}

// doneOptions parses [--review "<Kategorien>"] [--commit <sha>] of
// backlog done. merge-job passes --commit: the review line names the head
// of the job branch, which exists before the pull request is merged.
func doneOptions(args []string) (review, commit string, err error) {
	bad := usageError{"backlog done braucht id und optional --review \"<Kategorien>\" und --commit <Commit>"}
	for len(args) > 0 {
		if len(args) < 2 || args[1] == "" {
			return "", "", bad
		}
		switch args[0] {
		case "--review":
			review = args[1]
		case "--commit":
			commit = args[1]
		default:
			return "", "", bad
		}
		args = args[2:]
	}
	return review, commit, nil
}
