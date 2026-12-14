package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestBoardAddSet(t *testing.T) {
	path := filepath.Join(t.TempDir(), "board.json")
	b, err := LoadBoard(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := b.Add("demo-1a2b", "Demo für Ärger & <Tags>", []string{"backlog=- [~] Demo (job demo-1a2b)", "migration="}); err != nil {
		t.Fatal(err)
	}
	if err := b.Save(); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(path)
	s := string(data)
	if !strings.HasPrefix(s, "{\n  \"jobs\": [\n    {\n      \"id\": \"demo-1a2b\",") || !strings.HasSuffix(s, "}\n") {
		t.Errorf("format: %s", s)
	}
	if !strings.Contains(s, "Demo für Ärger & <Tags>") {
		t.Errorf("umlauts or <, & escaped: %s", s)
	}

	tests := []struct {
		name   string
		status string
		kv     []string
		ok     bool
		check  func(j map[string]any) bool
	}{
		{"status and round", "build", []string{"round=2"}, true, func(j map[string]any) bool { return j["status"] == "build" && j["round"] == 2.0 }},
		{"review verdict", "review", []string{"reviews.code=changes", "reviews.ux=skip"}, true, func(j map[string]any) bool {
			r := j["reviews"].(map[string]any)
			return r["code"] == "changes" && r["ux"] == "skip" && r["security"] == nil
		}},
		{"review back to null", "review", []string{"reviews.code=null"}, true, func(j map[string]any) bool { return j["reviews"].(map[string]any)["code"] == nil }},
		{"note and decision", "needs-human", []string{"note=main nicht sauber", "decision=human"}, true, func(j map[string]any) bool {
			return j["note"] == "main nicht sauber" && j["decision"] == "human"
		}},
		{"merged with commit", "merged", []string{"merge_commit=abc1234", "decision=merge"}, true, func(j map[string]any) bool {
			return j["merge_commit"] == "abc1234" && j["decision"] == "merge"
		}},
		{"invalid status", "done", nil, false, nil},
		{"invalid verdict", "review", []string{"reviews.code=great"}, false, nil},
		{"invalid decision", "approve", []string{"decision=maybe"}, false, nil},
		{"invalid round", "build", []string{"round=zwei"}, false, nil},
		{"unknown field", "build", []string{"colour=red"}, false, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			before, _ := os.ReadFile(path)
			b, err := LoadBoard(path)
			if err != nil {
				t.Fatal(err)
			}
			err = b.Set("demo-1a2b", tt.status, tt.kv)
			if (err == nil) != tt.ok {
				t.Fatalf("err = %v, want ok %v", err, tt.ok)
			}
			if !tt.ok {
				after, _ := os.ReadFile(path)
				if string(after) != string(before) {
					t.Error("a refused change altered the file")
				}
				return
			}
			if err := b.Save(); err != nil {
				t.Fatal(err)
			}
			var got struct{ Jobs []map[string]any }
			data, _ := os.ReadFile(path)
			if err := json.Unmarshal(data, &got); err != nil {
				t.Fatal(err)
			}
			if !tt.check(got.Jobs[0]) {
				t.Errorf("job = %v", got.Jobs[0])
			}
		})
	}
	if err := b.Set("other-0000", "build", nil); err == nil {
		t.Error("unknown job accepted")
	}
	if err := b.Add("demo-1a2b", "again", nil); err == nil {
		t.Error("duplicate id accepted")
	}
}

func TestBoardKeepsUnknownFields(t *testing.T) {
	path := filepath.Join(t.TempDir(), "board.json")
	in := `{"version": 3, "jobs": [{"id": "a-0001", "status": "spec", "custom": {"x": [1, 2]}, "reviews": {"code": "ok"}}]}`
	if err := os.WriteFile(path, []byte(in), 0o600); err != nil {
		t.Fatal(err)
	}
	b, err := LoadBoard(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := b.Set("a-0001", "build", nil); err != nil {
		t.Fatal(err)
	}
	if err := b.Save(); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(path)
	s := string(data)
	for _, want := range []string{`"version": 3`, `"custom": {`, `"code": "ok"`, `"status": "build"`, `"updated": "`} {
		if !strings.Contains(s, want) {
			t.Errorf("missing %s in %s", want, s)
		}
	}
	if strings.Index(s, `"version"`) > strings.Index(s, `"jobs"`) {
		t.Error("key order changed")
	}
	if fi, _ := os.Stat(path); fi.Mode().Perm() != 0o600 {
		t.Errorf("mode = %v, want 0600 kept", fi.Mode().Perm())
	}
}

func TestBoardMissingFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "factory", "board.json")
	b, err := LoadBoard(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := b.Save(); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(path)
	if string(data) != "{\n  \"jobs\": []\n}\n" {
		t.Errorf("got %q", data)
	}
}

// TestWriteAtomic: the file is replaced by rename (a new inode), not
// rewritten in place, and no temporary file is left.
func TestWriteAtomic(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "board.json")
	if err := os.WriteFile(path, []byte("old"), 0o644); err != nil {
		t.Fatal(err)
	}
	before, _ := os.Stat(path)
	if err := writeAtomic(path, []byte("new")); err != nil {
		t.Fatal(err)
	}
	after, _ := os.Stat(path)
	if os.SameFile(before, after) {
		t.Error("file rewritten in place, want rename")
	}
	if data, _ := os.ReadFile(path); string(data) != "new" {
		t.Errorf("content %q", data)
	}
	entries, _ := os.ReadDir(dir)
	if len(entries) != 1 {
		t.Errorf("left over: %v", entries)
	}
	// A failing write leaves the old file alone.
	if err := writeAtomic(filepath.Join(path, "x"), []byte("y")); err == nil {
		t.Error("write below a file succeeded")
	}
	if data, _ := os.ReadFile(path); string(data) != "new" {
		t.Errorf("content %q after failed write", data)
	}
}
