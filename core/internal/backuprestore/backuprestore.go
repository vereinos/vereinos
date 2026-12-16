// Package backuprestore is the part of the core in restoring a core
// backup in the browser (docs/backup.md): it lists the core backups,
// takes an upload, decrypts and checks a backup with the identity a person
// pastes, held in memory only, stages its plain text below
// <data_dir>/core-restore/<id>/staged/ and shows a preview. With a fresh
// confirmation it hands the restore to the root service vos-upgrade
// restore through request.json (package restoreproto), which backs up,
// stops the core, runs vos-core backup restore-staged, starts it again and
// goes back if it does not become healthy. The core takes the result into
// the audit log of the data that is then in place.
package backuprestore

import (
	"cmp"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"filippo.io/age"

	"github.com/vereinos/vereinos/core/internal/audit"
	"github.com/vereinos/vereinos/core/internal/auth"
	"github.com/vereinos/vereinos/core/internal/backup"
	"github.com/vereinos/vereinos/core/internal/restoreproto"
	"github.com/vereinos/vereinos/core/internal/store"
	"github.com/vereinos/vereinos/core/internal/updateproto"
)

// Audit actions; the target is "backup_restore/<id>".
const (
	// ActionRequested: a person asked for the restore (before
	// request.json is written).
	ActionRequested = "backup.restore_requested"
	// ActionRestore is recorded by vos-core backup restore-staged in the
	// restored data, with via "browser".
	ActionRestore = "backup.restore"
	// ActionResult is the end of a restore, in the data in place then.
	ActionResult = "backup.restore_result"
	TargetType   = "backup_restore"
)

// States of a session.
const (
	StateUploading = "uploading"
	StateUploaded  = "uploaded"
	StatePreparing = "preparing"
	StateReady     = "ready"
	StateFailed    = "failed"
	StateRequested = "requested"
	StateRunning   = "running"
)

// Sources of a backup.
const (
	SourceLocal  = "local"
	SourceUpload = "upload"
)

// Codes of the answers and of a failed check.
const (
	CodeBusy              = "busy"
	CodeNoSpace           = "no_space"
	CodeTooLarge          = "too_large"
	CodeLengthRequired    = "length_required"
	CodeIncomplete        = "incomplete"
	CodeInvalidName       = "invalid_name"
	CodeNoIdentityMatch   = "no_identity_match"
	CodeInvalidIdentity   = "invalid_identity"
	CodeCorrupt           = "corrupt"
	CodeNotCore           = "not_core"
	CodeSchemaTooNew      = "schema_too_new"
	CodeOtherInstallation = "other_installation"
	CodeNobodyCanSignIn   = "nobody_can_sign_in"
	CodeClubNameMismatch  = "club_name_mismatch"
	CodeNotReady          = "not_ready"
	CodeNotFound          = "not_found"
	CodeFailed            = "failed"
)

// DefaultUploadMax is the largest upload (restore_upload_max_mb).
const DefaultUploadMax = 4 << 30

// spaceReserve stays free besides twice the backup: the core and the
// modules keep writing.
const spaceReserve = 256 << 20

// Errors of the manager; Code tells the code of each.
var (
	ErrBusy           = errors.New("backuprestore: a restore session or another job is running")
	ErrNoSpace        = errors.New("backuprestore: not enough free space")
	ErrTooLarge       = errors.New("backuprestore: the backup is too large")
	ErrIncomplete     = errors.New("backuprestore: the upload is incomplete")
	ErrInvalidName    = errors.New("backuprestore: no core backup of that name")
	ErrNotReady       = errors.New("backuprestore: the session is not in that state")
	ErrNotFound       = errors.New("backuprestore: no such session")
	ErrNobodySignIn   = errors.New("backuprestore: nobody in the backup can sign in and manage the core")
	ErrClubName       = errors.New("backuprestore: the name of the club does not match the backup")
	errNotCore        = errors.New("backuprestore: not a core backup")
	errCanceled       = errors.New("backuprestore: canceled")
	errInvalidRequest = errors.New("backuprestore: invalid request")
)

// Auditor records entries and finds them; *audit.Log is one.
type Auditor interface {
	Append(ctx context.Context, e audit.Entry) (int64, error)
	List(ctx context.Context, f audit.Filter) ([]audit.Record, error)
}

