package supervisor

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"time"

	"vereinos.org/vereinos/core/internal/manifest"
)

// stateUnknown is the container state when Docker could not tell it.
const stateUnknown = "unknown"

// ModuleStatus is what list prints and serve answers about one installed
// module (docs/supervisor.md, "Schnittstelle für den Kern"). It holds no
// logs, environment, credential paths or Compose content.
type ModuleStatus struct {
	ID string `json:"id"`
	// Name is the name from the stored module.json, by language; nil if
	// that file no longer validates.
	Name    map[string]string `json:"name"`
	Version string            `json:"version"`
	Digest  string            `json:"digest"`
	// Publisher is the publisher the module is bound to, "vereinos" for
	// the project catalog and for a module installed by hand (install
	// --manifest); Origin tells those two apart.
	Publisher string `json:"publisher"`
	// Origin is OriginCatalog, OriginManual, OriginUnverified or
	// OriginUnknown ("").
	Origin      string    `json:"origin"`
	InstalledAt time.Time `json:"installed_at"`
	// Database is "postgres" for a module with its own db service, else "".
	Database string `json:"database"`
	// State is the Docker state of the module's container ("running",
	// "exited", …), "not created" without one and "unknown" if Docker did
	// not answer; Health is its health ("healthy", "unhealthy",
	// "starting") or "" without a healthcheck.
	State  string `json:"state"`
	Health string `json:"health"`
	// DBState and DBHealth describe the db container of a "postgres"
	// module; both are "" for other modules.
	DBState   string    `json:"db_state"`
	DBHealth  string    `json:"db_health"`
	Resources Resources `json:"resources"`
	// Update is the phase of an unfinished update: "" for none,
	// "updating" while it is interrupted (or its mark is unreadable),
	// "restore_pending" while the backup from before it waits to be
	// restored. Versions and paths of the mark stay out.
	Update string `json:"update"`
	// Rollback is the way back to the version before the last update,
	// nil without one (rollbackStatus).
	Rollback *ModuleRollback `json:"rollback"`
}

// Phases of ModuleStatus.Update.
const (
	updateNone           = ""
	updateRunning        = "updating"
	updateRestorePending = "restore_pending"
)

// updatePhase returns the phase of an unfinished update of module id. An
// unreadable mark counts as an unfinished update, the safe case.
func updatePhase(dir, id string, log *slog.Logger) string {
	mk, err := readUpdateMarker(dir, id)
	switch {
	case err != nil:
		log.Warn("the update mark of the module is unreadable; it counts as an unfinished update", "module", id, "err", err)
		return updateRunning
	case mk == nil:
		return updateNone
	case mk.restorePending():
		return updateRestorePending
	}
	return updateRunning
}

// Resources are the limits from the stored compose.json and the usage of
// the module, its db service included. A usage is nil when it is unknown;
// a stopped container counts as 0.
type Resources struct {
	MemoryLimitMB   int64    `json:"memory_limit_mb"`
	CPULimit        float64  `json:"cpu_limit"`
	MemoryUsedBytes *int64   `json:"memory_used_bytes"`
	CPUPercent      *float64 `json:"cpu_percent"`
}

