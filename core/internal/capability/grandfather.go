package capability

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"time"

	"vereinos.org/vereinos/core/internal/audit"
	"vereinos.org/vereinos/core/internal/store"
)

// GracePeriod is how long the four modules of the old list of names keep
// their offline mode without a grant after the first start of a core with
// the takeover, while it has not succeeded.
const GracePeriod = 24 * time.Hour

var digestRe = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)

// ParsePublished reads packaging/published-module-digests.json (vos-core
// embeds it) into the digests by module: the images of the four modules
// the project published since the catalog floor. They tell a module of the
// project catalog from one installed by hand; a digest grants nothing by
// itself. The file lives outside the core packages, so test cores and
// images that do not need it build without it.
func ParsePublished(raw []byte) (map[string]map[string]bool, error) {
	var f struct {
		Modules map[string][]struct {
			Digest string `json:"digest"`
		} `json:"modules"`
	}
	if err := json.Unmarshal(raw, &f); err != nil {
		return nil, fmt.Errorf("capability: published digests: %w", err)
	}
	out := map[string]map[string]bool{}
	for id, list := range f.Modules {
		if !LegacyID(id) {
			return nil, fmt.Errorf("capability: published digests: %q is not one of the four modules", id)
		}
		out[id] = map[string]bool{}
		for _, e := range list {
			if !digestRe.MatchString(e.Digest) || out[id][e.Digest] {
				return nil, fmt.Errorf("capability: published digests: %s: invalid or repeated digest", id)
			}
			out[id][e.Digest] = true
		}
	}
	return out, nil
}

// Installed is what the supervisor says about an installed module.
type Installed struct {
	ID, Publisher, Digest string
}

// Takeover takes over the offline mode of the four modules of the old
// list of names, for those of the project catalog only (publisher
// vereinos and a digest the project published), once: it depends only on
// the state (the mark of capability_grandfathering and what is installed),
// never on a version of the core or a migration, so a core that skips a
// release does it as well.
type Takeover struct {
	Store *store.Store
	Audit *audit.Log
	// Modules asks the supervisor; an error means it did not answer.
	Modules     func(ctx context.Context) ([]Installed, error)
	CoreVersion string
	Published   map[string]map[string]bool
	Now         func() time.Time
}

// Actor of the takeover in the audit log.
var takeoverActor = audit.Actor{Type: audit.ActorSystem, ID: "capability.takeover"}

// Start writes the mark at the first start of a core with the takeover
// (module.capability_grace_started) and never again; a restart does not
// extend the grace period.
func (t *Takeover) Start(ctx context.Context) error {
	now := t.Now().UTC()
	return t.Store.Tx(ctx, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, `INSERT INTO capability_grandfathering (id, first_seen_at, grace_until, core_version)
			VALUES (1, ?, ?, ?) ON CONFLICT (id) DO NOTHING`,
			now.Format(time.RFC3339), now.Add(GracePeriod).Format(time.RFC3339), cmp.Or(t.CoreVersion, "unknown"))
		if err != nil {
			return fmt.Errorf("capability: write the mark: %w", err)
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return nil
		}
		_, err = t.Audit.AppendTx(ctx, tx, audit.Entry{Actor: takeoverActor, Action: ActionGraceStarted,
			Target:  audit.Target{Type: GraceTarget.Type, ID: GraceTarget.ID},
			Details: map[string]string{"core_version": cmp.Or(t.CoreVersion, "unknown"), "grace_until": now.Add(GracePeriod).Format(time.RFC3339)}})
		return err
	})
}

// Step tries the takeover once. changed reports that effective
// capabilities may have changed (takeover done or grace period over), so
// the ingress has to be built again. Without a mark (Start not run) or
// once done it does nothing.
func (t *Takeover) Step(ctx context.Context) (changed bool, err error) {
	g, err := ReadGrace(ctx, t.Store.DB())
	if err != nil || !g.Present || !g.Done.IsZero() {
		return false, err
	}
	now := t.Now().UTC()
	if !now.Before(g.Until) && g.Expired.IsZero() {
		if err := t.expire(ctx, g, now); err != nil {
			return false, err
		}
		changed = true
	}
	mods, err := t.Modules(ctx)
	if err != nil {
		// The supervisor did not answer: try again next time.
		return changed, nil
	}
	if err := t.take(ctx, mods, now); err != nil {
		return changed, err
	}
	return true, nil
}

func (t *Takeover) expire(ctx context.Context, g Grace, now time.Time) error {
	return t.Store.Tx(ctx, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, `UPDATE capability_grandfathering SET expired_at = ? WHERE id = 1 AND expired_at IS NULL AND done_at IS NULL`, now.Format(time.RFC3339))
		if err != nil {
			return fmt.Errorf("capability: mark the end of the grace period: %w", err)
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return nil
		}
		_, err = t.Audit.AppendTx(ctx, tx, audit.Entry{Actor: takeoverActor, Action: ActionGraceExpired,
			Target:  audit.Target{Type: GraceTarget.Type, ID: GraceTarget.ID},
			Details: map[string]string{"grace_until": g.Until.Format(time.RFC3339)}})
		return err
	})
}

func (t *Takeover) take(ctx context.Context, mods []Installed, now time.Time) error {
	return t.Store.Tx(ctx, func(tx *sql.Tx) error {
		taken := []string{}
		for _, m := range mods {
			if !LegacyID(m.ID) || m.Publisher != PublisherProject || !t.Published[m.ID][m.Digest] {
				continue
			}
			// Only for a module the core knows (its OIDC client), and never
			// over a grant that is there already.
			res, err := tx.ExecContext(ctx, `INSERT INTO module_capability_grants (module_id, capability, publisher, source, origin, granted_at)
				SELECT ?, 'offline', ?, 'grandfathered', ?, ? WHERE EXISTS (SELECT 1 FROM oidc_clients WHERE id = ?)
				ON CONFLICT (module_id, capability) DO NOTHING`, m.ID, PublisherProject, OriginProject, now.Format(time.RFC3339), m.ID)
			if err != nil {
				return fmt.Errorf("capability: take over %s: %w", m.ID, err)
			}
			if n, _ := res.RowsAffected(); n == 0 {
				continue
			}
			taken = append(taken, m.ID)
			if _, err := t.Audit.AppendTx(ctx, tx, audit.Entry{Actor: takeoverActor, Action: ActionGrandfathered,
				Target:  audit.Target{Type: "module", ID: m.ID},
				Details: map[string]string{"capability": "offline", "publisher": PublisherProject, "core_version": cmp.Or(t.CoreVersion, "unknown")}}); err != nil {
				return err
			}
		}
		slices.Sort(taken)
		list, _ := json.Marshal(taken)
		res, err := tx.ExecContext(ctx, `UPDATE capability_grandfathering SET done_at = ?, modules = ? WHERE id = 1 AND done_at IS NULL`, now.Format(time.RFC3339), string(list))
		if err != nil {
			return fmt.Errorf("capability: mark the takeover: %w", err)
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return errors.New("capability: the takeover ran twice at once")
		}
		return nil
	})
}