// Options configures New.
type Options struct {
	Store *store.Store
	Audit Auditor
	// DataDir is data_dir; sessions live in core-restore/ below it.
	DataDir string
	// BackupDir is the directory of the core backups (VOS_BACKUP_DIR).
	BackupDir string
	// StateDir, Recipients, Updater and PackageDataDir default to the
	// paths of the package.
	StateDir, Recipients, Updater, PackageDataDir string
	// CoreKey is core.key of this core, to tell a backup of another
	// installation.
	CoreKey []byte
	// UploadMax is the largest upload in bytes; 0 means DefaultUploadMax.
	UploadMax int64
	// Busy reports whether an update of the core, a transport or a job of
	// the modules runs; nil means never.
	Busy func(context.Context) bool
	// FreeSpace returns the free bytes of the file system of dir; nil
	// asks the system.
	FreeSpace func(dir string) (uint64, error)
	// IdleTimeout ends a session without action (60 min), TakeTimeout
	// removes request.json nobody took (60 s), StallTimeout ends an
	// upload without progress (5 min), Poll is how often the core looks
	// for vos-upgrade (1 s), Tick how often Run ends idle sessions and
	// takes a result over (10 s). Zero means the default; tests shorten
	// them.
	IdleTimeout, TakeTimeout, StallTimeout, Poll, Tick time.Duration
	// Now nil means time.Now.
	Now    func() time.Time
	Logger *slog.Logger
}

// Manager holds the one restore session of the core.
type Manager struct {
	opts Options
	log  *slog.Logger
	base context.Context
	stop context.CancelFunc
	wg   sync.WaitGroup

	mu sync.Mutex
	s  *session

	// ingested is the result.json last taken over, so Ingest reads the
	// audit log only for a new one.
	ingestMu sync.Mutex
	ingested fileStamp
}

// fileStamp tells a version of a file.
type fileStamp struct {
	mod  time.Time
	size int64
}

// session is a restore on its way: in memory only, so a restart of the
// core ends it (its directory goes at the next start).
type session struct {
	id, state, source, name, code string
	done, total                   int64
	preview                       *Preview
	holders                       map[string]bool
	touched                       time.Time
	cancel                        context.CancelFunc
}

// New returns a manager; it does no I/O.
func New(opts Options) (*Manager, error) {
	switch {
	case opts.Store == nil:
		return nil, errors.New("backuprestore: needs the store")
	case opts.Audit == nil:
		return nil, errors.New("backuprestore: needs the audit log")
	case opts.DataDir == "":
		return nil, errors.New("backuprestore: needs data_dir")
	}
	opts.StateDir = cmp.Or(opts.StateDir, restoreproto.StateDir)
	opts.Recipients = cmp.Or(opts.Recipients, restoreproto.Recipients)
	opts.Updater = cmp.Or(opts.Updater, updateproto.Updater)
	opts.PackageDataDir = cmp.Or(opts.PackageDataDir, updateproto.PackageDataDir)
	opts.BackupDir = cmp.Or(opts.BackupDir, backup.DefaultCoreDir)
	if opts.UploadMax <= 0 {
		opts.UploadMax = DefaultUploadMax
	}
	opts.IdleTimeout = cmp.Or(opts.IdleTimeout, 60*time.Minute)
	opts.TakeTimeout = cmp.Or(opts.TakeTimeout, 60*time.Second)
	opts.StallTimeout = cmp.Or(opts.StallTimeout, 5*time.Minute)
	opts.Poll = cmp.Or(opts.Poll, time.Second)
	opts.Tick = cmp.Or(opts.Tick, 10*time.Second)
	if opts.Busy == nil {
		opts.Busy = func(context.Context) bool { return false }
	}
	if opts.FreeSpace == nil {
		opts.FreeSpace = freeSpace
	}
	if opts.Now == nil {
		opts.Now = time.Now
	}
	base, stop := context.WithCancel(context.Background())
	return &Manager{opts: opts, log: cmp.Or(opts.Logger, slog.Default()), base: base, stop: stop}, nil
}

// Close ends a running check and waits for the background work.
func (m *Manager) Close() {
	m.stop()
	m.wg.Wait()
}

func (m *Manager) root() string              { return filepath.Join(m.opts.DataDir, restoreproto.RequestDir) }
func (m *Manager) dir(id string) string      { return filepath.Join(m.root(), id) }
func (m *Manager) request() string           { return filepath.Join(m.root(), restoreproto.RequestFile) }
func (m *Manager) statePath(n string) string { return filepath.Join(m.opts.StateDir, n) }

