// Package dataexport builds the access report of a person (Art. 15 GDPR,
// docs/datenschutz/auskunft.md): one ZIP with the core data of the person
// (account, membership, audit log and the sections such as the inbox),
// the export and the files of every installed module and a readable
// report in German and English with purposes and retention periods.
//
// Jobs and the starts of the rate limit live in memory only; the ZIP lies in <data_dir>/exports for 24
// hours. Neither a subject, a request target with query, a file name nor
// any content ever reaches a log, an error or the audit log.
package dataexport

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"time"

	"github.com/vereinos/vereinos/core/internal/audit"
	"github.com/vereinos/vereinos/core/internal/modcall"
)

// States of a job.
const (
	StatusQueued  = "queued"
	StatusRunning = "running"
	StatusReady   = "ready"
	StatusFailed  = "failed"
)

// States of a part of the report: the core or one module.
const (
	PartOK              = "ok"
	PartUnreachable     = "unreachable"
	PartError           = "error"
	PartInvalid         = "invalid"
	PartTooLarge        = "too_large"
	PartFilesIncomplete = "files_incomplete"
)

// ErrSubjectKind is the error of a part with status "error" whose module
// did not report the subject_kind it was asked about.
const ErrSubjectKind = "subject_kind"

// Limits of a job.
const (
	// TTL is how long a finished ZIP can be downloaded.
	TTL = 24 * time.Hour
	// MaxParallel jobs run at once; more wait as queued.
	MaxParallel = 2
	// MaxFile is the largest file of a module (modcall buffers it).
	MaxFile = 64 << 20
	// MaxModuleFiles is the most bytes of files one module adds.
	MaxModuleFiles = 256 << 20
	// MaxTotal is the most bytes (uncompressed) one ZIP holds.
	MaxTotal = 1 << 30
	// MaxStorage is the most bytes all ZIPs may take in the directory: a
	// ready job counts with its size, a queued or running one with
	// MaxTotal. Beyond that Start refuses with ErrFull.
	MaxStorage = 8 << 30
	// ModuleTimeout is the most time one module gets, files included.
	ModuleTimeout = 10 * time.Minute
	// JobTimeout is the most time all modules of one job get together;
	// modules not asked by then are unreachable.
	JobTimeout = time.Hour
	// sweepInterval is how often expired ZIPs and stray files go.
	sweepInterval = time.Hour
	// MaxStarts is how many jobs one requester may start for one person
	// within StartWindow; failed ones do not count (Art. 12(5) GDPR:
	// protection against excessive requests).
	MaxStarts   = 3
	StartWindow = 24 * time.Hour
)

var (
	// ErrNotFound means there is no job, or none the caller started.
	ErrNotFound = errors.New("dataexport: no job")
	// ErrExists means the requester has a running or ready job for the
	// person already.
	ErrExists = errors.New("dataexport: a job for this person exists")
	// ErrFull means the reports waiting for download take too much space.
	ErrFull = errors.New("dataexport: no space for another report")
	// ErrRateLimited means the requester started MaxStarts jobs for the
	// person within StartWindow; the error is a *RateLimitError.
	ErrRateLimited = errors.New("dataexport: too many reports for this person")
)

// RateLimitError says when the next start is possible.
type RateLimitError struct {
	// RetryAfter is the time until the oldest start leaves the window.
	RetryAfter time.Duration
}

func (e *RateLimitError) Error() string        { return ErrRateLimited.Error() }
func (e *RateLimitError) Is(target error) bool { return target == ErrRateLimited }

// Person is whom a report is about: an account, a member or both.
type Person struct {
	AccountID string
	MemberID  string
	// DisplayName is the display name of the account, else the name of
	// the member; it heads the report.
	DisplayName string
}

// target is the audit target of the person: the account if there is one.
func (p Person) target() audit.Target {
	if p.AccountID != "" {
		return audit.Target{Type: "principal", ID: p.AccountID}
	}
	return audit.Target{Type: "member", ID: p.MemberID}
}

// jobKey identifies a job: one per requester and person, so the job an
// administrator started for a member never blocks the member's own one.
func jobKey(requester string, p Person) string {
	t := p.target()
	return requester + "|" + t.Type + "/" + t.ID
}

