package offsite

import (
	"cmp"
	"context"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"codeberg.org/oerm/vereinos/core/internal/backup"
)

// UploadSuffix marks a file on the target that is still being uploaded.
// Not ".part": Nextcloud refuses or locks such names.
const UploadSuffix = ".vos-upload"

// Result counts what a push did.
type Result struct {
	// Uploaded is the number of backups (with their checksum file) sent.
	Uploaded int
	// Bytes is what was sent, checksum files included.
	Bytes int64
	// Deleted is the number of backups the rotation removed on the target.
	Deleted int
}

// local is a complete backup in one of the backup folders.
type local struct {
	dir, name, kind string
	at              time.Time
}

// localBackups returns the complete backups in dirs, oldest first: regular
// files whose name is a backup name (backup.ParseFileName) and whose
// checksum file lies beside them as a regular file. Symlinks, ".part"
// files and other names are never taken.
func localBackups(dirs []string) ([]local, error) {
	var out []local
	seen := map[string]bool{}
	for _, dir := range dirs {
		entries, err := os.ReadDir(dir)
		if err != nil {
			return nil, &Error{Op: "read backups", Code: CodeLocalRead, err: err}
		}
		for _, e := range entries {
			kind, at, ok := backup.ParseFileName(e.Name())
			if !ok || !e.Type().IsRegular() || seen[e.Name()] {
				continue
			}
			sum, err := os.Lstat(filepath.Join(dir, e.Name()+backup.SumSuffix))
			if err != nil || !sum.Mode().IsRegular() {
				continue
			}
			seen[e.Name()] = true
			out = append(out, local{dir: dir, name: e.Name(), kind: kind, at: at})
		}
	}
	slices.SortFunc(out, func(a, b local) int { return cmp.Or(a.at.Compare(b.at), cmp.Compare(a.name, b.name)) })
	return out, nil
}

// keep returns the backup names out of names (each a backup name) that
// stay after the rotation: per kind the backup.KeepNewest newest, and all
// not older than keepDays before now. backup.Rotate does the same locally.
func keep(names []string, now time.Time, keepDays int) map[string]bool {
	type item struct {
		name string
		at   time.Time
	}
	byKind := map[string][]item{}
	for _, n := range names {
		if kind, at, ok := backup.ParseFileName(n); ok {
			byKind[kind] = append(byKind[kind], item{n, at})
		}
	}
	cutoff := now.Add(-time.Duration(keepDays) * 24 * time.Hour)
	out := map[string]bool{}
	for _, items := range byKind {
		slices.SortFunc(items, func(a, b item) int { return cmp.Or(b.at.Compare(a.at), cmp.Compare(b.name, a.name)) })
		for i, it := range items {
			if i < backup.KeepNewest || !it.at.Before(cutoff) {
				out[it.name] = true
			}
		}
	}
	return out
}