// collect returns the installed modules of dir (those with a state.json)
// with their container state and, with withStats, their usage. complete is
// false if Docker could not tell the state of every module; err is set
// only if the state directory cannot be read. It takes no lock: it only
// reads, like list always did. now decides whether a way back expired.
func collect(ctx context.Context, d Docker, dir string, withStats bool, now time.Time, log *slog.Logger) (mods []ModuleStatus, complete bool, err error) {
	entries, err := os.ReadDir(modulesDir(dir))
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, false, err
	}
	mods = []ModuleStatus{}
	// containers are the running containers per module, for docker stats.
	containers := map[string][]string{}
	complete = true
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		s, err := readState(filepath.Join(modulesDir(dir), e.Name()))
		if err != nil {
			return nil, false, err
		}
		if s == nil {
			continue
		}
		m := ModuleStatus{ID: s.ID, Version: s.Version, Digest: s.Digest, Publisher: s.publisherName(), Origin: s.originName(), InstalledAt: s.InstalledAt, Database: s.Database,
			Name: storedName(dir, s.ID, log), Resources: limits(dir, s.ID, log), Update: updatePhase(dir, s.ID, log),
			Rollback: rollbackStatus(dir, s.ID, now)}
		cs, err := d.ComposePS(ctx, Project(s.ID), composePath(dir, s.ID))
		if err != nil {
			log.Error("container state unknown", "module", s.ID, "err", err)
			complete = false
			m.State = stateUnknown
			if s.Database == "postgres" {
				m.DBState = stateUnknown
			}
			mods = append(mods, m)
			continue
		}
		services := []string{s.ID}
		if s.Database == "postgres" {
			services = append(services, dbService)
		}
		running := []string{}
		for i, svc := range services {
			c := serviceState(cs, svc)
			if i == 0 {
				m.State, m.Health = c.State, c.Health
			} else {
				m.DBState, m.DBHealth = c.State, c.Health
			}
			if c.State == "running" {
				running = append(running, c.Name)
			}
		}
		containers[s.ID] = running
		mods = append(mods, m)
	}
	if withStats {
		addUsage(ctx, d, mods, containers, log)
	}
	return mods, complete, nil
}

// addUsage asks docker stats once for all running containers and adds the
// sums per module. A module whose state is unknown, or one of whose
// running containers has no value, keeps a nil usage.
func addUsage(ctx context.Context, d Docker, mods []ModuleStatus, containers map[string][]string, log *slog.Logger) {
	var names []string
	for _, cs := range containers {
		names = append(names, cs...)
	}
	usage := map[string]Usage{}
	if len(names) > 0 {
		var err error
		if usage, err = d.Stats(ctx, names); err != nil {
			log.Error("container usage unknown", "err", err)
			return
		}
	}
	for i := range mods {
		cs, known := containers[mods[i].ID]
		if !known {
			continue
		}
		var mem int64
		var cpu float64
		memOK, cpuOK := true, true
		for _, name := range cs {
			u := usage[name]
			if u.MemoryBytes == nil {
				memOK = false
			} else {
				mem += *u.MemoryBytes
			}
			if u.CPUPercent == nil {
				cpuOK = false
			} else {
				cpu += *u.CPUPercent
			}
		}
		if memOK {
			mods[i].Resources.MemoryUsedBytes = &mem
		}
		if cpuOK {
			mods[i].Resources.CPUPercent = &cpu
		}
	}
}

// storedName returns the name from the module.json install stored.
func storedName(dir, id string, log *slog.Logger) map[string]string {
	raw, err := os.ReadFile(manifestPath(dir, id))
	if err != nil {
		log.Warn("stored module.json unreadable; the module has no name", "module", id, "err", err)
		return nil
	}
	m, _, err := manifest.ParseInstalled(raw)
	if err != nil {
		log.Warn("stored module.json does not validate; the module has no name", "module", id)
		return nil
	}
	return m.Name
}

// limits returns memory and CPU limits from the stored compose.json, the
// services of the module added up (not the relay, which belongs to the
// platform like the ingress, so the numbers match the manifest); zero if
// the file cannot be read.
func limits(dir, id string, log *slog.Logger) Resources {
	raw, err := os.ReadFile(composePath(dir, id))
	if err != nil {
		log.Warn("stored compose.json unreadable; the module's limits are unknown", "module", id, "err", err)
		return Resources{}
	}
	var f struct {
		Services map[string]struct {
			MemLimit int64   `json:"mem_limit"`
			CPUs     float64 `json:"cpus"`
		} `json:"services"`
	}
	if err := json.Unmarshal(raw, &f); err != nil {
		log.Warn("stored compose.json is invalid; the module's limits are unknown", "module", id)
		return Resources{}
	}
	var r Resources
	var mem int64
	for name, s := range f.Services {
		if name == relayService {
			continue
		}
		mem += max(s.MemLimit, 0)
		r.CPULimit += max(s.CPUs, 0)
	}
	r.MemoryLimitMB = mem / (1 << 20)
	return r
}