// Directory finds persons and reads their core data (cmd/vos-core
// connects it to auth, members and roles).
type Directory interface {
	// OfAccount returns the person of an account.
	OfAccount(ctx context.Context, accountID string) (Person, error)
	// OfMember returns the person of a member, ErrNotFound for an unknown
	// member.
	OfMember(ctx context.Context, memberID string) (Person, error)
	// CoreData returns what the core stores about p, without the audit log.
	CoreData(ctx context.Context, p Person) (CoreData, error)
}

// AuditLog records the jobs and finds the entries of a person.
type AuditLog interface {
	Append(ctx context.Context, e audit.Entry) (int64, error)
	ListBySubject(ctx context.Context, id string, beforeSeq int64, limit int) ([]audit.Record, error)
}

// Module is an installed module as the module management knows it.
type Module struct {
	ID   string
	Name map[string]string
	// Upstream is where the core reaches it, "" if nowhere.
	Upstream string
}

// Caller calls the endpoints /vos/* of a module (modcall.Client).
type Caller interface {
	Do(ctx context.Context, req modcall.Request) (*modcall.Response, error)
}

// Subjects returns the pairwise subject of an account and the pseudonym
// of a member for a module (oidc.Provider).
type Subjects interface {
	Subject(clientID, accountID string) string
	MemberPseudonym(moduleID, memberID string) string
}

// Club is what the report says about the club.
type Club struct {
	Name string
	// Contact is an address for questions, "" if none is set.
	Contact string
}

// Options configures New.
type Options struct {
	// Dir is <data_dir>/exports; Prepare empties it.
	Dir       string
	Directory Directory
	Audit     AuditLog
	// Modules lists every installed module, also stopped ones.
	Modules func(ctx context.Context) ([]Module, error)
	// MemberModules lists the modules that may hold data of members under
	// their pseudonym (erasure.Service.MemberModules); of them, the
	// installed ones are asked for a member.
	MemberModules func(ctx context.Context) ([]string, error)
	Caller        Caller
	Subjects      Subjects
	Club          func(ctx context.Context) (Club, error)
	// Sections are the further parts of the core data, in their order.
	Sections []Section
	// Now returns the current time; nil means time.Now.
	Now func() time.Time
	// Logger gets failures without personal data; nil discards them.
	Logger *slog.Logger
}

// Part is the state of one part of a finished report.
type Part struct {
	// Module is "" for the core.
	Module string `json:"module,omitempty"`
	// SubjectKind is modcall.SubjectMember for the part of a module about
	// the member, "" otherwise.
	SubjectKind string `json:"subject_kind,omitempty"`
	Status      string `json:"status"`
	// Error is the code of vos-error.v1 with status "error".
	Error string `json:"error,omitempty"`
}

// Status is what the requester sees of a job.
type Status struct {
	Status     string
	Done       int
	Total      int
	CreatedAt  time.Time
	FinishedAt time.Time
	ExpiresAt  time.Time
	// NoAccount: the person has no account, so only the modules that
	// know members without an account were asked.
	NoAccount bool
	Parts     []Part
}

type job struct {
	id     string
	key    string
	person Person
	cancel context.CancelFunc
	st     Status
	// file and size are the ZIP of a ready job.
	file string
	size int64
}

// Manager runs the jobs. It is safe for concurrent use.
type Manager struct {
	opts Options
	now  func() time.Time
	log  *slog.Logger
	sem  chan struct{}
	base context.Context
	stop context.CancelFunc
	wg   sync.WaitGroup

	mu   sync.Mutex
	jobs map[string]*job
	// starts are the counted starts by job key, oldest first.
	starts map[string][]start

	// Limits; tests lower them.
	maxFile, maxModuleFiles, maxTotal, maxStorage int64
	moduleTimeout, jobTimeout, startWindow        time.Duration
	maxStarts                                     int
}

// start is a job start that counts towards MaxStarts.
type start struct {
	at  time.Time
	job string
}

