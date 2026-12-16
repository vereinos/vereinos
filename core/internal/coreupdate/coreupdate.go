// Package coreupdate is the part of the core in an update of the core
// (docs/installation.md, "Update"): it downloads the signed releases of
// the target and of the installed version without any rights, checks the
// signature for a quick answer and hands the update to the root service
// vos-upgrade through request.json. vos-upgrade checks again, installs and
// goes back if the new core does not become healthy; the core takes its
// result.json into the table core_updates and the audit log.
package coreupdate

import (
	"bytes"
	"cmp"
	"context"
	"crypto/rand"
	"database/sql"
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
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/vereinos/vereinos/core/internal/audit"
	"github.com/vereinos/vereinos/core/internal/sshsig"
	"github.com/vereinos/vereinos/core/internal/store"
	"github.com/vereinos/vereinos/core/internal/updateproto"
)

// Audit actions; the target is "core_update/<id>".
const (
	ActionRequest  = "core_update.request"
	ActionFinished = "core_update.finished"
	// ActionAck: a person confirmed the result (Ack).
	ActionAck = "core_update.ack"
	// ActionRolledBack is recorded by vos-core update restore-snapshot.
	ActionRolledBack = "core_update.rolled_back"
	TargetType       = "core_update"
)

// Phases of Status.
const (
	PhaseNone        = ""
	PhaseDownloading = "downloading"
	PhaseRequested   = "requested"
	PhaseRunning     = "running"
	PhaseFinished    = "finished"
)

// Codes the core sets itself: the files of a release could not be
// fetched, and a request whose download or result got lost.
const (
	CodeReleaseUnavailable = "release_unavailable"
	StepDownload           = "download"
)

var (
	// ErrUpdaterMissing means this installation has no vos-upgrade
	// (development, Windows) or does not use the data directory of the
	// package.
	ErrUpdaterMissing = errors.New("coreupdate: vos-upgrade is not installed")
	// ErrRunning means an update is downloading, requested or running.
	ErrRunning = errors.New("coreupdate: an update of the core is running")
	// ErrReleaseUnavailable means a file of a release could not be
	// fetched or is not the one SHA256SUMS names.
	ErrReleaseUnavailable = errors.New("coreupdate: release unavailable")
	// ErrSignature means SHA256SUMS of a release is not signed by a key of
	// the installed allowed_signers.
	ErrSignature = errors.New("coreupdate: signature invalid")
	// ErrNotFound means there is no finished update with that ID.
	ErrNotFound = errors.New("coreupdate: no such update")
)

// staleState is how old a state.json of this boot may be before the core
// stops waiting for its result: the time limit of the service and a bit.
const staleState = 3*time.Hour + 10*time.Minute

// Auditor records an entry in the audit log in a transaction; *audit.Log
// is one.
type Auditor interface {
	AppendTx(ctx context.Context, tx *sql.Tx, e audit.Entry) (int64, error)
}

// Options configures New.
type Options struct {
	Store *store.Store
	Audit Auditor
	// DataDir is data_dir; the update needs the one of the package.
	DataDir string
	// StateDir, Updater, Signers and Recipients default to the paths of
	// the package.
	StateDir, Updater, Signers, Recipients string
	// ReleaseURL is release_url of the configuration; empty means no
	// update can be fetched.
	ReleaseURL string
	// Arch is the Debian architecture (runtime.GOARCH).
	Arch string
	// Fetch downloads a file; nil means over https with time limits.
	Fetch Fetcher
	// Now nil means time.Now; BootID nil reads the boot ID of Linux.
	Now    func() time.Time
	BootID func() string
	// PackageDataDir is the data directory vos-upgrade uses; empty means
	// updateproto.PackageDataDir (tests set their own).
	PackageDataDir string
	Logger         *slog.Logger
}

// Manager asks for updates of the core and tells their state.
type Manager struct {
	opts Options
	log  *slog.Logger
	base context.Context
	stop context.CancelFunc
	wg   sync.WaitGroup

	mu          sync.Mutex
	downloading string
}

