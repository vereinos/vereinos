// Package reconcile keeps the groups of the chat in step with the core,
// shortly after the start and then every 5 minutes:
//
//   - Leaving and locking: a subject that is a member of a group but no
//     longer in the member directory (account locked, member left or
//     erased) leaves every group, with the rules of leaving by hand (the
//     lead goes to the member present longest, an empty group is
//     deleted). Direct conversations stay as they are. A subject with a
//     valid session that is missing from the directory loses its
//     sessions, and its event streams end.
//   - Role groups: their members are the active holders of the role. New
//     holders join at once and see the whole history; who no longer holds
//     the role leaves. A role deleted in the core turns its group back
//     into a normal group.
//
// Removing is guarded against a core that answers wrongly for a moment:
// a subject (or role) goes only after it was missing from two successful
// fetches at least MinGap apart, never on an empty member directory or
// role list, and never while the data is not available. Joining needs
// the member directory to be available and to list the subject, so an
// erased person is not brought back from a stale role list.
//
// The consequences are those of a change by hand: events to whom it
// concerns, counters marked anew; no system text in the history. Logs
// carry counts only.
package reconcile

import (
	"context"
	"errors"
	"log/slog"
	"maps"
	"slices"
	"time"

	"github.com/vereinos/vereinos/modules/chat/internal/counter"
	"github.com/vereinos/vereinos/modules/chat/internal/directory"
	"github.com/vereinos/vereinos/modules/chat/internal/events"
	"github.com/vereinos/vereinos/modules/chat/internal/files"
	"github.com/vereinos/vereinos/modules/chat/internal/roles"
	"github.com/vereinos/vereinos/modules/chat/internal/store"
)

// Timing.
const (
	Interval = 5 * time.Minute  // pause between two runs
	Delay    = 30 * time.Second // first run after the start
	MinGap   = 10 * time.Minute // between the two fetches that must both miss a subject
)

// People is the member directory (*directory.Directory).
type People interface {
	Snapshot(ctx context.Context) ([]directory.Person, time.Time, bool)
}

// Roles is the role directory (*roles.Directory).
type Roles interface {
	Snapshot(ctx context.Context) ([]roles.Role, time.Time, bool)
}

// Options of a Reconciler; Store and Hub are required.
type Options struct {
	Store   *store.Store
	Hub     *events.Hub
	Files   *files.Dir        // contents of deleted groups are collected; nil: not
	People  People            // nil: nobody leaves and nobody joins
	Roles   Roles             // nil: role groups stay as they are
	Counter *counter.Reporter // nil: no counters
	Now     func() time.Time  // time of joining; nil: time.Now
}

// member is a subject in a group.
type member struct {
	group   int64
	subject string
}

// Reconciler remembers, between runs, since which fetch something is
// missing; only in memory, bounded by the members of the groups.
type Reconciler struct {
	opts    Options
	gone    map[string]time.Time // subject missing from the member directory
	dropped map[member]time.Time // member of a role group missing from its role
	deleted map[int64]time.Time  // role group whose role is missing
}

// New returns a Reconciler.
func New(opts Options) *Reconciler {
	if opts.Now == nil {
		opts.Now = time.Now
	}
	return &Reconciler{opts: opts, gone: map[string]time.Time{}, dropped: map[member]time.Time{}, deleted: map[int64]time.Time{}}
}

// Run reconciles after Delay and then every Interval until ctx ends.
func (r *Reconciler) Run(ctx context.Context) {
	t := time.NewTimer(Delay)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		r.Once(ctx)
		t.Reset(Interval)
	}
}

// Result tells what one run changed.
type Result struct {
	Left    int // memberships ended
	Joined  int // memberships begun
	Unbound int // role groups turned into normal groups
	Deleted int // groups deleted because their last member left
	// SignedOut counts the subjects whose sessions were deleted.
	SignedOut int
}

// Once reconciles one time.
func (r *Reconciler) Once(ctx context.Context) Result {
	var res Result
	err := r.once(ctx, &res)
	if err != nil && ctx.Err() == nil {
		slog.ErrorContext(ctx, "reconcile failed", "err", err)
	}
	if res != (Result{}) {
		slog.InfoContext(ctx, "reconcile changed", "left", res.Left, "joined", res.Joined, "unbound", res.Unbound,
			"deleted", res.Deleted, "signed_out", res.SignedOut)
	}
	if res.Deleted > 0 && r.opts.Files != nil {
		if _, err := r.opts.Files.Collect(ctx, r.opts.Store); err != nil {
			slog.ErrorContext(ctx, "reconcile: collect files", "err", err)
		}
	}
	return res
}

func (r *Reconciler) once(ctx context.Context, res *Result) error {
	var active map[string]bool // nil: member directory not available
	var peopleAt time.Time
	if r.opts.People != nil {
		people, at, ok := r.opts.People.Snapshot(ctx)
		if ok && len(people) > 0 {
			active = make(map[string]bool, len(people))
			for _, p := range people {
				active[p.Subject] = true
			}
			peopleAt = at
		}
	}
	if active != nil {
		if err := r.leaving(ctx, active, peopleAt, res); err != nil {
			return err
		}
	}
	if r.opts.Roles == nil {
		return nil
	}
	list, rolesAt, ok := r.opts.Roles.Snapshot(ctx)
	if !ok || len(list) == 0 {
		return nil
	}
	return r.roleGroups(ctx, list, rolesAt, active, res)
}

// due records that key was missing from the fetch at at and reports
// whether it was missing from an earlier fetch at least MinGap before.
func due[K comparable](seen map[K]time.Time, key K, at time.Time) bool {
	first, ok := seen[key]
	if !ok || at.Before(first) {
		seen[key] = at
		return false
	}
	return at.Sub(first) >= MinGap
}

