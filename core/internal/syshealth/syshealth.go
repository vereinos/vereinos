// Package syshealth tells administrators how the server is doing
// (docs/systemzustand.md): backups, certificates, disk space, modules and
// updates of the core, each a Check with a level, a code and since when.
// The core runs the checks in the background (Run) and on request
// (Refresh, at most once a minute); a check that is warn or error sends a
// notification to the role admin at most once a week. The error list is
// a ring of the last MaxEvents events in memory, without texts, paths,
// hosts or people; it is lost on a restart.
package syshealth

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"regexp"
	"slices"
	"sync"
	"time"
)

// Level is the state of a check, worst last but one: unknown means the
// check could not tell and does not turn the overall state yellow.
type Level string

const (
	OK      Level = "ok"
	Warn    Level = "warn"
	Error   Level = "error"
	Unknown Level = "unknown"
)

// rank orders levels for the overall state: unknown is above ok, so a
// check that cannot tell is not hidden by an ok, but below warn.
func rank(l Level) int {
	switch l {
	case Unknown:
		return 1
	case Warn:
		return 2
	case Error:
		return 3
	}
	return 0
}

// IDs of the checks; area of the events of each check.
const (
	CheckBackup = "backup"
	// CheckBackupOffsite is the copy of the backups off-site.
	CheckBackupOffsite = "backup_offsite"
	CheckTLS           = "tls"
	CheckDisk          = "disk"
	CheckModules       = "modules"
	CheckCoreUpdate    = "core_update"
)

// AreaTransport is the area of the refusals of a transport (Record).
const AreaTransport = "transport"

// Schedule and limits.
const (
	// Interval is how often Run checks.
	Interval = 15 * time.Minute
	// StartDelay is how long Run waits before the first check, so the
	// supervisor and the modules can start with the core.
	StartDelay = time.Minute
	// RefreshEvery is the shortest time between two checks on request.
	RefreshEvery = time.Minute
	// CheckTimeout bounds every single check.
	CheckTimeout = 10 * time.Second
	// MaxEvents is how many events the error list keeps.
	MaxEvents = 100
)

// Check is the result of one check. Detail holds only values of a
// positive list (detailKeys): numbers, a module ID, a code; never a path,
// host or person.
type Check struct {
	ID     string
	Level  Level
	Code   string
	Since  time.Time
	Detail map[string]string
}

// key tells checks apart that share an ID: one per module.
func (c Check) key() string {
	if m := c.Detail["module"]; m != "" {
		return c.ID + "." + m
	}
	return c.ID
}

// Event is one entry of the error list.
type Event struct {
	At   time.Time
	Area string
	Code string
}

// Report is the result of a run: the overall state, the checks in a
// fixed order, the error list newest first and when it was computed.
type Report struct {
	Status    Level
	Checks    []Check
	Events    []Event
	CheckedAt time.Time
}

// detailKeys are the only keys Detail may carry.
var detailKeys = []string{"area", "code", "days", "free_mib", "kind", "module", "percent", "version"}

// detailValue: short values out of plain characters only.
var detailValue = regexp.MustCompile(`^[A-Za-z0-9._-]{1,64}$`)

// codePattern is what a code of a check or an event looks like.
var codePattern = regexp.MustCompile(`^[a-z][a-z0-9_]{0,63}$`)

