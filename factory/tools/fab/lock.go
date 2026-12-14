package main

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"time"
)

const lockPath = "factory/.fab.lock"

// lockWait is how long a second writer waits for the first.
var lockWait = 10 * time.Second

// lock serialises read-modify-write of board.json and the backlog between
// processes (parallel stations call set-status). mkdir is atomic on every
// platform and needs no extra package. A lock left by a crashed run must be
// removed by hand; the error says so.
func lock() (unlock func(), err error) {
	deadline := time.Now().Add(lockWait)
	for {
		err := os.Mkdir(lockPath, 0o755)
		if err == nil {
			return func() { os.Remove(lockPath) }, nil
		}
		if !errors.Is(err, fs.ErrExist) {
			return nil, err
		}
		if time.Now().After(deadline) {
			return nil, fmt.Errorf("%s ist seit %s gesperrt; läuft kein anderes fab mehr, den Ordner löschen", lockPath, lockWait)
		}
		time.Sleep(20 * time.Millisecond)
	}
}
