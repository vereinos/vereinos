package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// storeFile is the file of the store in the data directory. A save
// writes tmpFile first; its fixed name means a save after a crash
// overwrites what a broken one left, and openStore removes it, so no
// stray copy keeps subjects after their erasure.
const (
	storeFile = "first-seen.json"
	tmpFile   = storeFile + ".tmp"
)

// dayLayout keeps only the day: the module needs no more (data
// minimisation).
const dayLayout = time.DateOnly

// store keeps, per subject, the day the module first saw it: the one
// placeholder kind of personal data of the template. A real module puts
// its own data here, usually in SQLite.
type store struct {
	path string

	mu   sync.Mutex
	seen map[string]string // subject → day (dayLayout)
}

// openStore reads the store in dir; a missing file is an empty store.
func openStore(dir string) (*store, error) {
	s := &store{path: filepath.Join(dir, storeFile), seen: map[string]string{}}
	if err := os.Remove(filepath.Join(dir, tmpFile)); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, fmt.Errorf("remove stale store copy: %w", err)
	}
	data, err := os.ReadFile(s.path)
	if errors.Is(err, fs.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read store: %w", err)
	}
	if err := json.Unmarshal(data, &s.seen); err != nil {
		return nil, fmt.Errorf("read store: %w", err)
	}
	return s, nil
}

// Remember notes that subject was seen at; an earlier day stays. The
// template has no sign-in, so only its test calls it; a real module
// stores its data when a person uses it.
func (s *store) Remember(subject string, at time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.seen[subject]; ok {
		return nil
	}
	next := maps.Clone(s.seen)
	next[subject] = at.UTC().Format(dayLayout)
	return s.commitLocked(next)
}

// FirstSeen returns the day subject was first seen, "" if never.
func (s *store) FirstSeen(subject string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.seen[subject]
}

// Erase removes everything of subject; an unknown subject is no error.
func (s *store) Erase(subject string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.seen[subject]; !ok {
		return nil
	}
	next := maps.Clone(s.seen)
	delete(next, subject)
	return s.commitLocked(next)
}

// Ready reports whether the data directory can be read.
func (s *store) Ready() error {
	_, err := os.Stat(filepath.Dir(s.path))
	return err
}

// commitLocked saves next and only then takes it over: if the save
// fails, memory keeps what is on disk, and a retry of the core fails
// again instead of reporting an erasure that never reached the disk.
func (s *store) commitLocked(next map[string]string) error {
	if err := save(s.path, next); err != nil {
		return err
	}
	s.seen = next
	return nil
}

// save writes seen to tmpFile and renames it over path, so a crash
// leaves either the old or the new state, never half.
func save(path string, seen map[string]string) error {
	data, err := json.Marshal(seen)
	if err != nil {
		return fmt.Errorf("save store: %w", err)
	}
	tmp := filepath.Join(filepath.Dir(path), tmpFile)
	f, err := os.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
	if err != nil {
		return fmt.Errorf("save store: %w", err)
	}
	_, err = f.Write(data)
	if err == nil {
		err = f.Sync()
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Rename(tmp, path)
	}
	if err != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf("save store: %w", err)
	}
	return nil
}