// New returns a manager; it does no I/O.
func New(opts Options) (*Manager, error) {
	switch {
	case opts.Store == nil:
		return nil, errors.New("coreupdate: needs the store")
	case opts.Audit == nil:
		return nil, errors.New("coreupdate: needs the audit log")
	case opts.DataDir == "":
		return nil, errors.New("coreupdate: needs data_dir")
	}
	opts.StateDir = cmp.Or(opts.StateDir, updateproto.StateDir)
	opts.Updater = cmp.Or(opts.Updater, updateproto.Updater)
	opts.Signers = cmp.Or(opts.Signers, updateproto.AllowedSigners)
	opts.Recipients = cmp.Or(opts.Recipients, "/etc/vereinos/backup-recipients.txt")
	opts.ReleaseURL = strings.TrimRight(opts.ReleaseURL, "/")
	opts.PackageDataDir = cmp.Or(opts.PackageDataDir, updateproto.PackageDataDir)
	if opts.Now == nil {
		opts.Now = time.Now
	}
	if opts.BootID == nil {
		opts.BootID = bootID
	}
	if opts.Fetch == nil {
		opts.Fetch = HTTPSFetcher(nil)
	}
	base, stop := context.WithCancel(context.Background())
	return &Manager{opts: opts, log: cmp.Or(opts.Logger, slog.Default()), base: base, stop: stop}, nil
}

// Close stops a download and waits for it.
func (m *Manager) Close() {
	m.stop()
	m.wg.Wait()
}

func bootID() string {
	b, err := os.ReadFile("/proc/sys/kernel/random/boot_id")
	if err != nil || len(b) > 64 {
		return ""
	}
	return strings.TrimSpace(string(b))
}

func (m *Manager) dir(parts ...string) string {
	return filepath.Join(append([]string{m.opts.DataDir, updateproto.RequestDir}, parts...)...)
}

func (m *Manager) statePath(name string) string { return filepath.Join(m.opts.StateDir, name) }

// Available reports whether vos-upgrade is installed and the core uses the
// data directory of the package, where vos-upgrade looks.
func (m *Manager) Available() bool {
	fi, err := os.Stat(m.opts.Updater)
	if err != nil || !fi.Mode().IsRegular() || fi.Mode().Perm()&0o111 == 0 {
		return false
	}
	return filepath.Clean(m.opts.DataDir) == filepath.Clean(m.opts.PackageDataDir)
}

// Request asks for the update from to, as by: it fetches SHA256SUMS of
// both releases and checks their signatures before it answers, records
// the request and downloads the packages in the background; then
// vos-upgrade takes over. It returns the ID of the update.
func (m *Manager) Request(ctx context.Context, by audit.Actor, from, to string) (string, error) {
	if !m.Available() {
		return "", ErrUpdaterMissing
	}
	if m.opts.ReleaseURL == "" || !updateproto.ValidVersion(from) || !updateproto.ValidVersion(to) || updateproto.CompareVersions(to, from) <= 0 {
		return "", fmt.Errorf("%w: %s -> %s is no update", ErrReleaseUnavailable, from, to)
	}
	st, err := m.Status(ctx)
	if err != nil {
		return "", err
	}
	if st.Busy() {
		return "", ErrRunning
	}
	signers, err := m.signers()
	if err != nil {
		return "", err
	}
	// Small files first, for a quick answer; the packages follow.
	var releases [2]release
	for i, v := range []string{to, from} {
		r, err := m.fetchSums(ctx, v, signers)
		if err != nil {
			return "", err
		}
		releases[i] = r
	}
	id, err := newID()
	if err != nil {
		return "", err
	}
	m.mu.Lock()
	if m.downloading != "" {
		m.mu.Unlock()
		return "", ErrRunning
	}
	m.downloading = id
	m.mu.Unlock()
	now := m.opts.Now().UTC().Format(time.RFC3339)
	err = m.opts.Store.Tx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `INSERT INTO core_updates (id, from_version, to_version, requested_at) VALUES (?, ?, ?, ?)`,
			id, from, to, now); err != nil {
			return err
		}
		_, err := m.opts.Audit.AppendTx(ctx, tx, audit.Entry{Actor: by, Action: ActionRequest,
			Target: audit.Target{Type: TargetType, ID: id}, Details: map[string]string{"from": from, "to": to}})
		return err
	})
	if err != nil {
		m.setDownloading("")
		return "", fmt.Errorf("coreupdate: record the request: %w", err)
	}
	m.log.InfoContext(ctx, "core update requested; downloading the packages", "id", id, "from", from, "to", to)
	m.wg.Go(func() { m.download(id, from, to, releases) })
	return id, nil
}

