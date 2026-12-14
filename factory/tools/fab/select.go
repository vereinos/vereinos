package main

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

var reviewName = regexp.MustCompile(`^review-([a-z0-9-]+)-([0-9]+)\.md$`)

// Select is the one place for the archive rule. It returns the files of
// fsys (rooted at the repository) that go into Git: factory/board.json,
// every *.md directly in factory/jobs/ (all=true) and, for each job, its
// *.md files except older review rounds – of review-<lens>-<n>.md only the
// highest n per lens stays. No other file types. ids limits the jobs;
// with all=true every job is taken. Paths use "/" and are sorted.
func Select(fsys fs.FS, all bool, ids []string) ([]string, error) {
	out := []string{boardPath}
	if !all && len(ids) == 0 {
		return out, nil
	}
	entries, err := fs.ReadDir(fsys, jobsDir)
	if errors.Is(err, fs.ErrNotExist) {
		return out, nil
	}
	if err != nil {
		return nil, err
	}
	want := map[string]bool{}
	for _, id := range ids {
		want[id] = true
	}
	for _, e := range entries {
		name := e.Name()
		switch {
		case e.IsDir() && (all || want[name]):
			files, err := selectJob(fsys, path.Join(jobsDir, name))
			if err != nil {
				return nil, err
			}
			out = append(out, files...)
			delete(want, name)
		case all && !e.IsDir() && strings.HasSuffix(name, ".md"):
			out = append(out, path.Join(jobsDir, name))
		}
	}
	for id := range want {
		return nil, fmt.Errorf("kein Ordner %s/%s", jobsDir, id)
	}
	sort.Strings(out[1:])
	return out, nil
}

func selectJob(fsys fs.FS, dir string) ([]string, error) {
	entries, err := fs.ReadDir(fsys, dir)
	if err != nil {
		return nil, err
	}
	latest := map[string]int{}
	for _, e := range entries {
		if m := reviewName.FindStringSubmatch(e.Name()); m != nil && !e.IsDir() {
			n, _ := strconv.Atoi(m[2])
			if n > latest[m[1]] {
				latest[m[1]] = n
			}
		}
	}
	var out []string
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || !strings.HasSuffix(name, ".md") {
			continue
		}
		if m := reviewName.FindStringSubmatch(name); m != nil {
			if n, _ := strconv.Atoi(m[2]); n != latest[m[1]] {
				continue
			}
		}
		out = append(out, path.Join(dir, name))
	}
	return out, nil
}

func cmdSelect(args []string, stdout io.Writer) error {
	all := len(args) == 1 && args[0] == "--all"
	if !all && (len(args) == 0 || strings.HasPrefix(args[0], "-")) {
		return usageError{"select braucht --all oder job-ids"}
	}
	ids := args
	if all {
		ids = nil
	}
	files, err := Select(os.DirFS("."), all, ids)
	if err != nil {
		return err
	}
	for _, f := range files {
		fmt.Fprintln(stdout, f)
	}
	return nil
}
