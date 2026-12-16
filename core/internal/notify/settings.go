package notify

import (
	"context"
	"database/sql"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/vereinos/vereinos/core/internal/manifest"
)

// muteAll is the kind of a mute row that mutes a whole source.
const muteAll = "*"

// SourceSetting is what an account gets from one sender: a module that may
// send notifications (core.notifications.send) and declares kinds.
type SourceSetting struct {
	Source string
	// Name is the name of the module by language (manifest).
	Name map[string]string
	// Muted: the account gets nothing from the source, whatever Kinds say.
	Muted bool
	Kinds []KindSetting
}

// KindSetting is one kind of a source.
type KindSetting struct {
	Kind  string
	Name  map[string]string
	Muted bool
}

// senders returns the modules that may send and declare kinds, sorted by
// German name (English, then ID).
func (s *Service) senders(ctx context.Context) ([]*manifest.Manifest, error) {
	all, err := s.modules(ctx)
	if err != nil {
		return nil, fmt.Errorf("notify: modules: %w", err)
	}
	out := []*manifest.Manifest{}
	for _, m := range all {
		if m != nil && slices.Contains(m.Permissions, manifest.NotificationsSend) && len(m.Provides.Notifications) > 0 {
			out = append(out, m)
		}
	}
	slices.SortStableFunc(out, func(a, b *manifest.Manifest) int {
		return strings.Compare(sortName(a.Name, a.ID), sortName(b.Name, b.ID))
	})
	return out, nil
}

func sortName(name map[string]string, id string) string {
	for _, l := range []string{"de", "en"} {
		if n := name[l]; n != "" {
			return strings.ToLower(n)
		}
	}
	return id
}

// names returns the names of all registered modules by ID, for the list.
func (s *Service) names(ctx context.Context) (map[string]map[string]string, error) {
	all, err := s.modules(ctx)
	if err != nil {
		return nil, fmt.Errorf("notify: modules: %w", err)
	}
	out := map[string]map[string]string{}
	for _, m := range all {
		if m != nil {
			out[m.ID] = m.Name
		}
	}
	return out, nil
}

// catalog returns the senders accountID may see (sdk/topbar.md).
func (s *Service) catalog(ctx context.Context, accountID string) ([]*manifest.Manifest, error) {
	ms, err := s.senders(ctx)
	if err != nil {
		return nil, err
	}
	out := ms[:0]
	for _, m := range ms {
		ok, err := s.visible(ctx, accountID, m)
		if err != nil {
			return nil, fmt.Errorf("notify: settings: %w", err)
		}
		if ok {
			out = append(out, m)
		}
	}
	return out, nil
}

// Settings returns the senders accountID may see, with what it muted.
// Mutes of senders that are gone stay stored and are not listed.
func (s *Service) Settings(ctx context.Context, accountID string) ([]SourceSetting, error) {
	cat, err := s.catalog(ctx, accountID)
	if err != nil {
		return nil, err
	}
	rows, err := s.db.QueryContext(ctx, `SELECT source, kind FROM notification_mutes WHERE account_id = ?`, accountID)
	if err != nil {
		return nil, fmt.Errorf("notify: settings: %w", err)
	}
	defer rows.Close()
	muted := map[[2]string]bool{}
	for rows.Next() {
		var source, kind string
		if err := rows.Scan(&source, &kind); err != nil {
			return nil, fmt.Errorf("notify: settings: %w", err)
		}
		muted[[2]string{source, kind}] = true
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("notify: settings: %w", err)
	}
	out := make([]SourceSetting, 0, len(cat))
	for _, m := range cat {
		src := SourceSetting{Source: m.ID, Name: m.Name, Muted: muted[[2]string{m.ID, muteAll}], Kinds: []KindSetting{}}
		for _, k := range m.Provides.Notifications {
			src.Kinds = append(src.Kinds, KindSetting{Kind: k.Kind, Name: k.Name, Muted: muted[[2]string{m.ID, k.Kind}]})
		}
		out = append(out, src)
	}
	return out, nil
}

// SetSettings replaces, for every source in changes, what accountID muted
// of it: the source itself if Muted, and the kinds with Muted. Kinds left
// out are no longer muted; sources left out stay as they are. Names are
// ignored. A source the account may not see, an unknown kind or a
// duplicate is a *ValidationError, and nothing changes.
func (s *Service) SetSettings(ctx context.Context, accountID string, changes []SourceSetting) ([]SourceSetting, error) {
	cat, err := s.catalog(ctx, accountID)
	if err != nil {
		return nil, err
	}
	byID := map[string]*manifest.Manifest{}
	for _, m := range cat {
		byID[m.ID] = m
	}
	fields := map[string]string{}
	seen := map[string]bool{}
	for i, c := range changes {
		key := "sources." + strconv.Itoa(i)
		m := byID[c.Source]
		switch {
		case c.Source == "":
			fields[key+".source"] = "required"
		case m == nil:
			fields[key+".source"] = "unknown"
		case seen[c.Source]:
			fields[key+".source"] = "duplicate"
		}
		seen[c.Source] = true
		kinds := map[string]bool{}
		for j, k := range c.Kinds {
			kkey := key + ".kinds." + strconv.Itoa(j) + ".kind"
			switch {
			case k.Kind == "":
				fields[kkey] = "required"
			case m != nil && !m.HasNotificationKind(k.Kind):
				fields[kkey] = "unknown"
			case kinds[k.Kind]:
				fields[kkey] = "duplicate"
			}
			kinds[k.Kind] = true
		}
	}
	if len(fields) > 0 {
		return nil, &ValidationError{Fields: fields}
	}
	err = s.st.Tx(ctx, func(tx *sql.Tx) error {
		for _, c := range changes {
			if _, err := tx.ExecContext(ctx, `DELETE FROM notification_mutes WHERE account_id = ? AND source = ?`, accountID, c.Source); err != nil {
				return err
			}
			kinds := []string{}
			if c.Muted {
				kinds = append(kinds, muteAll)
			}
			for _, k := range c.Kinds {
				if k.Muted {
					kinds = append(kinds, k.Kind)
				}
			}
			for _, k := range kinds {
				if _, err := tx.ExecContext(ctx, `INSERT INTO notification_mutes (account_id, source, kind) VALUES (?, ?, ?)`, accountID, c.Source, k); err != nil {
					return err
				}
			}
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("notify: set settings: %w", err)
	}
	return s.Settings(ctx, accountID)
}