func (m *Manager) setDownloading(id string) {
	m.mu.Lock()
	m.downloading = id
	m.mu.Unlock()
}

func newID() (string, error) {
	var b [8]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(b[:]), nil
}

func (m *Manager) signers() ([]sshsig.Signer, error) {
	data, err := readFile(m.opts.Signers, sshsig.MaxSignersFile)
	if err != nil {
		return nil, fmt.Errorf("%w: allowed_signers: %v", ErrSignature, err)
	}
	signers, _ := sshsig.ParseAllowedSigners(data)
	if len(signers) == 0 {
		return nil, fmt.Errorf("%w: allowed_signers has no usable key", ErrSignature)
	}
	return signers, nil
}

// release is SHA256SUMS of a version with its signature and the checksum
// of the package.
type release struct {
	version   string
	sums, sig []byte
	sha256    string
}

// fetchSums fetches SHA256SUMS and its signature of version and checks
// them: signed by a key of allowed_signers, with one line for the package.
func (m *Manager) fetchSums(ctx context.Context, version string, signers []sshsig.Signer) (release, error) {
	r := release{version: version}
	var err error
	if r.sums, err = m.fetchSmall(ctx, version, updateproto.SumsFile, updateproto.MaxSums); err != nil {
		return r, err
	}
	if r.sig, err = m.fetchSmall(ctx, version, updateproto.SigFile, updateproto.MaxSig); err != nil {
		return r, err
	}
	if _, err := sshsig.Verify(signers, updateproto.Principal, updateproto.Namespace, r.sums, r.sig); err != nil {
		return r, fmt.Errorf("%w: release %s: %v", ErrSignature, version, err)
	}
	if r.sha256, err = updateproto.SumOf(r.sums, updateproto.DebName(version, m.opts.Arch)); err != nil {
		return r, fmt.Errorf("%w: release %s has no package for %s", ErrReleaseUnavailable, version, m.opts.Arch)
	}
	return r, nil
}

func (m *Manager) fetchSmall(ctx context.Context, version, name string, limit int64) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	var b bytes.Buffer
	if _, err := m.opts.Fetch(ctx, m.url(version, name), &b, limit); err != nil {
		return nil, fmt.Errorf("%w: %s of %s: %v", ErrReleaseUnavailable, name, version, err)
	}
	return b.Bytes(), nil
}

func (m *Manager) url(version, name string) string {
	return m.opts.ReleaseURL + "/v" + version + "/" + name
}

// download fetches both packages into core-update/<version>/, checks them
// against SHA256SUMS and writes request.json. A failure ends the update
// as refused.
func (m *Manager) download(id, from, to string, releases [2]release) {
	defer m.setDownloading("")
	ctx := m.base
	code, err := m.prepareFiles(ctx, releases)
	if err == nil {
		if err = m.writeRequest(updateproto.Request{ID: id, From: from, To: to, Arch: m.opts.Arch}); err != nil {
			code = updateproto.CodeNoSpace
		}
	}
	if err != nil {
		m.log.Warn("core update: the download failed; nothing was changed", "id", id, "code", code, "err", err)
		m.removeDownloads()
		if ferr := m.record(context.WithoutCancel(ctx), updateproto.Result{ID: id, From: from, To: to,
			Outcome: updateproto.OutcomeRefused, Code: code, Step: StepDownload, Replays: -1,
			FinishedAt: m.opts.Now().UTC().Format(time.RFC3339)}); ferr != nil {
			m.log.Error("core update: recording the failed download failed", "id", id, "err", ferr)
		}
		return
	}
	m.log.Info("core update: packages downloaded; vos-upgrade takes over", "id", id)
}

