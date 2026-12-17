package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// storeFile is the file of the store in the data directory.
const storeFile = "first-seen.json"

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
	s.seen[subject] = at.UTC().Format(dayLayout)
	return s.saveLocked()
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
	delete(s.seen, subject)
	return s.saveLocked()
}

// Ready reports whether the data directory can be read.
func (s *store) Ready() error {
	_, err := os.Stat(filepath.Dir(s.path))
	return err
}

// saveLocked writes the store to a new file and renames it over the old
// one, so a crash leaves either the old or the new state, never half.
func (s *store) saveLocked() error {
	data, err := json.Marshal(s.seen)
	if err != nil {
		return fmt.Errorf("save store: %w", err)
	}
	tmp, err := os.CreateTemp(filepath.Dir(s.path), storeFile+".*")
	if err != nil {
		return fmt.Errorf("save store: %w", err)
	}
	defer os.Remove(tmp.Name()) // after the rename there is nothing to remove
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return fmt.Errorf("save store: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return fmt.Errorf("save store: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("save store: %w", err)
	}
	if err := os.Rename(tmp.Name(), s.path); err != nil {
		return fmt.Errorf("save store: %w", err)
	}
	return nil
}
