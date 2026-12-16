package offsite

import (
	"bytes"
	"cmp"
	"context"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/vereinos/vereinos/core/internal/backup"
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
	// Deleted is the number of backups the rotation removed on the target,
	// leftover checksum files without their backup included.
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

// FutureSlack is how far a backup may be dated ahead of now. Later ones
// are neither uploaded nor counted among the newest by the rotation, so
// names dated far ahead cannot push the real backups out.
const FutureSlack = 24 * time.Hour

// keep returns the backup names out of names (each a backup name) that
// stay after the rotation: per kind the backup.KeepNewest newest, and all
// not older than keepDays before now. backup.Rotate does the same locally.
// Names dated more than FutureSlack ahead stay but do not count.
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
	future := now.Add(FutureSlack)
	out := map[string]bool{}
	for _, items := range byKind {
		slices.SortFunc(items, func(a, b item) int { return cmp.Or(b.at.Compare(a.at), cmp.Compare(b.name, a.name)) })
		newest := 0
		for _, it := range items {
			if it.at.After(future) {
				out[it.name] = true
				continue
			}
			if newest < backup.KeepNewest || !it.at.Before(cutoff) {
				out[it.name] = true
			}
			newest++
		}
	}
	return out
}

// Push copies the complete backups in dirs to the target of c, oldest
// first: each that is missing there goes up as <name>.vos-upload, its
// size is checked and it is moved to its name; its checksum file follows
// the same way. A name that exists on the target is never replaced: if
// one has another size there, or a backup is there complete but its
// checksum file has another content, nothing is uploaded and Push fails
// with CodeRemoteConflict. Leftover *.vos-upload of an earlier run go first.
// Only after every upload succeeded, the rotation removes the backups on
// the target older than keepDays (the 3 newest of each kind stay; other
// files are never touched) and checksum files whose backup is gone.
// Backups the rotation would remove at once, and backups dated more than
// FutureSlack ahead, are not uploaded.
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

	// What to send, decided before anything goes up: a conflict anywhere
	// ends the run without a single upload.
	type job struct {
		l                         local
		size, sumSize             int64
		sendArchive, sendChecksum bool
	}
	var jobs []job
	future := now.Add(FutureSlack)
	for _, l := range locals {
		if !kept[l.name] {
			continue
		}
		if l.at.After(future) {
			log.WarnContext(ctx, "offsite: skipped a backup dated in the future", "kind", l.kind)
			continue
		}
		archive := filepath.Join(l.dir, l.name)
		size, sumSize, err := sizes(archive, archive+backup.SumSuffix)
		if err != nil {
			return res, err
		}
		got, archiveThere := remote[l.name]
		gotSum, sumThere := remote[l.name+backup.SumSuffix]
		if (archiveThere && got != size) || (sumThere && gotSum != sumSize) {
			return res, &Error{Op: "compare", Code: CodeRemoteConflict}
		}
		if archiveThere && sumThere {
			if err := sameChecksum(ctx, c, archive+backup.SumSuffix, l.name+backup.SumSuffix); err != nil {
				return res, err
			}
		}
		if !archiveThere || !sumThere {
			jobs = append(jobs, job{l, size, sumSize, !archiveThere, !sumThere})
		}
	}

	for _, j := range jobs {
		archive := filepath.Join(j.l.dir, j.l.name)
		start := time.Now()
		var sent int64
		if j.sendArchive {
			if err := upload(ctx, c, archive, j.l.name); err != nil {
				return res, err
			}
			sent += j.size
			remote[j.l.name] = j.size
		}
		// After the archive, so a checksum file on the target always means
		// a complete archive beside it.
		if j.sendChecksum {
			if err := upload(ctx, c, archive+backup.SumSuffix, j.l.name+backup.SumSuffix); err != nil {
				return res, err
			}
			sent += j.sumSize
			remote[j.l.name+backup.SumSuffix] = j.sumSize
		}
		res.Uploaded++
		res.Bytes += sent
		log.InfoContext(ctx, "offsite: uploaded a backup", "kind", j.l.kind, "bytes", sent, "duration", time.Since(start).Round(time.Millisecond).String())
	}

	// Rotation: only backups and checksum files of backups; a checksum
	// file whose backup is gone goes as well.
	var names []string
	for n := range remote {
		if _, _, ok := backup.ParseFileName(n); ok && !kept[n] {
			names = append(names, n)
		}
		if base, ok := strings.CutSuffix(n, backup.SumSuffix); ok {
			_, archiveThere := remote[base]
			if _, _, isBackup := backup.ParseFileName(base); isBackup && !archiveThere && !kept[base] {
				names = append(names, base)
			}
		}
	}
	slices.Sort(names)
	for _, n := range names {
		for _, f := range []string{n + backup.SumSuffix, n} {
			if _, ok := remote[f]; ok {
				if err := c.Delete(ctx, f); err != nil {
					return res, err
				}
			}
		}
		res.Deleted++
	}
	if res.Deleted > 0 {
		log.InfoContext(ctx, "offsite: rotation removed backups", "count", res.Deleted)
	}
	return res, nil
}

// maxChecksumFile bounds what sameChecksum reads of a checksum file on
// either side; one line of sha256sum is about 100 bytes.
const maxChecksumFile = 1 << 10

// sameChecksum compares the local checksum file at p with name on the
// target, which has the same size: another content is CodeRemoteConflict.
// It cannot tell an archive changed on the target beside an unchanged
// checksum file; that needs the archive read back.
func sameChecksum(ctx context.Context, c *Client, p, name string) error {
	local, err := readSmallFile(p, maxChecksumFile)
	if err != nil {
		return err
	}
	remote, err := c.Get(ctx, name, maxChecksumFile)
	if err != nil {
		return err
	}
	if !bytes.Equal(local, remote) {
		return &Error{Op: "compare", Code: CodeRemoteConflict}
	}
	return nil
}

// readSmallFile reads the regular file at p, at most max bytes; a larger
// one is CodeRemoteConflict, since it cannot be compared.
func readSmallFile(p string, max int64) ([]byte, error) {
	f, err := os.Open(p)
	if err != nil {
		return nil, &Error{Op: "read backup", Code: CodeLocalRead, err: err}
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() {
		return nil, &Error{Op: "read backup", Code: CodeLocalRead, err: cmp.Or(err, fs.ErrInvalid)}
	}
	data, err := io.ReadAll(io.LimitReader(f, max+1))
	if err != nil {
		return nil, &Error{Op: "read backup", Code: CodeLocalRead, err: err}
	}
	if int64(len(data)) > max {
		return nil, &Error{Op: "compare", Code: CodeRemoteConflict}
	}
	return data, nil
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