// prepareFiles writes the files of both releases below core-update/; the
// directories of other versions go.
func (m *Manager) prepareFiles(ctx context.Context, releases [2]release) (string, error) {
	if err := os.MkdirAll(m.dir(), 0o700); err != nil {
		return updateproto.CodeNoSpace, err
	}
	m.removeDownloads()
	for _, r := range releases {
		dir := m.dir(r.version)
		if err := os.Mkdir(dir, 0o700); err != nil {
			return updateproto.CodeNoSpace, err
		}
		if err := writeAtomic(filepath.Join(dir, updateproto.SumsFile), r.sums, 0o600); err != nil {
			return updateproto.CodeNoSpace, err
		}
		if err := writeAtomic(filepath.Join(dir, updateproto.SigFile), r.sig, 0o600); err != nil {
			return updateproto.CodeNoSpace, err
		}
		if code, err := m.fetchDeb(ctx, r, filepath.Join(dir, updateproto.DebName(r.version, m.opts.Arch))); err != nil {
			return code, err
		}
	}
	return "", nil
}

// fetchDeb downloads the package of r to path and checks its SHA-256.
func (m *Manager) fetchDeb(ctx context.Context, r release, path string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Minute)
	defer cancel()
	f, err := os.CreateTemp(filepath.Dir(path), ".deb-*")
	if err != nil {
		return updateproto.CodeNoSpace, err
	}
	defer func() { _ = os.Remove(f.Name()) }()
	sum, err := m.opts.Fetch(ctx, m.url(r.version, filepath.Base(path)), f, updateproto.MaxDeb)
	if cerr := f.Close(); err == nil && cerr != nil {
		return updateproto.CodeNoSpace, cerr
	}
	if err != nil {
		return CodeReleaseUnavailable, err
	}
	if sum != r.sha256 {
		return updateproto.CodeChecksumMismatch, fmt.Errorf("%s does not match SHA256SUMS", filepath.Base(path))
	}
	return "", os.Rename(f.Name(), path)
}

// writeRequest writes request.json at once (rename): the path unit starts
// vos-upgrade when it appears.
func (m *Manager) writeRequest(r updateproto.Request) error {
	data, err := json.Marshal(r)
	if err != nil {
		return err
	}
	return writeAtomic(m.dir(updateproto.RequestFile), data, 0o600)
}

// removeDownloads removes the directories of downloaded releases.
func (m *Manager) removeDownloads() {
	entries, err := os.ReadDir(m.dir())
	if err != nil {
		return
	}
	for _, e := range entries {
		if e.IsDir() && updateproto.ValidVersion(e.Name()) {
			if err := os.RemoveAll(m.dir(e.Name())); err != nil {
				m.log.Warn("core update: removing a downloaded release failed", "version", e.Name(), "err", err)
			}
		}
	}
}

// WriteStarted writes started.json with version: the core runs, its
// migrations are done and it listens. vos-upgrade waits for it.
func (m *Manager) WriteStarted(version string) error {
	if err := os.MkdirAll(m.dir(), 0o700); err != nil {
		return err
	}
	data, err := json.Marshal(updateproto.Started{Version: version, StartedAt: m.opts.Now().UTC().Format(time.RFC3339)})
	if err != nil {
		return err
	}
	return writeAtomic(m.dir(updateproto.StartedFile), data, 0o600)
}

// Update is a row of core_updates.
type Update struct {
	ID             string `json:"id"`
	From           string `json:"from"`
	To             string `json:"to"`
	Outcome        string `json:"outcome"`
	Code           string `json:"code"`
	Step           string `json:"step"`
	Replays        int    `json:"replays"`
	RequestedAt    string `json:"requested_at"`
	FinishedAt     string `json:"finished_at"`
	AcknowledgedAt string `json:"acknowledged_at"`
}

// Status is the state of the last update.
type Status struct {
	Phase string
	// Step is the phase of vos-upgrade while it runs.
	Step   string
	Update *Update
	// Log is the log of vos-upgrade of a finished update.
	Log string
	// NoBackupRecipients means preinst will not back up before the update.
	NoBackupRecipients bool
	// Available is false without vos-upgrade.
	Available bool
	// Source is release_url: the releases come from <Source>/v<version>/.
	Source string
}

// Busy reports whether an update is under way.
func (s Status) Busy() bool {
	return s.Phase == PhaseDownloading || s.Phase == PhaseRequested || s.Phase == PhaseRunning
}

