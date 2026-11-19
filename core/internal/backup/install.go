package backup

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"time"
)

// MaxRecipientRequest is the largest request InstallRecipient reads.
const MaxRecipientRequest = 8 << 10

// InstallRecipient is the root part of setting up the backup key in the
// web UI (docs/backup.md): it takes the public key the core wrote to the
// file request and creates the recipients file with it, as Keygen would.
// The request must be a regular file, no symlink, of at most
// MaxRecipientRequest bytes, owned by uid owner (the service user of the
// core), in a directory of the same owner, and hold exactly one public key
// (ParseRecipient). An existing recipients file is never changed
// (ErrRecipientsExist). The request is removed in any case once the
// directory opened is the one checked, so the path unit does not start
// again. Every
// refusal wraps ErrUsage. It returns the kind of the key.
func InstallRecipient(request, recipients string, owner int, now time.Time) (kind string, err error) {
	dir, name := filepath.Split(filepath.Clean(request))
	if name == "" || name == "." || name == ".." {
		return "", usagef("--request %s names no file", request)
	}
	dir = filepath.Clean(dir)
	checked, err := checkRequestDir(dir, owner)
	if err != nil {
		return "", err
	}
	// os.Root never leaves dir, whatever the core puts in it: the file is
	// read and removed only there.
	root, err := openRequestDir(dir)
	if err != nil {
		return "", usagef("open the request directory: %v", err)
	}
	defer root.Close()
	// The directory opened may differ from the one checked if it was
	// replaced meanwhile; then nothing in it is touched, not even removed.
	di, err := root.Stat(".")
	if err != nil || !di.IsDir() || !ownedBy(di, owner) || !os.SameFile(checked, di) {
		return "", usagef("the request directory %s changed while it was read", dir)
	}
	defer func() {
		if rerr := root.Remove(name); rerr != nil && !errors.Is(rerr, fs.ErrNotExist) {
			err = errors.Join(err, fmt.Errorf("backup: remove the request: %w", rerr))
		}
	}()
	data, err := readRequest(root, name, owner)
	if err != nil {
		return "", err
	}
	recipient, kind, err := ParseRecipient(string(data))
	if err != nil {
		return "", err
	}
	if err := writeRecipients(recipients, RecipientsFile(recipient, now)); err != nil {
		return "", err
	}
	return kind, nil
}

// openRequestDir opens the checked request directory; tests replace it to
// swap the directory between the check and the opening.
var openRequestDir = os.OpenRoot

// checkRequestDir requires that dir is a directory, no symlink, of owner,
// and returns what it found.
func checkRequestDir(dir string, owner int) (fs.FileInfo, error) {
	info, err := os.Lstat(dir)
	if err != nil {
		return nil, usagef("request directory: %v", err)
	}
	if info.Mode()&fs.ModeSymlink != 0 || !info.IsDir() {
		return nil, usagef("request directory %s must be a directory, not a symlink or file", dir)
	}
	if !ownedBy(info, owner) {
		return nil, usagef("request directory %s does not belong to the service user of the core", dir)
	}
	return info, nil
}

// readRequest reads the request name in root after checking it with Lstat
// and again on the open file.
func readRequest(root *os.Root, name string, owner int) ([]byte, error) {
	info, err := root.Lstat(name)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, usagef("there is no request")
	}
	if err != nil {
		return nil, usagef("request: %v", err)
	}
	if err := checkRequest(info, owner); err != nil {
		return nil, err
	}
	f, err := root.Open(name)
	if err != nil {
		return nil, usagef("request: %v", err)
	}
	defer f.Close()
	opened, err := f.Stat()
	if err != nil || !os.SameFile(info, opened) {
		return nil, usagef("the request changed while it was read")
	}
	data, err := io.ReadAll(io.LimitReader(f, MaxRecipientRequest+1))
	if err != nil {
		return nil, usagef("request: %v", err)
	}
	if len(data) > MaxRecipientRequest {
		return nil, usagef("the request is larger than %d bytes", MaxRecipientRequest)
	}
	return data, nil
}

func checkRequest(info fs.FileInfo, owner int) error {
	switch {
	case info.Mode()&fs.ModeSymlink != 0:
		return usagef("the request is a symlink")
	case !info.Mode().IsRegular():
		return usagef("the request is no regular file")
	case !ownedBy(info, owner):
		return usagef("the request does not belong to the service user of the core")
	case info.Size() > MaxRecipientRequest:
		return usagef("the request is larger than %d bytes", MaxRecipientRequest)
	}
	return nil
}

// ownedBy reports whether info belongs to uid; true where files have no
// owner (Windows).
func ownedBy(info fs.FileInfo, uid int) bool {
	got, ok := fileUID(info)
	return !ok || got == uid
}
