package main

import (
	"context"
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
// writes a copy with tmpSuffix first; its fixed name means a save after a
// crash overwrites what a broken one left, and load removes it, so no
// stray copy keeps subjects after their erasure.
const (
	storeFile = "first-seen.json"
	tmpSuffix = ".tmp"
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
	if err := load(s.path, &s.seen); err != nil {
		return nil, err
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
	if err := save(context.Background(), s.path, next); err != nil {
		return err
	}
	s.seen = next
	return nil
}

// load reads the file at path into v and leaves v alone if there is none.
// It removes the copy a broken save left.
func load(path string, v any) error {
	if err := os.Remove(path + tmpSuffix); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("remove stale store copy: %w", err)
	}
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("read store: %w", err)
	}
	if err := json.Unmarshal(data, v); err != nil {
		return fmt.Errorf("read store: %w", err)
	}
	return nil
}

// save writes v to a copy and renames it over path, so a crash leaves
// either the old or the new state, never half. Once ctx is done it no
// longer renames: the old state stays.
func save(ctx context.Context, path string, v any) error {
	data, err := json.Marshal(v)
	if err != nil {
		return fmt.Errorf("save store: %w", err)
	}
	tmp := path + tmpSuffix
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
		err = ctx.Err()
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