// Status returns the state of the last update. It takes a new
// result.json over first, and ends an update whose download or result got
// lost (a restart of the core during the download, vos-upgrade killed
// before it changed anything) as refused, interrupted.
func (m *Manager) Status(ctx context.Context) (Status, error) {
	st := Status{Available: m.Available(), NoBackupRecipients: !hasContent(m.opts.Recipients), Source: m.opts.ReleaseURL}
	if err := m.Ingest(ctx); err != nil {
		m.log.WarnContext(ctx, "core update: taking over result.json failed", "err", err)
	}
	u, err := m.latest(ctx)
	if err != nil || u == nil {
		return st, err
	}
	st.Update = u
	if u.Outcome != "" {
		st.Phase = PhaseFinished
		st.Log = m.readLog(u.ID)
		return st, nil
	}
	// Read in the order the files follow each other (download, request,
	// state, result), so an update is never seen between two of them.
	m.mu.Lock()
	downloading := m.downloading == u.ID
	m.mu.Unlock()
	switch {
	case downloading:
		st.Phase = PhaseDownloading
		return st, nil
	case exists(m.dir(updateproto.RequestFile)):
		st.Phase = PhaseRequested
		return st, nil
	}
	if s, ok := m.runningState(); ok && s.ID == u.ID {
		st.Phase, st.Step = PhaseRunning, s.Phase
		return st, nil
	}
	if err := m.Ingest(ctx); err != nil {
		return st, err
	}
	if u2, err := m.latest(ctx); err == nil && u2 != nil && u2.ID == u.ID && u2.Outcome != "" {
		st.Update, st.Phase, st.Log = u2, PhaseFinished, m.readLog(u2.ID)
		return st, nil
	}
	m.log.WarnContext(ctx, "core update: neither a download, request.json, a run of vos-upgrade nor a result; the update ended", "id", u.ID)
	r := updateproto.Result{ID: u.ID, From: u.From, To: u.To, Outcome: updateproto.OutcomeRefused, Code: updateproto.CodeInterrupted,
		Step: StepDownload, Replays: -1, FinishedAt: m.opts.Now().UTC().Format(time.RFC3339)}
	if err := m.record(ctx, r); err != nil {
		return st, err
	}
	u2, err := m.latest(ctx)
	if err == nil && u2 != nil {
		st.Update = u2
	}
	st.Phase = PhaseFinished
	return st, err
}

// runningState returns state.json while vos-upgrade runs: inflight
// exists, or the state is of this boot and younger than the time limit of
// the service.
func (m *Manager) runningState() (updateproto.State, bool) {
	var s updateproto.State
	data, err := readFile(m.statePath(updateproto.StateFile), updateproto.MaxRequest)
	if err != nil || json.Unmarshal(data, &s) != nil || !updateproto.ValidID(s.ID) {
		return s, false
	}
	if exists(m.statePath(updateproto.InflightFile)) {
		return s, true
	}
	// vos-core.service hides /proc/sys (ProcSubset=pid): without its own
	// boot ID the core goes by the age of the state alone.
	if own := m.opts.BootID(); own != "" && s.BootID != "" && s.BootID != own {
		return s, false
	}
	at, err := time.Parse(time.RFC3339, s.UpdatedAt)
	return s, err == nil && m.opts.Now().Sub(at) < staleState
}

var (
	codePattern = regexp.MustCompile(`^[a-z_]{0,32}$`)
	outcomes    = map[string]bool{updateproto.OutcomeUpdated: true, updateproto.OutcomeRefused: true,
		updateproto.OutcomeRolledBack: true, updateproto.OutcomeRollbackFailed: true}
)

// Ingest takes result.json of vos-upgrade into core_updates, once: an
// update that ends gets its outcome and core_update.finished.
func (m *Manager) Ingest(ctx context.Context) error {
	data, err := readFile(m.statePath(updateproto.ResultFile), updateproto.MaxRequest)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	var r updateproto.Result
	if err := json.Unmarshal(data, &r); err != nil {
		return fmt.Errorf("coreupdate: result.json: %w", err)
	}
	if !updateproto.ValidID(r.ID) {
		return nil
	}
	if !outcomes[r.Outcome] || !codePattern.MatchString(r.Code) || !codePattern.MatchString(r.Step) || r.Replays < -1 ||
		(r.From != "" && !updateproto.ValidVersion(r.From)) || (r.To != "" && !updateproto.ValidVersion(r.To)) {
		return errors.New("coreupdate: result.json is not a result")
	}
	if _, err := time.Parse(time.RFC3339, r.FinishedAt); err != nil {
		r.FinishedAt = m.opts.Now().UTC().Format(time.RFC3339)
	}
	return m.record(ctx, r)
}

