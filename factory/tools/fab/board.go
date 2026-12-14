package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// object is a JSON object that keeps its key order and every field it
// does not know, so a rewrite of board.json changes only what it must.
type object []field

type field struct {
	Key   string
	Value json.RawMessage
}

func (o *object) UnmarshalJSON(data []byte) error {
	dec := json.NewDecoder(bytes.NewReader(data))
	tok, err := dec.Token()
	if err != nil {
		return err
	}
	if d, ok := tok.(json.Delim); !ok || d != '{' {
		return errors.New("JSON-Objekt erwartet")
	}
	*o = (*o)[:0]
	for dec.More() {
		tok, err := dec.Token()
		if err != nil {
			return err
		}
		key, _ := tok.(string)
		var v json.RawMessage
		if err := dec.Decode(&v); err != nil {
			return err
		}
		*o = append(*o, field{key, v})
	}
	_, err = dec.Token()
	return err
}

func (o object) MarshalJSON() ([]byte, error) {
	var b bytes.Buffer
	b.WriteByte('{')
	for i, f := range o {
		if i > 0 {
			b.WriteByte(',')
		}
		k, err := marshal(f.Key)
		if err != nil {
			return nil, err
		}
		b.Write(k)
		b.WriteByte(':')
		b.Write(f.Value)
	}
	b.WriteByte('}')
	return b.Bytes(), nil
}

func (o object) get(key string) (json.RawMessage, bool) {
	for _, f := range o {
		if f.Key == key {
			return f.Value, true
		}
	}
	return nil, false
}

func (o *object) set(key string, v any) error {
	raw, err := marshal(v)
	if err != nil {
		return err
	}
	for i, f := range *o {
		if f.Key == key {
			(*o)[i].Value = raw
			return nil
		}
	}
	*o = append(*o, field{key, raw})
	return nil
}

func (o object) str(key string) string {
	raw, _ := o.get(key)
	var s string
	_ = json.Unmarshal(raw, &s)
	return s
}

// marshal encodes like Python's json.dump(ensure_ascii=False): umlauts and
// <, >, & stay readable.
func marshal(v any) ([]byte, error) {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	return bytes.TrimRight(b.Bytes(), "\n"), nil
}

var (
	statuses  = []string{"spec", "build", "review", "approve", "needs-human", "merged"}
	verdicts  = []string{"ok", "changes", "skip", "null"}
	decisions = []string{"merge", "human", "null"}
)

func oneOf(v string, allowed []string) bool {
	for _, a := range allowed {
		if v == a {
			return true
		}
	}
	return false
}

// Board is factory/board.json.
type Board struct {
	path string
	top  object
	jobs []object
}

// LoadBoard reads the board; a missing file is an empty board.
func LoadBoard(path string) (*Board, error) {
	b := &Board{path: path}
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		b.top = object{{"jobs", json.RawMessage("[]")}}
		return b, nil
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(data, &b.top); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	raw, ok := b.top.get("jobs")
	if !ok {
		b.top = append(b.top, field{"jobs", json.RawMessage("[]")})
		return b, nil
	}
	if err := json.Unmarshal(raw, &b.jobs); err != nil {
		return nil, fmt.Errorf("%s: jobs: %w", path, err)
	}
	return b, nil
}

// Save writes the board atomically with two spaces of indentation and a
// final newline.
func (b *Board) Save() error {
	jobs := b.jobs
	if jobs == nil {
		jobs = []object{}
	}
	if err := b.top.set("jobs", jobs); err != nil {
		return err
	}
	raw, err := marshal(b.top)
	if err != nil {
		return err
	}
	var out bytes.Buffer
	if err := json.Indent(&out, raw, "", "  "); err != nil {
		return err
	}
	out.WriteByte('\n')
	return writeAtomic(b.path, out.Bytes())
}

// Job returns the job with this id or nil.
func (b *Board) Job(id string) *object {
	for i := range b.jobs {
		if b.jobs[i].str("id") == id {
			return &b.jobs[i]
		}
	}
	return nil
}

func now() string { return time.Now().Format(time.RFC3339) }

// Add appends a new job in status spec, round 1.
func (b *Board) Add(id, title string, kv []string) error {
	if id == "" || title == "" {
		return usageError{"board add braucht id und Titel"}
	}
	if b.Job(id) != nil {
		return fmt.Errorf("job %s steht schon auf dem Board", id)
	}
	var backlog, migration any
	for _, a := range kv {
		k, v, ok := strings.Cut(a, "=")
		switch {
		case ok && k == "backlog" && v != "":
			backlog = v
		case ok && k == "migration" && v != "":
			migration = v
		case ok && (k == "backlog" || k == "migration"):
		default:
			return usageError{"unbekannte Angabe für board add: " + a}
		}
	}
	t := now()
	j := object{}
	for _, f := range []struct {
		k string
		v any
	}{
		{"id", id}, {"title", title}, {"status", "spec"}, {"round", 1},
		{"branch", "factory/" + id}, {"worktree", ".worktrees/" + id},
		{"reviews", map[string]any{"security": nil, "ux": nil, "ui": nil, "code": nil}},
		{"decision", nil}, {"note", ""}, {"backlog", backlog},
		{"created", t}, {"updated", t}, {"merge_commit", nil}, {"migration", migration},
	} {
		if err := j.set(f.k, f.v); err != nil {
			return err
		}
	}
	b.jobs = append(b.jobs, j)
	return nil
}