// leaving ends the group memberships and the sessions of subjects missing
// from the member directory fetched at at.
func (r *Reconciler) leaving(ctx context.Context, active map[string]bool, at time.Time, res *Result) error {
	subjects, err := r.opts.Store.GroupSubjects(ctx)
	if err != nil {
		return err
	}
	signedIn, err := r.opts.Store.SessionSubjects(ctx, r.opts.Now())
	if err != nil {
		return err
	}
	sessions := make(map[string]bool, len(signedIn))
	for _, s := range signedIn {
		sessions[s] = true
	}
	known := slices.Sorted(maps.Keys(subjects))
	for _, s := range signedIn {
		if _, ok := subjects[s]; !ok {
			known = append(known, s)
		}
	}
	slices.Sort(known)
	seen := make(map[string]time.Time, len(r.gone))
	for _, s := range known {
		if t, ok := r.gone[s]; ok && !active[s] {
			seen[s] = t
		}
	}
	r.gone = seen
	var errs []error
	for _, s := range known {
		if active[s] || !due(r.gone, s, at) {
			continue
		}
		var failed []error
		for _, id := range subjects[s] {
			if err := r.leave(ctx, id, s, res); err != nil {
				failed = append(failed, err)
			}
		}
		if sessions[s] {
			if err := r.signOut(ctx, s, res); err != nil {
				failed = append(failed, err)
			}
		}
		// After a failure s stays due, so the next run tries again.
		if len(failed) == 0 {
			delete(r.gone, s)
		}
		errs = append(errs, failed...)
	}
	return errors.Join(errs...)
}

// signOut deletes the sessions of subject and ends its event streams.
func (r *Reconciler) signOut(ctx context.Context, subject string, res *Result) error {
	n, err := r.opts.Store.DeleteSessions(ctx, subject)
	if err != nil {
		return err
	}
	r.opts.Hub.Disconnect(subject)
	if n > 0 {
		res.SignedOut++
	}
	return nil
}

// roleGroups brings the role groups in line with the roles fetched at at.
// active, if not nil, is the member directory: only subjects in it join.
func (r *Reconciler) roleGroups(ctx context.Context, list []roles.Role, at time.Time, active map[string]bool, res *Result) error {
	groups, err := r.opts.Store.RoleGroups(ctx)
	if err != nil {
		return err
	}
	byID := make(map[string]roles.Role, len(list))
	for _, ro := range list {
		byID[ro.ID] = ro
	}
	dropped := map[member]time.Time{}
	deleted := map[int64]time.Time{}
	var errs []error
	for _, g := range groups {
		ro, ok := byID[g.Role]
		if !ok {
			if t, ok := r.deleted[g.ID]; ok {
				deleted[g.ID] = t
			}
			if due(deleted, g.ID, at) {
				errs = append(errs, r.unbind(ctx, g, res))
				delete(deleted, g.ID)
			}
			continue
		}
		var join []string
		if active != nil {
			for _, s := range ro.Members {
				if active[s] {
					if _, in := slices.BinarySearch(g.Members, s); !in {
						join = append(join, s)
					}
				}
			}
		}
		if len(join) > 0 {
			errs = append(errs, r.join(ctx, g, join, res))
		}
		for _, s := range g.Members {
			if ro.Has(s) {
				continue
			}
			k := member{g.ID, s}
			if t, ok := r.dropped[k]; ok {
				dropped[k] = t
			}
			if due(dropped, k, at) {
				errs = append(errs, r.leave(ctx, g.ID, s, res))
				delete(dropped, k)
			}
		}
	}
	r.dropped, r.deleted = dropped, deleted
	return errors.Join(errs...)
}

// leave ends the membership of subject in group id and tells whom it
// concerns. A membership that is gone by now is no error.
func (r *Reconciler) leave(ctx context.Context, id int64, subject string, res *Result) error {
	hub := r.opts.Hub
	err := hub.InOrder(func() error {
		rm, err := r.opts.Store.LeaveGroup(ctx, id, subject)
		if err != nil {
			return err
		}
		res.Left++
		hub.Publish(events.ConversationRemoved, map[string]int64{"id": id}, []string{subject})
		if rm.Deleted {
			res.Deleted++
			// The messages went with the group: everyone's sum.
			r.opts.Counter.Touch(rm.Before...)
		} else {
			hub.Publish(events.ConversationUpdated, rm.Conversation, rm.Conversation.Subjects())
			r.opts.Counter.Touch(subject)
		}
		return nil
	})
	if errors.Is(err, store.ErrNotFound) {
		return nil
	}
	return err
}

// join adds subjects to role group g.
func (r *Reconciler) join(ctx context.Context, g store.RoleGroup, subjects []string, res *Result) error {
	hub := r.opts.Hub
	err := hub.InOrder(func() error {
		c, added, err := r.opts.Store.JoinRoleGroup(ctx, g.ID, g.Role, subjects, r.opts.Now())
		if err != nil || len(added) == 0 {
			return err
		}
		res.Joined += len(added)
		hub.Publish(events.ConversationUpdated, c, c.Subjects())
		// The history is unread for them.
		r.opts.Counter.Touch(added...)
		return nil
	})
	if errors.Is(err, store.ErrNotFound) {
		return nil
	}
	return err
}

// unbind turns role group g into a normal group.
func (r *Reconciler) unbind(ctx context.Context, g store.RoleGroup, res *Result) error {
	hub := r.opts.Hub
	return hub.InOrder(func() error {
		c, changed, err := r.opts.Store.UnbindRole(ctx, g.ID, g.Role)
		if err != nil || !changed {
			return err
		}
		res.Unbound++
		hub.Publish(events.ConversationUpdated, c, c.Subjects())
		return nil
	})
}