// Available reports whether vos-upgrade is installed and the core uses the
// data directory of the package, where vos-upgrade looks.
func (m *Manager) Available() bool {
	fi, err := os.Stat(m.opts.Updater)
	if err != nil || !fi.Mode().IsRegular() || fi.Mode().Perm()&0o111 == 0 {
		return false
	}
	return filepath.Clean(m.opts.DataDir) == filepath.Clean(m.opts.PackageDataDir)
}

// restoreUnderWay reports whether a restore was asked for or vos-upgrade
// restores: request.json, state.json or inflight exist. An error other
// than "missing" counts as under way.
func (m *Manager) restoreUnderWay() bool {
	for _, p := range []string{m.request(), m.statePath(updateproto.StateFile), m.statePath(updateproto.InflightFile)} {
		if _, err := os.Lstat(p); !errors.Is(err, fs.ErrNotExist) {
			return true
		}
	}
	return false
}

// Start removes what sessions before the last stop left, unless a restore
// is under way, and takes the result of a restore over.
func (m *Manager) Start(ctx context.Context) {
	if !m.restoreUnderWay() {
		m.removeSessions("")
	}
	if err := m.Ingest(ctx); err != nil {
		m.log.WarnContext(ctx, "backup restore: taking over result.json failed", "err", err)
	}
}

// Run ends idle sessions and takes the result of vos-upgrade over until
// ctx ends. GET of the state does neither: it only reads.
func (m *Manager) Run(ctx context.Context) {
	t := time.NewTicker(m.opts.Tick)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			if err := m.Ingest(ctx); err != nil {
				m.log.WarnContext(ctx, "backup restore: taking over result.json failed", "err", err)
			}
			m.sweep()
		}
	}
}

// removeSessions deletes every directory below core-restore/ but keep.
func (m *Manager) removeSessions(keep string) {
	entries, err := os.ReadDir(m.root())
	if err != nil {
		return
	}
	for _, e := range entries {
		if e.Name() == keep || e.Name() == restoreproto.RequestFile {
			continue
		}
		if err := os.RemoveAll(filepath.Join(m.root(), e.Name())); err != nil {
			m.log.Warn("backup restore: removing a leftover session failed", "err", err)
		}
	}
}

// sweep ends a session that saw no action for IdleTimeout, and removes
// directories of other sessions while no restore is under way.
func (m *Manager) sweep() {
	m.mu.Lock()
	defer m.mu.Unlock()
	s := m.s
	if s != nil && slices.Contains([]string{StateUploaded, StateReady, StateFailed}, s.state) && m.opts.Now().Sub(s.touched) >= m.opts.IdleTimeout {
		m.log.Info("backup restore: the session ended without action", "id", s.id, "state", s.state)
		m.endLocked(s)
		s = nil
	}
	if s != nil && s.state == StateRunning && !m.restoreUnderWay() {
		// vos-upgrade ended without stopping the core (refused).
		m.endLocked(s)
		s = nil
	}
	if m.restoreUnderWay() {
		return
	}
	keep := ""
	if s != nil {
		keep = s.id
	}
	m.removeSessions(keep)
}

// endLocked removes the directory of s and forgets it; m.mu is held.
func (m *Manager) endLocked(s *session) {
	if s.cancel != nil {
		s.cancel()
	}
	if err := os.RemoveAll(m.dir(s.id)); err != nil {
		m.log.Warn("backup restore: removing the session failed", "id", s.id, "err", err)
	}
	if m.s == s {
		m.s = nil
	}
}

// Cancel ends the session: its directory with all plain text goes. A
// restore that was asked for cannot be canceled (ErrBusy).
func (m *Manager) Cancel() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	s := m.s
	if s == nil {
		return nil
	}
	if s.state == StateRequested || s.state == StateRunning {
		return ErrBusy
	}
	m.log.Info("backup restore: session canceled", "id", s.id, "state", s.state)
	m.endLocked(s)
	return nil
}

func newID() (string, error) {
	var b [8]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(b[:]), nil
}

// newSessionLocked makes the directory of a new session; a failed one
// before it goes. m.mu is held.
func (m *Manager) newSessionLocked(source string) (*session, error) {
	if s := m.s; s != nil {
		if s.state != StateFailed {
			return nil, ErrBusy
		}
		m.endLocked(s)
	}
	if m.restoreUnderWay() {
		return nil, ErrBusy
	}
	id, err := newID()
	if err != nil {
		return nil, err
	}
	if err := os.Mkdir(m.root(), 0o700); err != nil && !errors.Is(err, fs.ErrExist) {
		return nil, err
	}
	if fi, err := os.Lstat(m.root()); err != nil || !fi.IsDir() {
		return nil, fmt.Errorf("backuprestore: %s is no directory", m.root())
	}
	if err := os.Mkdir(m.dir(id), 0o700); err != nil {
		return nil, err
	}
	s := &session{id: id, source: source, touched: m.opts.Now()}
	m.s = s
	return s, nil
}

