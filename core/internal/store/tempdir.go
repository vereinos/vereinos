package store

import (
	"os"
	"path/filepath"
	"sync"
)

// tempDirEnv is where SQLite looks first for the directory of its
// temporary files.
const tempDirEnv = "SQLITE_TMPDIR"

var tempDirOnce sync.Once

// setTempDir makes SQLite put its temporary files (statement journals,
// sorting, VACUUM) next to the database at path, the one directory
// vos-core can always write to. Without any writable directory (read-only
// container, no /tmp) single writes fail with "disk I/O error (6410)".
//
// They stay files on purpose: with temp_store(MEMORY) a migration that
// rebuilds a table needs twice the size of the database in memory, which
// kills the core on a small server.
//
// The driver copies the environment once, when it opens the first
// database, so only the first call counts; it must come before sql.Open.
// A value set by the operator stays. If the directory is gone later,
// SQLite goes on to TMPDIR, /var/tmp, /usr/tmp, /tmp and the working
// directory, as without this.
func setTempDir(path string) error {
	var err error
	tempDirOnce.Do(func() {
		if _, ok := os.LookupEnv(tempDirEnv); ok {
			return
		}
		var abs string
		if abs, err = filepath.Abs(path); err == nil {
			err = os.Setenv(tempDirEnv, filepath.Dir(abs))
		}
	})
	return err
}