// clean drops every detail outside the positive list or with an unusual
// value, so nothing a source made up reaches a notification or a log.
func clean(d map[string]string) map[string]string {
	out := map[string]string{}
	for k, v := range d {
		if slices.Contains(detailKeys, k) && detailValue.MatchString(v) {
			out[k] = v
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// Options configures New. Every source is optional: without one the check
// is unknown, except Modules (see there) and TLSOff.
type Options struct {
	// Backup tells the state of the backups.
	Backup BackupSource
	// Offsite tells the state of the copy of the backups off-site.
	Offsite OffsiteSource
	// TLSOff: the core does not serve TLS itself (own reverse proxy);
	// Certs is not asked then.
	TLSOff bool
	// Certs lists the hosts of the certificate manager.
	Certs CertSource
	// Disks are the folders whose file systems are checked; Statfs reads
	// them (statfs on Linux and macOS, unknown elsewhere).
	Disks  []Disk
	Statfs func(path string) (Usage, error)
	// Modules asks the supervisor; nil means the core runs without one
	// (no supervisor_socket): the check is unknown.
	Modules ModuleSource
	// Update tells whether a newer core is available; nil is unknown
	// "update_not_configured".
	Update UpdateSource
	// Notifier sends the notifications of Run; nil sends none.
	Notifier Notifier
	// Now replaces time.Now; tests move the clock.
	Now func() time.Time
	// CheckTimeout bounds every check; zero means CheckTimeout.
	CheckTimeout time.Duration
	Logger       *slog.Logger
}

// Service runs the checks and keeps the last report and the error list.
// It is safe for concurrent use.
type Service struct {
	opts Options
	now  func() time.Time
	log  *slog.Logger

	// run serializes the runs, so two requests compute once.
	run sync.Mutex

	// statfsBusy maps a disk path to an *atomic.Bool that is set while
	// a statfs on it is open.
	statfsBusy sync.Map

	mu     sync.Mutex
	last   *Report
	states map[string]Check
	events []Event // oldest first, at most MaxEvents
}

// New returns a service; it checks nothing yet.
func New(opts Options) (*Service, error) {
	if opts.Statfs == nil && len(opts.Disks) > 0 {
		return nil, errors.New("syshealth: disks need statfs")
	}
	s := &Service{opts: opts, now: opts.Now, log: opts.Logger, states: map[string]Check{}}
	if s.now == nil {
		s.now = time.Now
	}
	if s.log == nil {
		s.log = slog.Default()
	}
	if s.opts.CheckTimeout <= 0 {
		s.opts.CheckTimeout = CheckTimeout
	}
	return s, nil
}

// Report returns the last report, or computes one if there is none yet.
func (s *Service) Report(ctx context.Context) Report {
	s.mu.Lock()
	last := s.last
	s.mu.Unlock()
	if last != nil {
		return s.withEvents(*last)
	}
	return s.Refresh(ctx)
}

// Refresh computes a new report unless the last one is younger than
// RefreshEvery; it sends no notifications. A client that goes away does
// not cut the checks short: a report from cancelled checks would be
// stored as false errors (CheckTimeout still bounds every check).
func (s *Service) Refresh(ctx context.Context) Report {
	ctx = context.WithoutCancel(ctx)
	s.run.Lock()
	defer s.run.Unlock()
	s.mu.Lock()
	last := s.last
	s.mu.Unlock()
	if last != nil && s.now().Sub(last.CheckedAt) < RefreshEvery {
		return s.withEvents(*last)
	}
	return s.compute(ctx, false)
}

// RunOnce computes a new report and sends the notifications for every
// check that is warn or error.
func (s *Service) RunOnce(ctx context.Context) Report {
	s.run.Lock()
	defer s.run.Unlock()
	return s.compute(ctx, true)
}

// Run checks after StartDelay and then every Interval until ctx ends.
func (s *Service) Run(ctx context.Context) {
	select {
	case <-ctx.Done():
		return
	case <-time.After(StartDelay):
	}
	t := time.NewTicker(Interval)
	defer t.Stop()
	for {
		s.RunOnce(ctx)
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

// Record adds an event of area with code to the error list, such as a
// refusal of a transport; an invalid area or code is dropped.
func (s *Service) Record(area, code string) {
	if !codePattern.MatchString(area) || !codePattern.MatchString(code) {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.addLocked(Event{At: s.now().UTC(), Area: area, Code: code})
}

func (s *Service) addLocked(e Event) {
	s.events = append(s.events, e)
	if over := len(s.events) - MaxEvents; over > 0 {
		s.events = slices.Delete(s.events, 0, over)
	}
}

// withEvents returns r with the current error list, newest first.
func (s *Service) withEvents(r Report) Report {
	s.mu.Lock()
	defer s.mu.Unlock()
	r.Events = make([]Event, len(s.events))
	for i, e := range s.events {
		r.Events[len(s.events)-1-i] = e
	}
	r.Checks = slices.Clone(r.Checks)
	return r
}

// compute runs every check, keeps since when each has its state, records
// the changes to warn or error and, with send, notifies. The caller holds
// s.run.
func (s *Service) compute(ctx context.Context, send bool) Report {
	now := s.now().UTC()
	var checks []Check
	for _, run := range []func(context.Context, time.Time) []Check{s.backup, s.offsite, s.tls, s.disk, s.modules, s.coreUpdate} {
		cctx, cancel := context.WithTimeout(ctx, s.opts.CheckTimeout)
		checks = append(checks, run(cctx, now)...)
		cancel()
	}
	status := OK
	s.mu.Lock()
	seen := map[string]bool{}
	for i := range checks {
		c := &checks[i]
		c.Detail = clean(c.Detail)
		k := c.key()
		seen[k] = true
		prev, ok := s.states[k]
		if ok && prev.Level == c.Level && prev.Code == c.Code {
			c.Since = prev.Since
		} else {
			c.Since = now
			if c.Level == Warn || c.Level == Error {
				s.addLocked(Event{At: now, Area: c.ID, Code: c.Code})
				s.log.InfoContext(ctx, "syshealth: check changed", "check", c.ID, "level", string(c.Level), "code", c.Code)
			}
		}
		s.states[k] = *c
		if rank(c.Level) > rank(status) && c.Level != Unknown {
			status = c.Level
		}
	}
	// A module that is gone or fine again starts over next time.
	for k := range maps.Keys(s.states) {
		if !seen[k] {
			delete(s.states, k)
		}
	}
	r := Report{Status: status, Checks: checks, CheckedAt: now}
	s.last = &r
	s.mu.Unlock()
	if send {
		s.notify(ctx, checks, now)
	}
	return s.withEvents(r)
}

// days is d in whole days, for Detail.
func days(d time.Duration) string { return fmt.Sprint(int(d / (24 * time.Hour))) }