// New returns a Manager. It touches no file: Prepare does that.
func New(opts Options) (*Manager, error) {
	if opts.Dir == "" || opts.Directory == nil || opts.Audit == nil || opts.Modules == nil || opts.MemberModules == nil || opts.Caller == nil || opts.Subjects == nil || opts.Club == nil {
		return nil, errors.New("dataexport: dir, directory, audit, modules, member modules, caller, subjects and club are required")
	}
	if err := checkSections(opts.Sections); err != nil {
		return nil, err
	}
	now := opts.Now
	if now == nil {
		now = time.Now
	}
	logger := opts.Logger
	if logger == nil {
		logger = slog.New(slog.DiscardHandler)
	}
	base, stop := context.WithCancel(context.Background())
	return &Manager{opts: opts, now: now, log: logger, sem: make(chan struct{}, MaxParallel), base: base, stop: stop,
		jobs: map[string]*job{}, starts: map[string][]start{}, maxFile: MaxFile, maxModuleFiles: MaxModuleFiles, maxTotal: MaxTotal, maxStorage: MaxStorage,
		moduleTimeout: ModuleTimeout, jobTimeout: JobTimeout, maxStarts: MaxStarts, startWindow: StartWindow}, nil
}

// Prepare creates the directory (0700) and deletes everything in it: no
// job survives a restart. Call it once before the first request.
func (m *Manager) Prepare() error {
	if err := m.ensureDir(); err != nil {
		return err
	}
	entries, err := os.ReadDir(m.opts.Dir)
	if err != nil {
		return fmt.Errorf("dataexport: read directory: %w", err)
	}
	for _, e := range entries {
		if err := os.RemoveAll(filepath.Join(m.opts.Dir, e.Name())); err != nil {
			return fmt.Errorf("dataexport: empty directory: %w", err)
		}
	}
	return nil
}

func (m *Manager) ensureDir() error {
	if err := os.MkdirAll(m.opts.Dir, 0o700); err != nil {
		return fmt.Errorf("dataexport: create directory: %w", err)
	}
	if err := os.Chmod(m.opts.Dir, 0o700); err != nil {
		return fmt.Errorf("dataexport: directory mode: %w", err)
	}
	return nil
}

// Run sweeps every hour until ctx ends, then stops the jobs and waits for
// them.
func (m *Manager) Run(ctx context.Context) {
	t := time.NewTicker(sweepInterval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			m.stop()
			m.wg.Wait()
			return
		case <-t.C:
			m.Sweep(ctx)
		}
	}
}

// Start queues a job for p on behalf of requester (an account ID).
func (m *Manager) Start(ctx context.Context, requester string, p Person) (Status, error) {
	m.Sweep(ctx)
	id, err := newID()
	if err != nil {
		return Status{}, err
	}
	jctx, cancel := context.WithCancel(m.base)
	key := jobKey(requester, p)
	j := &job{id: id, key: key, person: p, cancel: cancel,
		st: Status{Status: StatusQueued, Total: 1, CreatedAt: m.now().UTC(), NoAccount: p.AccountID == ""}}

	// Reserve the place first, so two requests at once record only one job.
	m.mu.Lock()
	if old, ok := m.jobs[key]; ok && old.st.Status != StatusFailed {
		m.mu.Unlock()
		cancel()
		return Status{}, ErrExists
	}
	if wait := m.waitLocked(key); wait > 0 {
		m.mu.Unlock()
		cancel()
		return Status{}, &RateLimitError{RetryAfter: wait}
	}
	if m.reservedLocked()+m.maxTotal > m.maxStorage {
		m.mu.Unlock()
		cancel()
		return Status{}, ErrFull
	}
	m.jobs[key] = j
	m.starts[key] = append(m.starts[key], start{at: m.now(), job: id})
	st := j.snapshot()
	m.wg.Add(1)
	m.mu.Unlock()

	// Without an entry no job.
	if err := m.record(ctx, audit.Actor{Type: audit.ActorUser, ID: requester}, "dataexport.requested", p, nil); err != nil {
		m.mu.Lock()
		if m.jobs[key] == j {
			delete(m.jobs, key)
		}
		m.uncountLocked(key, id)
		m.mu.Unlock()
		cancel()
		m.wg.Done()
		return Status{}, err
	}
	go m.run(jctx, j)
	return st, nil
}

// waitLocked drops the starts of key that left the window and returns how
// long until the next start is allowed, 0 if now.
func (m *Manager) waitLocked(key string) time.Duration {
	m.pruneLocked(key)
	s := m.starts[key]
	if len(s) < m.maxStarts {
		return 0
	}
	return s[len(s)-m.maxStarts].at.Add(m.startWindow).Sub(m.now())
}

