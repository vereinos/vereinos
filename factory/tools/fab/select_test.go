package main

import (
	"reflect"
	"testing"
	"testing/fstest"
)

func TestSelect(t *testing.T) {
	file := &fstest.MapFile{Data: []byte("x")}
	fsys := fstest.MapFS{
		"factory/board.json":                       file,
		"factory/jobs/analyse.md":                  file,
		"factory/jobs/notes.txt":                   file,
		"factory/jobs/a-0001/spec.md":              file,
		"factory/jobs/a-0001/build.md":             file,
		"factory/jobs/a-0001/decision.md":          file,
		"factory/jobs/a-0001/review-code-1.md":     file,
		"factory/jobs/a-0001/review-code-2.md":     file,
		"factory/jobs/a-0001/review-code-10.md":    file,
		"factory/jobs/a-0001/review-ui-1.md":       file,
		"factory/jobs/a-0001/review-ux-3.md":       file,
		"factory/jobs/a-0001/review-ux-2.md":       file,
		"factory/jobs/a-0001/konzept.md":           file,
		"factory/jobs/a-0001/screen.png":           file,
		"factory/jobs/a-0001/data.csv":             file,
		"factory/jobs/a-0001/diff.diff":            file,
		"factory/jobs/a-0001/shots/report.md":      file,
		"factory/jobs/b-0002/spec.md":              file,
		"factory/jobs/b-0002/review-security-1.md": file,
	}
	jobA := []string{
		"factory/jobs/a-0001/build.md",
		"factory/jobs/a-0001/decision.md",
		"factory/jobs/a-0001/konzept.md",
		"factory/jobs/a-0001/review-code-10.md",
		"factory/jobs/a-0001/review-ui-1.md",
		"factory/jobs/a-0001/review-ux-3.md",
		"factory/jobs/a-0001/spec.md",
	}
	tests := []struct {
		name string
		all  bool
		ids  []string
		want []string
		err  bool
	}{
		{"one job: latest round per lens, only .md", false, []string{"a-0001"}, append([]string{"factory/board.json"}, jobA...), false},
		{"all jobs and jobs/*.md", true, nil, append(append([]string{"factory/board.json"}, jobA...),
			"factory/jobs/analyse.md", "factory/jobs/b-0002/review-security-1.md", "factory/jobs/b-0002/spec.md"), false},
		{"no job: board only", false, nil, []string{"factory/board.json"}, false},
		{"unknown job", false, []string{"c-0003"}, nil, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Select(fsys, tt.all, tt.ids)
			if (err != nil) != tt.err {
				t.Fatalf("err = %v", err)
			}
			if !tt.err && !reflect.DeepEqual(got, tt.want) {
				t.Errorf("got  %q\nwant %q", got, tt.want)
			}
		})
	}
}

func TestReviewName(t *testing.T) {
	tests := []struct {
		name, lens, round string
	}{
		{"review-code-2.md", "code", "2"},
		{"review-security-12.md", "security", "12"},
		{"review-code.md", "", ""},
		{"review-code-2.md.bak", "", ""},
	}
	for _, tt := range tests {
		m := reviewName.FindStringSubmatch(tt.name)
		var lens, round string
		if m != nil {
			lens, round = m[1], m[2]
		}
		if lens != tt.lens || round != tt.round {
			t.Errorf("%s: %q %q", tt.name, lens, round)
		}
	}
}
