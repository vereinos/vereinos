package backup

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"time"
)

// Rotation defaults: 14 days as in Stockkarte; the newest backups of a kind
// stay whatever their age, so a stopped timer never empties the directory.
const (
	DefaultKeepDays = 14
	MaxKeepDays     = 3650
	KeepNewest      = 3
)

// Rotate deletes the backups of kind in dir, with their checksum files,
// whose time (from the file name) lies more than keepDays days before now;
// the KeepNewest newest stay always. Other kinds, other modules and files
// with other names are never touched. It returns the deleted archive names.
func Rotate(dir, kind string, now time.Time, keepDays int) ([]string, error) {
	if keepDays < 1 || keepDays > MaxKeepDays {
		return nil, usagef("--keep-days must be between 1 and %d", MaxKeepDays)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, fmt.Errorf("backup: rotate: %w", err)
	}
	type backup struct {
		name string
		at   time.Time
	}
	var own []backup
	for _, e := range entries {
		k, at, ok := ParseFileName(e.Name())
		if !ok || k != kind || !e.Type().IsRegular() {
			continue
		}
		own = append(own, backup{e.Name(), at})
	}
	slices.SortFunc(own, func(a, b backup) int { return b.at.Compare(a.at) })
	cutoff := now.Add(-time.Duration(keepDays) * 24 * time.Hour)
	var removed []string
	for i, b := range own {
		if i < KeepNewest || !b.at.Before(cutoff) {
			continue
		}
		for _, p := range []string{filepath.Join(dir, b.name), filepath.Join(dir, b.name+SumSuffix)} {
			if err := os.Remove(p); err != nil && !errors.Is(err, fs.ErrNotExist) {
				return removed, fmt.Errorf("backup: rotate: %w", err)
			}
		}
		removed = append(removed, b.name)
	}
	return removed, nil
}