// record ends update r.ID with its result, unless it has one: in
// core_updates (a row the core does not know, e.g. after a rollback to a
// snapshot without it, is added) and with core_update.finished.
func (m *Manager) record(ctx context.Context, r updateproto.Result) error {
	ended := false
	err := m.opts.Store.Tx(ctx, func(tx *sql.Tx) error {
		var outcome string
		err := tx.QueryRowContext(ctx, `SELECT outcome FROM core_updates WHERE id = ?`, r.ID).Scan(&outcome)
		switch {
		case errors.Is(err, sql.ErrNoRows):
			requested := r.StartedAt
			if _, perr := time.Parse(time.RFC3339, requested); perr != nil {
				requested = r.FinishedAt
			}
			_, err = tx.ExecContext(ctx, `INSERT INTO core_updates (id, from_version, to_version, outcome, code, step, replays, requested_at, finished_at)
				VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`, r.ID, r.From, r.To, r.Outcome, r.Code, r.Step, r.Replays, requested, r.FinishedAt)
		case err != nil:
			// The query failed: err is returned below.
		case outcome != "":
			return nil
		default:
			_, err = tx.ExecContext(ctx, `UPDATE core_updates SET outcome = ?, code = ?, step = ?, replays = ?, finished_at = ? WHERE id = ?`,
				r.Outcome, r.Code, r.Step, r.Replays, r.FinishedAt, r.ID)
		}
		if err != nil {
			return err
		}
		ended = true
		_, err = m.opts.Audit.AppendTx(ctx, tx, audit.Entry{Actor: audit.Actor{Type: audit.ActorSystem, ID: "vos-upgrade"}, Action: ActionFinished,
			Target: audit.Target{Type: TargetType, ID: r.ID}, Details: map[string]string{"from": r.From, "to": r.To,
				"outcome": r.Outcome, "code": r.Code, "step": r.Step, "replays": strconv.Itoa(r.Replays)}})
		return err
	})
	if err != nil {
		return fmt.Errorf("coreupdate: record the result: %w", err)
	}
	if ended {
		m.log.InfoContext(ctx, "core update ended", "id", r.ID, "outcome", r.Outcome, "code", r.Code, "step", r.Step)
		if !exists(m.dir(updateproto.RequestFile)) && !exists(m.statePath(updateproto.StateFile)) {
			m.removeDownloads()
		}
	}
	return nil
}

// latest returns the newest row of core_updates, or nil.
func (m *Manager) latest(ctx context.Context) (*Update, error) {
	var u Update
	err := m.opts.Store.DB().QueryRowContext(ctx, `SELECT id, from_version, to_version, outcome, code, step, replays, requested_at, finished_at, acknowledged_at
		FROM core_updates ORDER BY requested_at DESC, rowid DESC LIMIT 1`).
		Scan(&u.ID, &u.From, &u.To, &u.Outcome, &u.Code, &u.Step, &u.Replays, &u.RequestedAt, &u.FinishedAt, &u.AcknowledgedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("coreupdate: %w", err)
	}
	return &u, nil
}