// Set changes the status and the given fields of a job.
func (b *Board) Set(id, status string, kv []string) error {
	j := b.Job(id)
	if j == nil {
		return fmt.Errorf("job %s steht nicht auf dem Board", id)
	}
	if !oneOf(status, statuses) {
		return usageError{fmt.Sprintf("ungültiger Status %q (erlaubt: %s)", status, strings.Join(statuses, ", "))}
	}
	// Validate everything first, so a wrong argument changes nothing.
	type change struct {
		key string
		v   any
	}
	var changes []change
	for _, a := range kv {
		k, v, ok := strings.Cut(a, "=")
		if !ok {
			return usageError{"Angabe ohne =: " + a}
		}
		switch {
		case k == "round":
			n, err := strconv.Atoi(v)
			if err != nil || n < 1 {
				return usageError{"round braucht eine Zahl ab 1: " + v}
			}
			changes = append(changes, change{k, n})
		case strings.HasPrefix(k, "reviews."):
			lens := strings.TrimPrefix(k, "reviews.")
			if lens == "" || !oneOf(v, verdicts) {
				return usageError{fmt.Sprintf("ungültiges Review %q (erlaubt: %s)", a, strings.Join(verdicts, ", "))}
			}
			changes = append(changes, change{k, nullable(v)})
		case k == "decision":
			if !oneOf(v, decisions) {
				return usageError{fmt.Sprintf("ungültige Entscheidung %q (erlaubt: %s)", v, strings.Join(decisions, ", "))}
			}
			changes = append(changes, change{k, nullable(v)})
		case k == "note":
			changes = append(changes, change{k, v})
		case k == "merge_commit", k == "migration", k == "backlog":
			changes = append(changes, change{k, nullable(v)})
		default:
			return usageError{"unbekanntes Feld: " + k}
		}
	}
	if err := j.set("status", status); err != nil {
		return err
	}
	for _, c := range changes {
		if lens, ok := strings.CutPrefix(c.key, "reviews."); ok {
			var reviews object
			if raw, ok := j.get("reviews"); ok && string(raw) != "null" {
				if err := json.Unmarshal(raw, &reviews); err != nil {
					return fmt.Errorf("reviews von %s: %w", id, err)
				}
			}
			if err := reviews.set(lens, c.v); err != nil {
				return err
			}
			if err := j.set("reviews", reviews); err != nil {
				return err
			}
			continue
		}
		if err := j.set(c.key, c.v); err != nil {
			return err
		}
	}
	return j.set("updated", now())
}

func nullable(v string) any {
	if v == "null" || v == "" {
		return nil
	}
	return v
}

// writeAtomic replaces path by a complete new file: a temporary file in
// the same directory, then rename. Readers (the dashboard) never see half
// a file. The mode of an existing file is kept.
func writeAtomic(path string, data []byte) error {
	mode := fs.FileMode(0o644)
	if fi, err := os.Stat(path); err == nil {
		mode = fi.Mode().Perm()
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, "."+filepath.Base(path)+".*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Chmod(tmp.Name(), mode); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}

func cmdBoard(args []string, stdout io.Writer) error {
	if len(args) < 2 {
		return usageError{"board braucht add, set oder get und eine id"}
	}
	if args[0] == "add" || args[0] == "set" {
		unlock, err := lock()
		if err != nil {
			return err
		}
		defer unlock()
	}
	b, err := LoadBoard(boardPath)
	if err != nil {
		return err
	}
	switch args[0] {
	case "add":
		if len(args) < 3 {
			return usageError{"board add braucht id und Titel"}
		}
		err = b.Add(args[1], args[2], args[3:])
	case "set":
		if len(args) < 3 {
			return usageError{"board set braucht id und Status"}
		}
		err = b.Set(args[1], args[2], args[3:])
	case "get":
		if len(args) != 3 {
			return usageError{"board get braucht id und Feld"}
		}
		j := b.Job(args[1])
		if j == nil {
			return fmt.Errorf("job %s steht nicht auf dem Board", args[1])
		}
		raw, ok := j.get(args[2])
		if !ok || string(raw) == "null" {
			return nil
		}
		var s string
		if json.Unmarshal(raw, &s) == nil {
			fmt.Fprintln(stdout, s)
		} else {
			fmt.Fprintln(stdout, string(raw))
		}
		return nil
	default:
		return usageError{"unbekannter board-Befehl: " + args[0]}
	}
	if err != nil {
		return err
	}
	return b.Save()
}