// pruneLocked drops the starts of key older than the window.
func (m *Manager) pruneLocked(key string) {
	cutoff := m.now().Add(-m.startWindow)
	s := m.starts[key]
	i := 0
	for i < len(s) && !s[i].at.After(cutoff) {
		i++
	}
	if i == len(s) {
		delete(m.starts, key)
		return
	}
	m.starts[key] = s[i:]
}

// uncountLocked takes back the start of a job that failed.
func (m *Manager) uncountLocked(key, job string) {
	s := m.starts[key]
	for i, st := range s {
		if st.job == job {
			m.starts[key] = append(s[:i:i], s[i+1:]...)
			break
		}
	}
	if len(m.starts[key]) == 0 {
		delete(m.starts, key)
	}
}

// reservedLocked is the space the jobs take or may take in the directory.
func (m *Manager) reservedLocked() int64 {
	var n int64
	for _, j := range m.jobs {
		switch j.st.Status {
		case StatusQueued, StatusRunning:
			n += m.maxTotal
		case StatusReady:
			n += j.size
		}
	}
	return n
}

func newID() (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("dataexport: job id: %w", err)
	}
	return hex.EncodeToString(b), nil
}

func (j *job) snapshot() Status {
	st := j.st
	st.Parts = append([]Part(nil), j.st.Parts...)
	return st
}

// Get returns the job of p if requester started it.
func (m *Manager) Get(ctx context.Context, requester string, p Person) (Status, error) {
	m.Sweep(ctx)
	m.mu.Lock()
	defer m.mu.Unlock()
	j, ok := m.jobs[jobKey(requester, p)]
	if !ok {
		return Status{}, ErrNotFound
	}
	return j.snapshot(), nil
}

// Open opens the ZIP of a ready job of p that requester started and
// records the download first. The caller closes the file.
func (m *Manager) Open(ctx context.Context, requester string, p Person) (*os.File, Status, error) {
	m.Sweep(ctx)
	m.mu.Lock()
	j, ok := m.jobs[jobKey(requester, p)]
	if !ok || j.st.Status != StatusReady {
		m.mu.Unlock()
		return nil, Status{}, ErrNotFound
	}
	st, path := j.snapshot(), j.file
	f, err := os.Open(path)
	m.mu.Unlock()
	if err != nil {
		return nil, Status{}, fmt.Errorf("dataexport: open: %w", err)
	}
	if err := m.record(ctx, audit.Actor{Type: audit.ActorUser, ID: requester}, "dataexport.downloaded", p, nil); err != nil {
		f.Close()
		return nil, Status{}, err
	}
	return f, st, nil
}

// Delete stops or deletes the job of p that requester started, with its
// ZIP.
func (m *Manager) Delete(ctx context.Context, requester string, p Person) error {
	m.mu.Lock()
	j, ok := m.jobs[jobKey(requester, p)]
	if !ok {
		m.mu.Unlock()
		return ErrNotFound
	}
	delete(m.jobs, j.key)
	m.mu.Unlock()
	j.cancel()
	m.removeFiles(j)
	return m.record(ctx, audit.Actor{Type: audit.ActorUser, ID: requester}, "dataexport.deleted", p, nil)
}

// Sweep deletes ready jobs past their expiry with their ZIP, failed jobs
// after the same time and every file of the directory that belongs to no
// job.
func (m *Manager) Sweep(ctx context.Context) {
	now := m.now()
	var expired []*job
	m.mu.Lock()
	keep := map[string]bool{}
	for k, j := range m.jobs {
		switch {
		case j.st.Status == StatusReady && !now.Before(j.st.ExpiresAt):
			expired = append(expired, j)
			delete(m.jobs, k)
		case j.st.Status == StatusFailed && !now.Before(j.st.FinishedAt.Add(TTL)):
			delete(m.jobs, k)
		default:
			keep[j.id+".zip"], keep[j.id+".tmp"] = true, true
		}
	}
	for k := range m.starts {
		m.pruneLocked(k)
	}
	m.mu.Unlock()
	for _, j := range expired {
		m.removeFiles(j)
		if err := m.record(ctx, audit.Actor{Type: audit.ActorSystem, ID: "dataexport"}, "dataexport.expired", j.person, nil); err != nil {
			m.log.ErrorContext(ctx, "dataexport: recording an expiry failed", "err", err)
		}
	}
	entries, err := os.ReadDir(m.opts.Dir)
	if err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			m.log.ErrorContext(ctx, "dataexport: reading the directory failed", "err", err)
		}
		return
	}
	for _, e := range entries {
		m.mu.Lock()
		// A job started after the snapshot above names its files now.
		stray := !keep[e.Name()] && !m.ownedLocked(e.Name())
		m.mu.Unlock()
		if stray {
			if err := os.RemoveAll(filepath.Join(m.opts.Dir, e.Name())); err != nil {
				m.log.ErrorContext(ctx, "dataexport: removing a stray file failed", "err", err)
			}
		}
	}
}