// Push copies the complete backups in dirs to the target of c, oldest
// first: each that is missing there or has another size goes up as
// <name>.vos-upload, its size is checked and it is moved to its name; its
// checksum file follows the same way. Leftover *.vos-upload of an earlier
// run go first. Only after every upload succeeded, the rotation removes
// the backups on the target older than keepDays (the 3 newest of each
// kind stay; other files are never touched). Backups the rotation would
// remove at once are not uploaded.
func Push(ctx context.Context, c *Client, dirs []string, keepDays int, now time.Time, log *slog.Logger) (Result, error) {
	var res Result
	if err := CheckKeepDays(keepDays); err != nil {
		return res, err
	}
	locals, err := localBackups(dirs)
	if err != nil {
		return res, err
	}
	entries, err := c.List(ctx)
	if err != nil {
		return res, err
	}
	remote := map[string]int64{}
	for _, e := range entries {
		if e.Dir {
			continue
		}
		if strings.HasSuffix(e.Name, UploadSuffix) {
			if _, _, ok := backup.ParseFileName(strings.TrimSuffix(strings.TrimSuffix(e.Name, UploadSuffix), backup.SumSuffix)); ok {
				if err := c.Delete(ctx, e.Name); err != nil {
					return res, err
				}
				log.InfoContext(ctx, "offsite: removed an interrupted upload")
			}
			continue
		}
		remote[e.Name] = e.Size
	}

	var all []string
	for n := range remote {
		all = append(all, n)
	}
	for _, l := range locals {
		all = append(all, l.name)
	}
	kept := keep(all, now, keepDays)

	for _, l := range locals {
		if !kept[l.name] {
			continue
		}
		archive := filepath.Join(l.dir, l.name)
		sum := archive + backup.SumSuffix
		size, sumSize, err := sizes(archive, sum)
		if err != nil {
			return res, err
		}
		archiveThere := remote[l.name] == size && hasKey(remote, l.name)
		sumThere := remote[l.name+backup.SumSuffix] == sumSize && hasKey(remote, l.name+backup.SumSuffix)
		if archiveThere && sumThere {
			continue
		}
		start := time.Now()
		var sent int64
		if !archiveThere {
			if err := upload(ctx, c, archive, l.name); err != nil {
				return res, err
			}
			sent += size
		}
		// After the archive, so a checksum file on the target always means
		// a complete archive beside it.
		if !archiveThere || !sumThere {
			if err := upload(ctx, c, sum, l.name+backup.SumSuffix); err != nil {
				return res, err
			}
			sent += sumSize
		}
		res.Uploaded++
		res.Bytes += sent
		log.InfoContext(ctx, "offsite: uploaded a backup", "kind", l.kind, "bytes", sent, "duration", time.Since(start).Round(time.Millisecond).String())
		remote[l.name], remote[l.name+backup.SumSuffix] = size, sumSize
	}

	// Rotation: only names that are backups, with their checksum files.
	var names []string
	for n := range remote {
		if _, _, ok := backup.ParseFileName(n); ok && !kept[n] {
			names = append(names, n)
		}
	}
	slices.Sort(names)
	for _, n := range names {
		for _, f := range []string{n + backup.SumSuffix, n} {
			if hasKey(remote, f) {
				if err := c.Delete(ctx, f); err != nil {
					return res, err
				}
			}
		}
		res.Deleted++
	}
	return res, nil
}

func hasKey(m map[string]int64, k string) bool {
	_, ok := m[k]
	return ok
}

// sizes returns the sizes of the archive and its checksum file.
func sizes(archive, sum string) (int64, int64, error) {
	a, err := os.Lstat(archive)
	if err != nil || !a.Mode().IsRegular() {
		return 0, 0, &Error{Op: "read backup", Code: CodeLocalRead, err: err}
	}
	s, err := os.Lstat(sum)
	if err != nil || !s.Mode().IsRegular() {
		return 0, 0, &Error{Op: "read backup", Code: CodeLocalRead, err: err}
	}
	return a.Size(), s.Size(), nil
}

// upload sends the local file at p as name: PUT name.vos-upload, check
// its size, MOVE to name. A failed check removes the upload again.
func upload(ctx context.Context, c *Client, p, name string) error {
	before, err := os.Lstat(p)
	if err != nil || !before.Mode().IsRegular() {
		return &Error{Op: "read backup", Code: CodeLocalRead, err: err}
	}
	f, err := os.Open(p)
	if err != nil {
		return &Error{Op: "read backup", Code: CodeLocalRead, err: err}
	}
	defer f.Close()
	info, err := f.Stat()
	// The file opened must be the one checked: no symlink put in between.
	if err != nil || !os.SameFile(before, info) || !info.Mode().IsRegular() {
		return &Error{Op: "read backup", Code: CodeLocalRead, err: cmp.Or(err, fs.ErrInvalid)}
	}
	tmp := name + UploadSuffix
	if err := c.Put(ctx, tmp, f, info.Size()); err != nil {
		return err
	}
	got, ok, err := c.Stat(ctx, tmp)
	if err != nil {
		return err
	}
	if !ok || got != info.Size() {
		_ = c.Delete(ctx, tmp)
		return &Error{Op: "check upload", Code: CodeSizeMismatch, err: fmt.Errorf("size %d, want %d", got, info.Size())}
	}
	return c.Move(ctx, tmp, name)
}