// checkSpace requires twice size and spaceReserve free in data_dir.
func (m *Manager) checkSpace(size int64) error {
	free, err := m.opts.FreeSpace(m.opts.DataDir)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrNoSpace, err)
	}
	if free < uint64(2*size)+spaceReserve {
		return ErrNoSpace
	}
	return nil
}

// Upload takes a backup of size bytes from body into a new session: in
// upload.tar.age (0600) of its directory (0700). What it read stays only
// if all of it arrived. The name of the file is never asked for.
func (m *Manager) Upload(ctx context.Context, body io.Reader, size int64) (string, error) {
	switch {
	case size <= 0:
		return "", ErrIncomplete
	case size > m.opts.UploadMax:
		return "", ErrTooLarge
	}
	if err := m.checkSpace(size); err != nil {
		return "", err
	}
	m.mu.Lock()
	s, err := m.newSessionLocked(SourceUpload)
	if err != nil {
		m.mu.Unlock()
		return "", err
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	s.state, s.total, s.cancel = StateUploading, size, cancel
	id := s.id
	m.mu.Unlock()
	start := m.opts.Now()
	err = m.receive(ctx, s, body, size)
	m.mu.Lock()
	defer m.mu.Unlock()
	if err == nil && m.s != s {
		err = errCanceled
	}
	if err != nil {
		m.log.Info("backup restore: upload ended", "id", id, "code", Code(err), "size", s.done)
		m.endLocked(s)
		return "", err
	}
	s.state, s.cancel, s.touched = StateUploaded, nil, m.opts.Now()
	m.log.Info("backup restore: backup uploaded", "id", id, "size", size, "duration", m.opts.Now().Sub(start).Round(time.Second).String())
	return id, nil
}

// receive copies size bytes of body to the upload file of s.
func (m *Manager) receive(ctx context.Context, s *session, body io.Reader, size int64) error {
	f, err := os.OpenFile(filepath.Join(m.dir(s.id), restoreproto.UploadFile), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	buf := make([]byte, 1<<20)
	var n int64
	for n < size {
		if ctx.Err() != nil {
			err = errCanceled
			break
		}
		k, rerr := body.Read(buf[:min(int64(len(buf)), size-n)])
		if k > 0 {
			if _, werr := f.Write(buf[:k]); werr != nil {
				err = werr
				break
			}
			n += int64(k)
			m.mu.Lock()
			s.done = n
			m.mu.Unlock()
		}
		if rerr != nil {
			if n < size {
				err = ErrIncomplete
			}
			break
		}
	}
	if err == nil {
		err = f.Sync()
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if errors.Is(err, syscall.ENOSPC) {
		err = ErrNoSpace
	}
	return err
}

// PrepareRequest is the body of the check: the source and the identity.
type PrepareRequest struct {
	Source   string   `json:"source"`
	Name     string   `json:"name,omitempty"`
	Identity Identity `json:"identity"`
}

// Prepare checks the identity and starts decrypting and checking the
// backup in the background: name in the backup directory for
// SourceLocal, the upload of the session for SourceUpload. It returns the
// ID of the session; the state tells the outcome.
func (m *Manager) Prepare(ctx context.Context, req PrepareRequest) (string, error) {
	ids, err := req.Identity.Parse()
	req.Identity.Forget()
	if err != nil {
		return "", err
	}
	var path string
	var size int64
	switch req.Source {
	case SourceLocal:
		if path, size, err = m.localBackup(req.Name); err != nil {
			return "", err
		}
		if err := m.checkSpace(size); err != nil {
			return "", err
		}
	case SourceUpload:
	default:
		return "", errInvalidRequest
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	var s *session
	if req.Source == SourceLocal {
		if s, err = m.newSessionLocked(SourceLocal); err != nil {
			return "", err
		}
		s.name = req.Name
	} else {
		s = m.s
		if s == nil || s.source != SourceUpload || s.state != StateUploaded {
			return "", ErrNotReady
		}
		path = filepath.Join(m.dir(s.id), restoreproto.UploadFile)
		fi, err := os.Lstat(path)
		if err != nil {
			return "", ErrNotReady
		}
		size = fi.Size()
	}
	run, cancel := context.WithCancel(m.base)
	s.state, s.code, s.done, s.total, s.cancel, s.touched = StatePreparing, "", 0, size, cancel, m.opts.Now()
	m.wg.Go(func() {
		defer cancel()
		m.prepare(run, s, path, ids)
	})
	return s.id, nil
}

// localBackup returns the path and size of the core backup name in the
// backup directory: a name as backup create writes it, a regular file,
// no link.
func (m *Manager) localBackup(name string) (string, int64, error) {
	kind, _, ok := backup.ParseFileName(name)
	if !ok || kind != backup.KindCore || filepath.Base(name) != name {
		return "", 0, ErrInvalidName
	}
	path := filepath.Join(m.opts.BackupDir, name)
	fi, err := os.Lstat(path)
	if err != nil || !fi.Mode().IsRegular() {
		return "", 0, ErrInvalidName
	}
	return path, fi.Size(), nil
}

// prepare decrypts and checks the backup at path into staged/ of s and
// builds the preview. The identities live only in this call.
func (m *Manager) prepare(ctx context.Context, s *session, path string, ids []age.Identity) {
	start := m.opts.Now()
	dir := m.dir(s.id)
	stagedDir := filepath.Join(dir, restoreproto.StagedDir)
	st, man, err := m.stage(ctx, s, path, stagedDir, ids)
	clear(ids)
	if err == nil {
		err = writeJSON(filepath.Join(dir, restoreproto.StagedInfo), restoreproto.Staged{Source: s.source,
			CreatedAt: man.CreatedAt.UTC().Format(time.RFC3339), ProgramVersion: man.Program, SchemaVersion: st.preview.SchemaVersion})
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.s != s {
		// Canceled meanwhile: endLocked removed the directory.
		_ = os.RemoveAll(dir)
		return
	}
	s.cancel, s.touched = nil, m.opts.Now()
	took := m.opts.Now().Sub(start).Round(time.Second).String()
	if err == nil {
		s.state, s.preview, s.holders = StateReady, &st.preview, st.holders
		m.log.Info("backup restore: backup checked", "id", s.id, "source", s.source, "size", s.total, "duration", took)
		return
	}
	code := Code(err)
	if code == CodeFailed {
		m.log.Error("backup restore: checking the backup failed", "id", s.id, "err", err)
	} else {
		m.log.Info("backup restore: backup refused", "id", s.id, "code", code, "duration", took)
	}
	_ = os.RemoveAll(stagedDir)
	if s.source == SourceUpload && (code == CodeNoIdentityMatch || code == CodeInvalidIdentity) {
		// The upload stays for another identity.
		s.state, s.code = StateUploaded, code
		return
	}
	if err := os.RemoveAll(dir); err != nil {
		m.log.Warn("backup restore: removing the session failed", "id", s.id, "err", err)
	}
	s.state, s.code, s.preview, s.holders = StateFailed, code, nil, nil
}

// stage extracts and checks the backup and inspects the copy.
func (m *Manager) stage(ctx context.Context, s *session, path, stagedDir string, ids []age.Identity) (staged, backup.Manifest, error) {
	if err := os.RemoveAll(stagedDir); err != nil {
		return staged{}, backup.Manifest{}, err
	}
	if err := os.Mkdir(stagedDir, 0o700); err != nil {
		return staged{}, backup.Manifest{}, err
	}
	if s.source == SourceLocal {
		if _, err := backup.SumFile(path); err != nil {
			return staged{}, backup.Manifest{}, err
		}
	}
	progress := func(n int64) {
		m.mu.Lock()
		s.done = n
		m.mu.Unlock()
	}
	man, _, err := Extract(ctx, path, ids, stagedDir, func(string) bool { return true }, func(man backup.Manifest) error {
		if man.Kind != backup.KindCore {
			return errNotCore
		}
		if man.SchemaVersion > store.Latest() {
			return fmt.Errorf("%w: schema version %d, this core knows up to %d", store.ErrSchemaTooNew, man.SchemaVersion, store.Latest())
		}
		return nil
	}, progress)
	if err != nil {
		return staged{}, man, err
	}
	schema, err := CheckCoreCopy(ctx, stagedDir)
	if err != nil {
		return staged{}, man, err
	}
	for _, f := range []string{"core.db", auth.KeyFile} {
		if fi, err := os.Lstat(filepath.Join(stagedDir, f)); err != nil || !fi.Mode().IsRegular() {
			return staged{}, man, fmt.Errorf("%w: the backup holds no %s", backup.ErrCorrupt, f)
		}
	}
	if s.source == SourceUpload {
		if err := os.Remove(path); err != nil {
			return staged{}, man, err
		}
	}
	st, err := m.inspect(ctx, stagedDir, man, schema)
	return st, man, err
}

// Code is the code of an error of the manager.
func Code(err error) string {
	switch {
	case err == nil:
		return ""
	case errors.Is(err, ErrBusy):
		return CodeBusy
	case errors.Is(err, ErrNoSpace), errors.Is(err, syscall.ENOSPC):
		return CodeNoSpace
	case errors.Is(err, ErrTooLarge):
		return CodeTooLarge
	case errors.Is(err, ErrIncomplete), errors.Is(err, errCanceled), errors.Is(err, context.Canceled):
		return CodeIncomplete
	case errors.Is(err, ErrInvalidName):
		return CodeInvalidName
	case errors.Is(err, ErrNotReady):
		return CodeNotReady
	case errors.Is(err, ErrNotFound):
		return CodeNotFound
	case errors.Is(err, ErrNobodySignIn):
		return CodeNobodyCanSignIn
	case errors.Is(err, ErrClubName):
		return CodeClubNameMismatch
	case errors.Is(err, backup.ErrWrongIdentity):
		return CodeNoIdentityMatch
	case errors.Is(err, backup.ErrUsage):
		return CodeInvalidIdentity
	case errors.Is(err, errNotCore):
		return CodeNotCore
	case errors.Is(err, store.ErrSchemaTooNew):
		return CodeSchemaTooNew
	case errors.Is(err, errOtherInstallation):
		return CodeOtherInstallation
	case errors.Is(err, backup.ErrCorrupt), errors.Is(err, store.ErrIntegrity):
		return CodeCorrupt
	case errors.Is(err, errInvalidRequest):
		return "invalid_request"
	}
	return CodeFailed
}

// Apply asks vos-upgrade to restore the ready session id, for the account
// by with a fresh confirmation (the handler checks it): first
// ActionRequested, then request.json. With a backup of another
// installation that names its club, clubName must be that name, and this
// core must still be unused. m.mu is not held while the audit entry and
// the file are written; the state requested keeps others out meanwhile.
func (m *Manager) Apply(ctx context.Context, by string, id, clubName string) error {
	if m.opts.Busy(ctx) {
		return ErrBusy
	}
	m.mu.Lock()
	s := m.s
	var err error
	switch {
	case s == nil || s.id != id:
		err = ErrNotFound
	case s.state == StateFailed && s.code == CodeOtherInstallation:
		err = errOtherInstallation
	case s.state != StateReady || s.preview == nil:
		err = ErrNotReady
	case !s.preview.CanSignIn:
		err = ErrNobodySignIn
	case s.preview.ClubNameRequired && !sameName(clubName, s.preview.ClubName):
		err = ErrClubName
	case m.restoreUnderWay():
		err = ErrBusy
	}
	if err != nil {
		m.mu.Unlock()
		return err
	}
	s.state, s.code = StateRequested, ""
	p, source := *s.preview, s.source
	m.mu.Unlock()

	err = m.submit(ctx, by, id, source, p)
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.s != s {
		return ErrNotFound
	}
	switch {
	case errors.Is(err, errOtherInstallation):
		// Someone set this core up since the check.
		if rerr := os.RemoveAll(m.dir(s.id)); rerr != nil {
			m.log.Warn("backup restore: removing the session failed", "id", s.id, "err", rerr)
		}
		s.state, s.code, s.preview, s.holders = StateFailed, CodeOtherInstallation, nil, nil
		return err
	case err != nil:
		s.state = StateReady
		return err
	}
	s.touched = m.opts.Now()
	m.log.InfoContext(ctx, "backup restore requested; vos-upgrade takes over", "id", id)
	m.wg.Go(func() { m.watch(s) })
	return nil
}

// submit checks once more that a backup of another installation meets an
// unused core, records ActionRequested and writes request.json.
func (m *Manager) submit(ctx context.Context, by, id, source string, p Preview) error {
	if !p.SameInstallation {
		used, err := m.coreInUse(ctx)
		if err != nil {
			return err
		}
		if used {
			return errOtherInstallation
		}
	}
	target := audit.Target{Type: TargetType, ID: id}
	if _, err := m.opts.Audit.Append(ctx, audit.Entry{Actor: audit.Actor{Type: audit.ActorUser, ID: by}, Action: ActionRequested, Target: target,
		Details: map[string]string{"source": source, "created_at": p.CreatedAt.Format(time.RFC3339),
			"schema_version": strconv.Itoa(p.SchemaVersion), "same_installation": strconv.FormatBool(p.SameInstallation)}}); err != nil {
		return fmt.Errorf("backuprestore: record the request: %w", err)
	}
	data, err := json.Marshal(restoreproto.Request{V: restoreproto.Version, ID: id, Account: by})
	if err == nil {
		err = writeAtomic(m.request(), data)
	}
	if err != nil {
		_ = m.recordResult(context.WithoutCancel(ctx), restoreproto.Result{ID: id, Outcome: restoreproto.OutcomeRefused,
			Code: restoreproto.CodeRequestFailed, Step: restoreproto.StepRequest, Replays: -1})
		return fmt.Errorf("backuprestore: write the request: %w", err)
	}
	return nil
}

// sameName compares names of clubs as a person types them.
func sameName(typed, name string) bool {
	norm := func(s string) string { return strings.Join(strings.Fields(s), " ") }
	return name != "" && strings.EqualFold(norm(typed), norm(name))
}

// watch waits for vos-upgrade to take request.json. Nobody takes it within
// TakeTimeout (development, or the path unit is off): the core removes it,
// records not_taken, and the session is ready again.
func (m *Manager) watch(s *session) {
	deadline := time.NewTimer(m.opts.TakeTimeout)
	defer deadline.Stop()
	tick := time.NewTicker(m.opts.Poll)
	defer tick.Stop()
	for {
		select {
		case <-m.base.Done():
			return
		case <-tick.C:
			if _, err := os.Lstat(m.request()); errors.Is(err, fs.ErrNotExist) {
				m.setRunning(s)
				return
			}
		case <-deadline.C:
			if err := os.Remove(m.request()); err != nil && !errors.Is(err, fs.ErrNotExist) {
				m.log.Warn("backup restore: removing request.json failed", "id", s.id, "err", err)
			}
			if st, ok := m.runState(); ok && st.ID == s.id {
				m.setRunning(s)
				return
			}
			m.log.Warn("backup restore: vos-upgrade did not take the request; removed it", "id", s.id)
			m.recordResult(m.base, restoreproto.Result{ID: s.id, Outcome: restoreproto.OutcomeRefused,
				Code: restoreproto.CodeNotTaken, Step: restoreproto.StepRequest, Replays: -1})
			m.mu.Lock()
			if m.s == s {
				s.state, s.code, s.touched = StateReady, restoreproto.CodeNotTaken, m.opts.Now()
			}
			m.mu.Unlock()
			return
		}
	}
}

func (m *Manager) setRunning(s *session) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.s == s && s.state == StateRequested {
		s.state, s.touched = StateRunning, m.opts.Now()
	}
}

// runState returns state.json of vos-upgrade restore, if any.
func (m *Manager) runState() (restoreproto.State, bool) {
	var st restoreproto.State
	data, err := readFile(m.statePath(updateproto.StateFile), restoreproto.MaxRequest)
	if err != nil || json.Unmarshal(data, &st) != nil || !restoreproto.ValidID(st.ID) {
		return st, false
	}
	return st, true
}

var (
	codePattern = regexp.MustCompile(`^[a-z_]{0,32}$`)
	outcomes    = map[string]bool{restoreproto.OutcomeRestored: true, restoreproto.OutcomeRefused: true,
		restoreproto.OutcomeRolledBack: true, restoreproto.OutcomeRollbackFailed: true}
)

// readResult reads result.json of vos-upgrade restore.
func (m *Manager) readResult() (restoreproto.Result, error) {
	var r restoreproto.Result
	data, err := readFile(m.statePath(updateproto.ResultFile), restoreproto.MaxRequest)
	if err != nil {
		return r, err
	}
	if err := json.Unmarshal(data, &r); err != nil {
		return r, fmt.Errorf("backuprestore: result.json: %w", err)
	}
	if !restoreproto.ValidID(r.ID) || !outcomes[r.Outcome] || !codePattern.MatchString(r.Code) || !codePattern.MatchString(r.Step) || r.Replays < -1 {
		return r, errors.New("backuprestore: result.json is not a result")
	}
	return r, nil
}

// Ingest records result.json as ActionResult in the audit log of the data
// in place now, once for each restore and result. An unchanged
// result.json costs one stat, no query.
func (m *Manager) Ingest(ctx context.Context) error {
	m.ingestMu.Lock()
	defer m.ingestMu.Unlock()
	fi, err := os.Stat(m.statePath(updateproto.ResultFile))
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	stamp := fileStamp{mod: fi.ModTime(), size: fi.Size()}
	if stamp == m.ingested {
		return nil
	}
	r, err := m.readResult()
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if err := m.recordResult(ctx, r); err != nil {
		return err
	}
	m.ingested = stamp
	return nil
}

// recordResult appends ActionResult for r unless the log has it.
func (m *Manager) recordResult(ctx context.Context, r restoreproto.Result) error {
	target := audit.Target{Type: TargetType, ID: r.ID}
	seen, err := m.opts.Audit.List(ctx, audit.Filter{Action: ActionResult, TargetType: TargetType, TargetID: r.ID, Limit: 20})
	if err != nil {
		return err
	}
	for _, rec := range seen {
		if rec.Details["outcome"] == r.Outcome && rec.Details["code"] == r.Code {
			return nil
		}
	}
	if _, err := m.opts.Audit.Append(ctx, audit.Entry{Actor: audit.Actor{Type: audit.ActorSystem, ID: "vos-upgrade"}, Action: ActionResult, Target: target,
		Details: map[string]string{"outcome": r.Outcome, "code": r.Code, "step": r.Step, "replays": strconv.Itoa(r.Replays)}}); err != nil {
		m.log.ErrorContext(ctx, "backup restore: recording the result failed", "id", r.ID, "err", err)
		return err
	}
	m.log.InfoContext(ctx, "backup restore ended", "id", r.ID, "outcome", r.Outcome, "code", r.Code, "step", r.Step)
	return nil
}

// readLog returns the log of vos-upgrade restore for id, or "".
func (m *Manager) readLog(id string) string {
	data, err := readFile(filepath.Join(m.opts.StateDir, updateproto.LogDir, id+".log"), updateproto.MaxLog)
	if err != nil {
		return ""
	}
	return string(data)
}

// PurgeBeforeRestore deletes the directories before-restore-<time> in
// data_dir older than restoreproto.BeforeRestoreDays, from restores in
// the browser and on the command line; they hold the replaced data. While
// a restore is under way, nothing goes: its rollback may need one.
func (m *Manager) PurgeBeforeRestore(ctx context.Context) (int, error) {
	if m.restoreUnderWay() {
		return 0, nil
	}
	entries, err := os.ReadDir(m.opts.DataDir)
	if err != nil {
		return 0, err
	}
	limit := m.opts.Now().Add(-restoreproto.BeforeRestoreDays * 24 * time.Hour)
	n := 0
	var errs []error
	for _, e := range entries {
		name := e.Name()
		if !e.IsDir() || !strings.HasPrefix(name, restoreproto.BeforeRestorePrefix) {
			continue
		}
		at, ok := stampOf(strings.TrimPrefix(name, restoreproto.BeforeRestorePrefix))
		if !ok {
			info, err := e.Info()
			if err != nil {
				continue
			}
			at = info.ModTime()
		}
		if !at.Before(limit) {
			continue
		}
		if err := os.RemoveAll(filepath.Join(m.opts.DataDir, name)); err != nil {
			errs = append(errs, err)
			continue
		}
		n++
		m.log.InfoContext(ctx, "backup restore: deleted the data from before a restore", "dir", name)
	}
	return n, errors.Join(errs...)
}

// stampOf reads the time at the start of a directory name, as
// 20060102T150405Z.
func stampOf(s string) (time.Time, bool) {
	const layout = "20060102T150405Z"
	if len(s) < len(layout) {
		return time.Time{}, false
	}
	t, err := time.Parse(layout, s[:len(layout)])
	return t, err == nil
}

// readFile reads a regular file of at most limit bytes.
func readFile(path string, limit int64) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if !fi.Mode().IsRegular() || fi.Size() > limit {
		return nil, fmt.Errorf("%s is no regular file of at most %d bytes", path, limit)
	}
	return io.ReadAll(io.LimitReader(f, limit))
}

// writeJSON writes v to path with mode 0600.
func writeJSON(path string, v any) error {
	data, err := json.Marshal(v)
	if err != nil {
		return err
	}
	return writeAtomic(path, data)
}

// writeAtomic writes path (0600) through a temporary file in its
// directory: the path unit starts vos-upgrade when request.json appears.
func writeAtomic(path string, data []byte) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+".*")
	if err != nil {
		return err
	}
	_, err = tmp.Write(data)
	if err == nil {
		err = tmp.Chmod(0o600)
	}
	if err == nil {
		err = tmp.Sync()
	}
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Rename(tmp.Name(), path)
	}
	if err != nil {
		_ = os.Remove(tmp.Name())
	}
	return err
}
