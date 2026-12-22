package capability

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"time"

	"vereinos.org/vereinos/core/internal/manifest"
)

// Sources of a grant (module_capability_grants.source).
const (
	SourceConsent       = "consent"
	SourceGrandfathered = "grandfathered"
)

// OriginProject is module_capability_grants.origin of a grant for a module
// from the catalog of the project; package modules holds the others.
const OriginProject = "project"

// PublisherProject is the publisher of the modules of the project, as the
// supervisor names it.
const PublisherProject = "vereinos"

// Audit actions, target module/<id> unless named otherwise. Details hold
// the capability, the publisher and what is named below, never names or
// contents.
const (
	// ActionGranted: a person allowed a capability; details capability,
	// publisher, via (install, update, module_view) and job for install and
	// update.
	ActionGranted = "module.capability_granted"
	// ActionRevoked: the capability went; details capability, publisher
	// and reason (switched_off, job_failed, publisher_changed,
	// origin_changed).
	ActionRevoked = "module.capability_revoked"
	// ActionGrandfathered: the takeover of the offline mode of a module of
	// the project catalog; details capability, publisher, core_version.
	ActionGrandfathered = "module.capability_grandfathered"
	// ActionGraceStarted: the first start of a core with the takeover;
	// target modules/capabilities, details core_version, grace_until.
	ActionGraceStarted = "module.capability_grace_started"
	// ActionGraceExpired: the grace period ended without the takeover,
	// once; target modules/capabilities, details grace_until.
	ActionGraceExpired = "module.capability_grace_expired"
)

// Ways a person allowed a capability (detail via of ActionGranted).
const (
	ViaInstall    = "install"
	ViaUpdate     = "update"
	ViaModuleView = "module_view"
)

// Reasons a capability went (detail reason of ActionRevoked).
const (
	ReasonSwitchedOff      = "switched_off"
	ReasonJobFailed        = "job_failed"
	ReasonPublisherChanged = "publisher_changed"
	// ReasonOriginChanged: it was allowed for a module of the project
	// catalog, and the installed one no longer comes from there.
	ReasonOriginChanged = "origin_changed"
)

// GraceTarget is the audit target of the grace period.
var GraceTarget = struct{ Type, ID string }{"modules", "capabilities"}

// Grant is a row of module_capability_grants.
type Grant struct {
	Capability string
	Publisher  string
	Source     string
	// Origin is where the module came from when it was allowed
	// (OriginProject or another origin of package modules).
	Origin    string
	GrantedAt time.Time
	// GrantedBy is the account that allowed it, "" for the takeover.
	GrantedBy string
	// JobID is the install or update job it waits for, "" without one.
	JobID string
}

// Querier is *sql.DB or *sql.Tx.
type Querier interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

// Grants returns the grants by module and capability.
func Grants(ctx context.Context, q Querier) (map[string]map[string]Grant, error) {
	rows, err := q.QueryContext(ctx, `SELECT module_id, capability, publisher, source, origin, granted_at, coalesce(granted_by, ''), coalesce(job_id, '')
		FROM module_capability_grants ORDER BY module_id, capability`)
	if err != nil {
		return nil, fmt.Errorf("capability: read grants: %w", err)
	}
	defer rows.Close()
	out := map[string]map[string]Grant{}
	for rows.Next() {
		var id, at string
		var g Grant
		if err := rows.Scan(&id, &g.Capability, &g.Publisher, &g.Source, &g.Origin, &at, &g.GrantedBy, &g.JobID); err != nil {
			return nil, fmt.Errorf("capability: read grants: %w", err)
		}
		if g.GrantedAt, err = time.Parse(time.RFC3339, at); err != nil {
			return nil, fmt.Errorf("capability: read grants: %s: granted_at: %w", id, err)
		}
		if out[id] == nil {
			out[id] = map[string]Grant{}
		}
		out[id][g.Capability] = g
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("capability: read grants: %w", err)
	}
	return out, nil
}

// Grace is the mark of the takeover (capability_grandfathering).
type Grace struct {
	// Present: the core started once with the takeover; without it there
	// is no grace period.
	Present   bool
	FirstSeen time.Time
	Until     time.Time
	// Done and Expired are zero until the takeover and the end of the
	// grace period without it.
	Done, Expired time.Time
	// Modules are the IDs whose offline mode was taken over.
	Modules []string
}

// Active reports whether the modules of the old list of names keep their
// offline mode without a grant at now: the takeover is not done and the
// grace period runs. Once it has expired it stays over, and a clock before
// the first start does not count, so setting the clock back (a restored
// snapshot, a wrong RTC) never brings it back or extends it.
func (g Grace) Active(now time.Time) bool {
	return g.Present && g.Done.IsZero() && g.Expired.IsZero() &&
		!now.Before(g.FirstSeen) && now.Before(g.Until)
}

// Lapsed reports whether the takeover is not done and the grace period does
// not apply at now: those modules are locked until the takeover succeeds.
func (g Grace) Lapsed(now time.Time) bool {
	return g.Present && g.Done.IsZero() && !g.Active(now)
}

// ReadGrace returns the mark of the takeover; Present is false without one.
func ReadGrace(ctx context.Context, q Querier) (Grace, error) {
	var first, until, mods string
	var done, expired sql.NullString
	err := q.QueryRowContext(ctx, `SELECT first_seen_at, grace_until, done_at, expired_at, modules FROM capability_grandfathering WHERE id = 1`).
		Scan(&first, &until, &done, &expired, &mods)
	if errors.Is(err, sql.ErrNoRows) {
		return Grace{}, nil
	}
	if err != nil {
		return Grace{}, fmt.Errorf("capability: read grace: %w", err)
	}
	g := Grace{Present: true}
	for _, f := range []struct {
		dst *time.Time
		src string
	}{{&g.FirstSeen, first}, {&g.Until, until}, {&g.Done, done.String}, {&g.Expired, expired.String}} {
		if f.src == "" {
			continue
		}
		if *f.dst, err = time.Parse(time.RFC3339, f.src); err != nil {
			return Grace{}, fmt.Errorf("capability: read grace: %w", err)
		}
	}
	if err := json.Unmarshal([]byte(mods), &g.Modules); err != nil {
		return Grace{}, fmt.Errorf("capability: read grace: modules: %w", err)
	}
	return g, nil
}

// Effective returns the capabilities of m that apply now, in the order of
// manifest.CapabilityNames: those it asks for (Requested) and has a grant
// for, and offline by LegacyOffline while the grace period runs. A grant
// counts while its job runs, as the address consent of migration 0053.
func Effective(m *manifest.Manifest, granted map[string]Grant, g Grace, now time.Time) []string {
	out := []string{}
	for _, c := range Requested(m) {
		_, ok := granted[c]
		if ok || (c == manifest.CapabilityOffline && LegacyOffline(m) && g.Active(now)) {
			out = append(out, c)
		}
	}
	return out
}

// Has reports whether list holds c.
func Has(list []string, c string) bool { return slices.Contains(list, c) }