// Ack marks the finished update id as seen by by: the start page of the
// administration stops showing it. The first confirmation goes to the
// audit log; a second one changes nothing.
func (m *Manager) Ack(ctx context.Context, by audit.Actor, id string) error {
	if !updateproto.ValidID(id) {
		return ErrNotFound
	}
	now := m.opts.Now().UTC().Format(time.RFC3339)
	err := m.opts.Store.Tx(ctx, func(tx *sql.Tx) error {
		var outcome, acked string
		err := tx.QueryRowContext(ctx, `SELECT outcome, acknowledged_at FROM core_updates WHERE id = ?`, id).Scan(&outcome, &acked)
		if errors.Is(err, sql.ErrNoRows) || (err == nil && outcome == "") {
			return ErrNotFound
		}
		if err != nil || acked != "" {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE core_updates SET acknowledged_at = ? WHERE id = ?`, now, id); err != nil {
			return err
		}
		_, err = m.opts.Audit.AppendTx(ctx, tx, audit.Entry{Actor: by, Action: ActionAck,
			Target: audit.Target{Type: TargetType, ID: id}, Details: map[string]string{"outcome": outcome}})
		return err
	})
	if err != nil && !errors.Is(err, ErrNotFound) {
		return fmt.Errorf("coreupdate: confirm %s: %w", id, err)
	}
	return err
}

// readLog returns the log of vos-upgrade for update id, or "".
func (m *Manager) readLog(id string) string {
	data, err := readFile(filepath.Join(m.opts.StateDir, updateproto.LogDir, id+".log"), updateproto.MaxLog)
	if err != nil {
		return ""
	}
	return string(data)
}

// PurgeBeforeRollback deletes the directories before-rollback-<time> in
// data_dir older than updateproto.BeforeRollbackDays: they hold core.db
// of the version a rollback left (docs/datenschutz/verzeichnis.md).
func (m *Manager) PurgeBeforeRollback(ctx context.Context) (int, error) {
	entries, err := os.ReadDir(m.opts.DataDir)
	if err != nil {
		return 0, err
	}
	limit := m.opts.Now().Add(-updateproto.BeforeRollbackDays * 24 * time.Hour)
	n := 0
	var errs []error
	for _, e := range entries {
		name := e.Name()
		if !e.IsDir() || !strings.HasPrefix(name, updateproto.BeforeRollbackPrefix) {
			continue
		}
		at, ok := stampOf(strings.TrimPrefix(name, updateproto.BeforeRollbackPrefix))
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
		m.log.InfoContext(ctx, "core update: deleted the data from before a rollback", "dir", name)
	}
	return n, errors.Join(errs...)
}

// PurgeSnapshot deletes update-snapshot/ in data_dir, the copy of core.db
// before an update, when no update runs (no request.json, state.json or
// inflight) and the copy is older than updateproto.SnapshotDays.
// vos-upgrade deletes it when an update ends; it stays only after a
// failed rollback, for the work by hand, or after a power cut between the
// copy and inflight (docs/datenschutz/verzeichnis.md). It reports whether
// it deleted the copy.
func (m *Manager) PurgeSnapshot(ctx context.Context) (bool, error) {
	dir := filepath.Join(m.opts.DataDir, updateproto.SnapshotDir)
	fi, err := os.Lstat(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	for _, p := range []string{m.dir(updateproto.RequestFile), m.statePath(updateproto.StateFile), m.statePath(updateproto.InflightFile)} {
		// Also an error other than "missing" (the state directory not
		// readable) means wait: the copy may belong to a running update.
		if _, err := os.Lstat(p); !errors.Is(err, fs.ErrNotExist) {
			return false, nil
		}
	}
	at := fi.ModTime()
	var meta updateproto.SnapshotInfo
	if data, err := readFile(filepath.Join(dir, updateproto.SnapshotMeta), updateproto.MaxRequest); err == nil && json.Unmarshal(data, &meta) == nil {
		if t, err := time.Parse(time.RFC3339, meta.CreatedAt); err == nil {
			at = t
		}
	}
	if !at.Before(m.opts.Now().Add(-updateproto.SnapshotDays * 24 * time.Hour)) {
		return false, nil
	}
	if err := os.RemoveAll(dir); err != nil {
		return false, err
	}
	m.log.InfoContext(ctx, "core update: deleted the copy of core.db left by an update", "dir", updateproto.SnapshotDir)
	return true, nil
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

func exists(path string) bool {
	_, err := os.Lstat(path)
	return err == nil
}

func hasContent(path string) bool {
	fi, err := os.Stat(path)
	return err == nil && fi.Mode().IsRegular() && fi.Size() > 0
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

// writeAtomic writes path through a temporary file in its directory.
func writeAtomic(path string, data []byte, perm os.FileMode) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+".*")
	if err != nil {
		return err
	}
	_, err = tmp.Write(data)
	if err == nil {
		err = tmp.Chmod(perm)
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