func (m *Manager) ownedLocked(name string) bool {
	for _, j := range m.jobs {
		if name == j.id+".zip" || name == j.id+".tmp" {
			return true
		}
	}
	return false
}

func (m *Manager) removeFiles(j *job) {
	for _, name := range []string{j.id + ".zip", j.id + ".tmp"} {
		if err := os.Remove(filepath.Join(m.opts.Dir, name)); err != nil && !errors.Is(err, os.ErrNotExist) {
			m.log.Error("dataexport: removing a ZIP failed", "err", err)
		}
	}
}

// run builds the ZIP of j once a slot is free.
func (m *Manager) run(ctx context.Context, j *job) {
	defer m.wg.Done()
	select {
	case m.sem <- struct{}{}:
	case <-ctx.Done():
		return
	}
	defer func() { <-m.sem }()
	m.mu.Lock()
	if ctx.Err() != nil {
		m.mu.Unlock()
		return
	}
	j.st.Status = StatusRunning
	m.mu.Unlock()

	progress := func(done, total int) {
		m.mu.Lock()
		j.st.Done, j.st.Total = done, total
		m.mu.Unlock()
	}
	path, parts, err := m.build(ctx, j, progress)
	var size int64
	if err == nil {
		var fi os.FileInfo
		if fi, err = os.Stat(path); err == nil {
			size = fi.Size()
		}
	}

	if m.gone(ctx, j) {
		m.removeFiles(j)
		return
	}
	now := m.now().UTC()
	details := map[string]string{}
	if err != nil {
		details["result"] = StatusFailed
		m.log.ErrorContext(ctx, "dataexport: building a report failed", "job", j.id, "err", err)
		m.removeFiles(j)
	} else {
		details["result"] = StatusReady
		for _, p := range parts {
			details[p.Status] = strconv.Itoa(atoiOr0(details[p.Status]) + 1)
		}
	}
	// The record comes before the status: a download right after the
	// status turns ready must land after dataexport.completed.
	if err := m.record(context.WithoutCancel(ctx), audit.Actor{Type: audit.ActorSystem, ID: "dataexport"}, "dataexport.completed", j.person, details); err != nil {
		m.log.ErrorContext(ctx, "dataexport: recording a finished job failed", "err", err)
	}

	m.mu.Lock()
	if ctx.Err() != nil || m.jobs[j.key] != j {
		m.mu.Unlock()
		m.removeFiles(j)
		return
	}
	j.st.FinishedAt = now
	if err != nil {
		j.st.Status = StatusFailed
		m.uncountLocked(j.key, j.id)
	} else {
		j.st.Status, j.st.Parts, j.file, j.size = StatusReady, parts, path, size
		j.st.ExpiresAt = now.Add(TTL)
	}
	m.mu.Unlock()
}

// gone reports whether j was deleted meanwhile or the core stops.
func (m *Manager) gone(ctx context.Context, j *job) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return ctx.Err() != nil || m.jobs[j.key] != j
}

func atoiOr0(s string) int {
	n, _ := strconv.Atoi(s)
	return n
}

func (m *Manager) record(ctx context.Context, by audit.Actor, action string, p Person, details map[string]string) error {
	if _, err := m.opts.Audit.Append(ctx, audit.Entry{Actor: by, Action: action, Target: p.target(), Details: details}); err != nil {
		return fmt.Errorf("dataexport: audit %s: %w", action, err)
	}
	return nil
}
