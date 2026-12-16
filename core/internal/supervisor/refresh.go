package supervisor

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"strings"

	"github.com/vereinos/vereinos/core/internal/manifest"
)

// composeCmd runs vos-supervisor compose <subcommand>.
func composeCmd(ctx context.Context, args []string, env Env, log *slog.Logger) error {
	if len(args) == 0 || args[0] != "refresh" {
		return usagef("compose: expected refresh, e.g. vos-supervisor compose refresh <id>|--all")
	}
	return composeRefresh(ctx, args[1:], env, log)
}

// Results of compose refresh for one module, in the log.
const (
	refreshRunning   = "refreshed_running"
	refreshUpToDate  = "up_to_date"
	refreshNextStart = "refreshed_next_start"
)

// composeRefresh writes the compose.json of module <id>, or of every
// installed module, anew as this supervisor writes it (refreshedCompose),
// so the hardening of a newer supervisor reaches modules that are never
// updated. A running module is brought to it with compose up, which
// recreates only changed containers; volumes stay (docs/supervisor.md,
// "Härtung").
func composeRefresh(ctx context.Context, args []string, env Env, log *slog.Logger) error {
	fs := newFlags("compose refresh")
	all := fs.Bool("all", false, "every installed module")
	dirFlag := fs.String("dir", "", "state directory")
	ids, err := parseArgs(fs, args)
	if err != nil {
		return err
	}
	var id string
	if *all {
		if len(ids) > 0 {
			return usagef("compose refresh: either --all or one module ID, not both")
		}
	} else if id, err = oneID(fs, ids); err != nil {
		return err
	}
	dir, err := stateDir(*dirFlag, env)
	if err != nil {
		return err
	}
	if !*all {
		return refreshModule(ctx, env, log, dir, id)
	}
	return refreshAll(ctx, env, log, dir)
}

// refreshAll refreshes every installed module, one after the other; a
// failure, or a module amid an update, does not stop the others but ends
// with exit 1.
func refreshAll(ctx context.Context, env Env, log *slog.Logger, dir string) error {
	ids, err := installedIDs(dir)
	if err != nil {
		return err
	}
	if len(ids) == 0 {
		fmt.Fprintln(env.Stdout, "No modules installed, nothing to refresh.")
		return nil
	}
	var failed []string
	for _, id := range ids {
		if err := refreshModule(ctx, env, log, dir, id); err != nil {
			fmt.Fprintf(env.Stderr, "vos-supervisor: %v\n", err)
			failed = append(failed, id)
		}
	}
	if len(failed) > 0 {
		return fmt.Errorf("compose refresh: not refreshed: %s", strings.Join(failed, ", "))
	}
	return nil
}

// installedIDs returns the IDs of the installed modules in dir, sorted; a
// module directory without state.json is not installed.
func installedIDs(dir string) ([]string, error) {
	for _, d := range []string{dir, modulesDir(dir)} {
		if exists, err := existingPrivateDir(d); err != nil || !exists {
			return nil, err
		}
	}
	entries, err := os.ReadDir(modulesDir(dir))
	if err != nil {
		return nil, fmt.Errorf("compose refresh: %w", err)
	}
	var ids []string
	for _, e := range entries {
		if !e.IsDir() || !manifest.ValidID(e.Name()) {
			continue
		}
		if _, err := os.Lstat(statePath(moduleDir(dir, e.Name()))); err == nil {
			ids = append(ids, e.Name())
		}
	}
	return ids, nil
}

// refreshModule refreshes the compose.json of module id under its lock. A
// module amid an update is refused (exit 2), as are inputs it cannot read
// (exit 1, nothing changed). If a running module does not start with the
// new file, the old one comes back and starts again.
func refreshModule(ctx context.Context, env Env, log *slog.Logger, dir, id string) (err error) {
	st, unlock, err := lockInstalled(dir, id, true)
	if err != nil {
		return err
	}
	defer releaseLock(unlock, &err)
	file := composePath(dir, id)
	old, err := os.ReadFile(file)
	if err != nil {
		return fmt.Errorf("module %s: %w", id, err)
	}
	raw, err := os.ReadFile(manifestPath(dir, id))
	if err != nil {
		return fmt.Errorf("module %s: the stored module.json is unreadable: %w", id, err)
	}
	m, _, err := manifest.ParseInstalled(raw)
	if err != nil {
		return fmt.Errorf("module %s: the stored module.json does not validate: %w", id, err)
	}
	next, err := refreshedCompose(old, m, moduleImage(old, id), nil)
	if err != nil {
		log.Warn("hardening not refreshed", "module", id, "code", codeHardeningNotRefreshed)
		return fmt.Errorf("module %s: its container settings (hardening) cannot be refreshed, nothing was changed: %w", id, err)
	}
	changed := !bytes.Equal(old, next)
	cs, err := env.Docker.ComposePS(ctx, Project(id), file)
	if err != nil {
		return fmt.Errorf("module %s: its state is unknown, nothing was changed: %w", id, err)
	}
	if serviceState(cs, id).State != "running" {
		if !changed {
			return refreshed(env, log, id, refreshUpToDate)
		}
		if err := writeFileAtomic(file, next); err != nil {
			return fmt.Errorf("module %s: %w", id, err)
		}
		return refreshed(env, log, id, refreshNextStart)
	}
	if !changed {
		// After a refresh cut off between the file and compose up, this
		// recreates the containers still on the old settings; otherwise
		// compose up changes nothing.
		if err := startModule(ctx, env, dir, st); err != nil {
			return fmt.Errorf("module %s: %w", id, err)
		}
		return refreshed(env, log, id, refreshUpToDate)
	}
	if err := applyRefresh(ctx, env, dir, st, old, next); err != nil {
		log.Error("compose refresh failed; putting back the previous settings", "module", id, "result", "failed")
		// Even after SIGTERM: the module must not stay on settings it does not start with.
		return errors.Join(fmt.Errorf("module %s did not start with the refreshed settings: %w", id, err),
			restoreCompose(context.WithoutCancel(ctx), env, log, dir, st, next, old))
	}
	return refreshed(env, log, id, refreshRunning)
}

// moduleImage is the image of the module's service in the Compose file
// raw, "" if it cannot be read (refreshedCompose then says why).
func moduleImage(raw []byte, id string) string {
	var f composeFile
	if err := json.Unmarshal(raw, &f); err != nil {
		return ""
	}
	return f.Services[id].Image
}

// applyRefresh writes compose, the refreshed file of the running module st,
// and brings the module to it like update: the network first if its
// internet access differs, then compose up, start and SettleTime.
func applyRefresh(ctx context.Context, env Env, dir string, st *State, old, compose []byte) error {
	id := st.ID
	if err := recreateNetworkIfChanged(ctx, env, dir, id, old, compose); err != nil {
		return err
	}
	if err := writeFileAtomic(composePath(dir, id), compose); err != nil {
		return err
	}
	if err := startModule(ctx, env, dir, st); err != nil {
		return err
	}
	return checkSettled(ctx, env, Project(id), composePath(dir, id), id)
}

// restoreCompose puts the previous file old of module st back after the
// refreshed one, now, did not start, and starts the module with it.
func restoreCompose(ctx context.Context, env Env, log *slog.Logger, dir string, st *State, now, old []byte) error {
	id := st.ID
	if err := writeFileAtomic(composePath(dir, id), old); err != nil {
		return fmt.Errorf("module %s: putting back its previous compose.json failed, so the refreshed one stays: %w", id, err)
	}
	if err := recreateNetworkIfChanged(ctx, env, dir, id, now, old); err != nil {
		return fmt.Errorf("module %s kept the previous settings, but did not start again (vos-supervisor start %s): %w", id, id, err)
	}
	if err := startModule(ctx, env, dir, st); err != nil {
		return fmt.Errorf("module %s kept the previous settings, but did not start again (vos-supervisor start %s): %w", id, id, err)
	}
	log.Info("compose refresh rolled back", "module", id, "result", "kept_previous")
	fmt.Fprintf(env.Stdout, "Module %s kept the previous settings; it is running.\n", id)
	return nil
}

// refreshed reports the result of module id.
func refreshed(env Env, log *slog.Logger, id, result string) error {
	log.Info("compose refreshed", "module", id, "result", result)
	switch result {
	case refreshRunning:
		fmt.Fprintf(env.Stdout, "Module %s refreshed; it is running.\n", id)
	case refreshNextStart:
		fmt.Fprintf(env.Stdout, "Module %s refreshed; applies at its next start.\n", id)
	default:
		fmt.Fprintf(env.Stdout, "Module %s is up to date.\n", id)
	}
	return nil
}
