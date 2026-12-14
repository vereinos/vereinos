// Package config loads the vos-core settings from a JSON file and VOS_*
// environment variables and validates them before the server starts.
package config

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"net"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"sort"
	"strconv"
	"strings"
)

const (
	envPrefix    = "VOS_"
	envConfig    = "VOS_CONFIG"
	envAddr      = "VOS_ADDR"
	envDataDir   = "VOS_DATA_DIR"
	envLogLevel  = "VOS_LOG_LEVEL"
	envRetention = "VOS_MEMBER_RETENTION_YEARS"
	envPublicURL = "VOS_PUBLIC_URL"
	envProxies   = "VOS_TRUSTED_PROXIES"
	envTLS       = "VOS_TLS"
	envHTTPAddr  = "VOS_TLS_HTTP_ADDR"
	envHTTPSAddr = "VOS_TLS_HTTPS_ADDR"
	envACMEDir   = "VOS_ACME_DIRECTORY_URL"
	envQuota     = "VOS_INBOX_QUOTA_MB"
	envSocket    = "VOS_SUPERVISOR_SOCKET"
	envDevRelay  = "VOS_DEV_RELAY_PORTS"
	envRelease   = "VOS_RELEASE_URL"
	envRestore   = "VOS_RESTORE_UPLOAD_MAX_MB"
	// envBackupDir is read by vos-core backup create, not by the server;
	// it is known here so a backup timer's unit does not trigger a warning.
	envBackupDir = "VOS_BACKUP_DIR"

	maxFileSize = 1 << 20

	// maxRetentionYears bounds member_retention_years; see docs/mitglieder.md.
	maxRetentionYears = 10

	// maxInboxQuotaMB bounds inbox_quota_mb (1 TiB); see docs/postfach.md.
	maxInboxQuotaMB = 1 << 20

	// maxRestoreUploadMB bounds restore_upload_max_mb (4 GiB); see
	// docs/backup.md.
	maxRestoreUploadMB = 4096

	// maxSocketPath is the longest unix socket path that fits sun_path on
	// Linux and macOS.
	maxSocketPath = 103

	// DevRelayPairs is how many pairs of ports dev_relay_ports reserves:
	// the surface of a module on B+2k, its way back to the core on B+2k+1.
	DevRelayPairs   = 100
	minDevRelayBase = 1024
	maxDevRelayBase = 65536 - 2*DevRelayPairs
)

// TLS modes.
const (
	// TLSOff serves plain http on addr, for development and behind a
	// reverse proxy that terminates TLS.
	TLSOff = "off"
	// TLSACME serves http on tls_http_addr (ACME challenges and redirects)
	// and https on tls_https_addr with certificates from acme_directory_url.
	TLSACME = "acme"
)

// LetsEncryptURL is the ACME directory of Let's Encrypt (production);
// LetsEncryptStagingURL the one of its staging environment.
const (
	LetsEncryptURL        = "https://acme-v02.api.letsencrypt.org/directory"
	LetsEncryptStagingURL = "https://acme-staging-v02.api.letsencrypt.org/directory"
)

// DefaultReleaseURL is where the core downloads releases for an update of
// itself: <release_url>/v<version>/SHA256SUMS and so on.
const DefaultReleaseURL = "https://github.com/vereinos/vereinos/releases/download"

// defaultPath is a variable so tests can point it at a temporary directory.
var defaultPath = "/etc/vereinos/core.json"

// geteuid is a variable so tests can pretend to run as another user.
var geteuid = os.Geteuid

// Config holds the core settings. Precedence: defaults < file < environment.
type Config struct {
	Addr     string `json:"addr"`
	DataDir  string `json:"data_dir"`
	LogLevel string `json:"log_level"`
	// MemberRetentionYears is how many full calendar years after the year of
	// leaving a member is kept before the purge erases the row.
	MemberRetentionYears int `json:"member_retention_years"`
	// PublicURL is the address users open in the browser. WebAuthn origin,
	// relying party ID and the session cookie name derive from it.
	PublicURL string `json:"public_url"`
	// TrustedProxies lists the reverse proxies (IP addresses or CIDR
	// networks) whose X-Forwarded-For header is believed. Empty: none.
	TrustedProxies []string `json:"trusted_proxies"`
	// TLS is TLSOff or TLSACME (docs/tls.md).
	TLS string `json:"tls"`
	// TLSHTTPAddr and TLSHTTPSAddr are where the core listens with tls
	// "acme"; addr is not used then.
	TLSHTTPAddr  string `json:"tls_http_addr"`
	TLSHTTPSAddr string `json:"tls_https_addr"`
	// ACMEDirectoryURL is the ACME directory certificates come from.
	ACMEDirectoryURL string `json:"acme_directory_url"`
	// InboxQuotaMB limits all PDFs of the inbox together, in MiB.
	InboxQuotaMB int `json:"inbox_quota_mb"`
	// SupervisorSocket is the unix socket of vos-supervisor serve, which
	// tells the state of the modules; empty means not connected.
	SupervisorSocket string `json:"supervisor_socket"`
	// DevRelayPorts is the base B of the ports of the relays over TCP, for
	// development with Docker Desktop only (docs/supervisor.md); 0 is off.
	DevRelayPorts int `json:"dev_relay_ports"`
	// ReleaseURL is where an update of the core comes from (https only);
	// the signature, not the source, makes a release trusted.
	ReleaseURL string `json:"release_url"`
	// RestoreUploadMaxMB is the largest core backup the browser may
	// upload for a restore, in MiB.
	RestoreUploadMaxMB int `json:"restore_upload_max_mb"`

	// File is the configuration file that was read, or "" if none was used.
	File string `json:"-"`
	// UnknownEnv lists VOS_* variables vos-core does not know (names only).
	UnknownEnv []string `json:"-"`

	// src remembers where each value came from, for error messages.
	// An empty source means the value is a default or was set in code.
	src sources
}

type sources struct {
	addr, dataDir, logLevel, retention, publicURL, trustedProxies string
	tls, httpAddr, httpsAddr, acmeDir                             string
	quota, socket, devRelay, release, restore                     string
}

// fileConfig uses pointers to tell a missing key from an empty value.
type fileConfig struct {
	Addr                 *string   `json:"addr"`
	DataDir              *string   `json:"data_dir"`
	LogLevel             *string   `json:"log_level"`
	MemberRetentionYears *int      `json:"member_retention_years"`
	PublicURL            *string   `json:"public_url"`
	TrustedProxies       *[]string `json:"trusted_proxies"`
	TLS                  *string   `json:"tls"`
	TLSHTTPAddr          *string   `json:"tls_http_addr"`
	TLSHTTPSAddr         *string   `json:"tls_https_addr"`
	ACMEDirectoryURL     *string   `json:"acme_directory_url"`
	InboxQuotaMB         *int      `json:"inbox_quota_mb"`
	SupervisorSocket     *string   `json:"supervisor_socket"`
	DevRelayPorts        *int      `json:"dev_relay_ports"`
	ReleaseURL           *string   `json:"release_url"`
	RestoreUploadMaxMB   *int      `json:"restore_upload_max_mb"`
}

var logLevels = map[string]slog.Level{
	"debug": slog.LevelDebug,
	"info":  slog.LevelInfo,
	"warn":  slog.LevelWarn,
	"error": slog.LevelError,
}

// Defaults returns the settings used when neither file nor environment set a value.
func Defaults() Config {
	return Config{
		Addr:     "127.0.0.1:8300",
		DataDir:  "/var/lib/vereinos",
		LogLevel: "info",
		// Regular limitation period of 3 years from the end of the year
		// (§§ 195, 199 BGB); reasoning in docs/mitglieder.md.
		MemberRetentionYears: 3,
		PublicURL:            "http://localhost:8300",
		TLS:                  TLSOff,
		TLSHTTPAddr:          ":80",
		TLSHTTPSAddr:         ":443",
		ACMEDirectoryURL:     LetsEncryptURL,
		InboxQuotaMB:         2048,
		ReleaseURL:           DefaultReleaseURL,
		RestoreUploadMaxMB:   maxRestoreUploadMB,
	}
}

// Load reads the configuration file (VOS_CONFIG or the default path), applies
// the environment given in os.Environ() format and validates the result.
// All problems are returned at once; on error the returned Config is zero.
func Load(environ []string) (Config, error) {
	env, unknown := parseEnv(environ)
	cfg := Defaults()
	cfg.UnknownEnv = unknown

	var fileErr error
	path, explicit := env[envConfig], true
	if path == "" {
		path, explicit = defaultPath, false
	}
	fc, found, err := readFile(path)
	switch {
	case err != nil:
		fileErr = err
	case !found && explicit:
		fileErr = fmt.Errorf("config file %s: does not exist (from %s)", path, envConfig)
	case found:
		cfg.applyFile(fc, path)
	}

	for _, e := range []struct {
		name     string
		val, src *string
	}{
		{envAddr, &cfg.Addr, &cfg.src.addr},
		{envDataDir, &cfg.DataDir, &cfg.src.dataDir},
		{envLogLevel, &cfg.LogLevel, &cfg.src.logLevel},
		{envPublicURL, &cfg.PublicURL, &cfg.src.publicURL},
		{envTLS, &cfg.TLS, &cfg.src.tls},
		{envHTTPAddr, &cfg.TLSHTTPAddr, &cfg.src.httpAddr},
		{envHTTPSAddr, &cfg.TLSHTTPSAddr, &cfg.src.httpsAddr},
		{envACMEDir, &cfg.ACMEDirectoryURL, &cfg.src.acmeDir},
		{envSocket, &cfg.SupervisorSocket, &cfg.src.socket},
		{envRelease, &cfg.ReleaseURL, &cfg.src.release},
	} {
		if v, ok := env[e.name]; ok {
			*e.val, *e.src = v, e.name
		}
	}
	if v, ok := env[envProxies]; ok {
		cfg.TrustedProxies, cfg.src.trustedProxies = splitList(v), envProxies
	}
	var envErr error
	if v, ok := env[envRetention]; ok {
		n, err := strconv.Atoi(v)
		if err != nil {
			envErr = fmt.Errorf("member_retention_years: %q is not a whole number from 0 to %d (from %s)", v, maxRetentionYears, envRetention)
		} else {
			cfg.MemberRetentionYears, cfg.src.retention = n, envRetention
		}
	}

	if v, ok := env[envQuota]; ok {
		n, err := strconv.Atoi(v)
		if err != nil {
			envErr = errors.Join(envErr, fmt.Errorf("inbox_quota_mb: %q is not a whole number from 1 to %d (from %s)", v, maxInboxQuotaMB, envQuota))
		} else {
			cfg.InboxQuotaMB, cfg.src.quota = n, envQuota
		}
	}

	if v, ok := env[envRestore]; ok {
		n, err := strconv.Atoi(v)
		if err != nil {
			envErr = errors.Join(envErr, fmt.Errorf("restore_upload_max_mb: %q is not a whole number from 1 to %d (from %s)", v, maxRestoreUploadMB, envRestore))
		} else {
			cfg.RestoreUploadMaxMB, cfg.src.restore = n, envRestore
		}
	}

	if v, ok := env[envDevRelay]; ok {
		n, err := strconv.Atoi(v)
		if err != nil {
			envErr = errors.Join(envErr, fmt.Errorf("dev_relay_ports: %q is not a whole number from %d to %d (from %s)", v, minDevRelayBase, maxDevRelayBase, envDevRelay))
		} else {
			cfg.DevRelayPorts, cfg.src.devRelay = n, envDevRelay
		}
	}

	if err := errors.Join(fileErr, envErr, cfg.Validate()); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

// applyFile takes the values the file sets; path is their source.
func (c *Config) applyFile(fc fileConfig, path string) {
	c.File = path
	set(&c.Addr, &c.src.addr, fc.Addr, path)
	set(&c.DataDir, &c.src.dataDir, fc.DataDir, path)
	set(&c.LogLevel, &c.src.logLevel, fc.LogLevel, path)
	set(&c.PublicURL, &c.src.publicURL, fc.PublicURL, path)
	set(&c.TLS, &c.src.tls, fc.TLS, path)
	set(&c.TLSHTTPAddr, &c.src.httpAddr, fc.TLSHTTPAddr, path)
	set(&c.TLSHTTPSAddr, &c.src.httpsAddr, fc.TLSHTTPSAddr, path)
	set(&c.ACMEDirectoryURL, &c.src.acmeDir, fc.ACMEDirectoryURL, path)
	set(&c.SupervisorSocket, &c.src.socket, fc.SupervisorSocket, path)
	set(&c.ReleaseURL, &c.src.release, fc.ReleaseURL, path)
	if fc.TrustedProxies != nil {
		c.TrustedProxies, c.src.trustedProxies = *fc.TrustedProxies, path
	}
	if fc.MemberRetentionYears != nil {
		c.MemberRetentionYears, c.src.retention = *fc.MemberRetentionYears, path
	}
	if fc.InboxQuotaMB != nil {
		c.InboxQuotaMB, c.src.quota = *fc.InboxQuotaMB, path
	}
	if fc.DevRelayPorts != nil {
		c.DevRelayPorts, c.src.devRelay = *fc.DevRelayPorts, path
	}
	if fc.RestoreUploadMaxMB != nil {
		c.RestoreUploadMaxMB, c.src.restore = *fc.RestoreUploadMaxMB, path
	}
}

// splitList splits a comma-separated environment value and trims the entries.
// Empty entries (a trailing comma, ",,") are skipped.
func splitList(v string) []string {
	parts := []string{}
	for _, p := range strings.Split(v, ",") {
		if p = strings.TrimSpace(p); p != "" {
			parts = append(parts, p)
		}
	}
	return parts
}

func set(val, src *string, from *string, source string) {
	if from != nil {
		*val, *src = *from, source
	}
}

// parseEnv returns the known VOS_* variables with a non-empty value and the
// sorted names of unknown non-empty VOS_* variables. An empty value counts as unset.
func parseEnv(environ []string) (known map[string]string, unknown []string) {
	known = map[string]string{}
	seen := map[string]bool{}
	for _, kv := range environ {
		name, val, _ := strings.Cut(kv, "=")
		if !strings.HasPrefix(name, envPrefix) || val == "" {
			continue
		}
		switch name {
		case envConfig, envAddr, envDataDir, envLogLevel, envRetention, envPublicURL, envProxies,
			envTLS, envHTTPAddr, envHTTPSAddr, envACMEDir, envQuota, envSocket, envBackupDir, envDevRelay, envRelease, envRestore:
			known[name] = val
		default:
			if !seen[name] {
				seen[name] = true
				unknown = append(unknown, name)
			}
		}
	}
	sort.Strings(unknown)
	return known, unknown
}

// readFile reads and strictly decodes the configuration file. found is false
// (without error) when the file does not exist; the caller decides whether that is fine.
func readFile(path string) (fc fileConfig, found bool, err error) {
	defer func() {
		if err != nil {
			err = fmt.Errorf("config file %s: %w", path, err)
		}
	}()
	f, err := os.Open(path)
	if errors.Is(err, fs.ErrNotExist) {
		return fileConfig{}, false, nil
	}
	if err != nil {
		return fileConfig{}, true, unwrapPath(err)
	}
	defer f.Close()

	info, err := f.Stat()
	if err != nil {
		return fileConfig{}, true, unwrapPath(err)
	}
	if perm := info.Mode().Perm(); runtime.GOOS != "windows" && perm&0o002 != 0 {
		return fileConfig{}, true, fmt.Errorf("is world-writable (mode %04o), remove write access for others (chmod o-w)", perm)
	}
	// Checked on the open handle, not the path, so the file cannot be swapped in between.
	if err := checkFileOwner(info); err != nil {
		return fileConfig{}, true, err
	}
	data, err := io.ReadAll(io.LimitReader(f, maxFileSize+1))
	if err != nil {
		return fileConfig{}, true, unwrapPath(err)
	}
	if len(data) > maxFileSize {
		return fileConfig{}, true, fmt.Errorf("larger than %d bytes", maxFileSize)
	}
	fc, err = parse(data)
	return fc, true, err
}

// checkOwner allows files owned by root or by the effective user of vos-core,
// so no other local user can change the configuration.
func checkOwner(fileUID, euid int) error {
	if fileUID == 0 || fileUID == euid {
		return nil
	}
	return fmt.Errorf("owned by uid %d, must be owned by root or the user running vos-core (uid %d), fix with chown", fileUID, euid)
}

// parse accepts exactly one JSON object with known keys only.
func parse(data []byte) (fileConfig, error) {
	var fc fileConfig
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 || trimmed[0] != '{' {
		return fileConfig{}, errors.New("must contain exactly one JSON object")
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&fc); err != nil {
		return fileConfig{}, errors.New(describeJSONError(data, err))
	}
	end := dec.InputOffset()
	if _, err := dec.Token(); err != io.EOF {
		rest := data[end:]
		end += int64(len(rest) - len(bytes.TrimLeft(rest, " \t\r\n")))
		return fileConfig{}, fmt.Errorf("%s: unexpected data after the JSON object", position(data, end))
	}
	return fc, nil
}

func unwrapPath(err error) error {
	var pe *fs.PathError
	if errors.As(err, &pe) {
		return pe.Err
	}
	return err
}

func describeJSONError(data []byte, err error) string {
	var syntax *json.SyntaxError
	var typ *json.UnmarshalTypeError
	switch {
	case errors.As(err, &syntax):
		// Offset counts the offending byte itself.
		return fmt.Sprintf("%s: %v", position(data, syntax.Offset-1), err)
	case errors.As(err, &typ):
		want := "a string"
		field := typ.Field
		switch {
		case field == "trusted_proxies" || strings.HasPrefix(field, "trusted_proxies."):
			want, field = "a list of strings", "trusted_proxies"
		case typ.Type != nil && typ.Type.Kind() == reflect.Int:
			want = "a whole number"
		}
		return fmt.Sprintf("%s: %s: expected %s, got %s", position(data, typ.Offset), field, want, typ.Value)
	case errors.Is(err, io.ErrUnexpectedEOF):
		return fmt.Sprintf("%s: unexpected end of JSON", position(data, int64(len(data))))
	}
	return err.Error()
}

// position turns a byte offset into a 1-based "line L, column C".
func position(data []byte, offset int64) string {
	if offset < 0 {
		offset = 0
	}
	if offset > int64(len(data)) {
		offset = int64(len(data))
	}
	before := data[:offset]
	line := bytes.Count(before, []byte("\n")) + 1
	col := len(before) - bytes.LastIndexByte(before, '\n')
	return fmt.Sprintf("line %d, column %d", line, col)
}

// Validate returns all problems at once, each naming key, value and source.
//
// The messages repeat the offending value. That is fine while the
// configuration holds no secrets; secret settings added later must be masked here.
func (c Config) Validate() error {
	var errs []error
	fail := func(key, val, src, problem string) {
		msg := fmt.Sprintf("%s: %q %s", key, val, problem)
		if src != "" {
			msg += " (from " + src + ")"
		}
		errs = append(errs, errors.New(msg))
	}

	checkAddr := func(key, val, src, example string) {
		if _, port, err := net.SplitHostPort(val); err != nil {
			fail(key, val, src, "is not host:port, e.g. "+example)
		} else if n, err := strconv.ParseUint(port, 10, 16); err != nil || n == 0 {
			fail(key, val, src, "has an invalid port, expected 1–65535")
		}
	}
	checkAddr("addr", c.Addr, c.src.addr, "127.0.0.1:8300")
	if c.DataDir == "" {
		fail("data_dir", c.DataDir, c.src.dataDir, "must not be empty")
	}
	if _, ok := logLevels[c.LogLevel]; !ok {
		fail("log_level", c.LogLevel, c.src.logLevel, "is not one of debug, info, warn, error")
	}
	if c.MemberRetentionYears < 0 || c.MemberRetentionYears > maxRetentionYears {
		fail("member_retention_years", strconv.Itoa(c.MemberRetentionYears), c.src.retention,
			fmt.Sprintf("is not a whole number from 0 to %d", maxRetentionYears))
	}
	if c.InboxQuotaMB < 1 || c.InboxQuotaMB > maxInboxQuotaMB {
		fail("inbox_quota_mb", strconv.Itoa(c.InboxQuotaMB), c.src.quota,
			fmt.Sprintf("is not a whole number from 1 to %d", maxInboxQuotaMB))
	}
	if c.RestoreUploadMaxMB < 1 || c.RestoreUploadMaxMB > maxRestoreUploadMB {
		fail("restore_upload_max_mb", strconv.Itoa(c.RestoreUploadMaxMB), c.src.restore,
			fmt.Sprintf("is not a whole number from 1 to %d", maxRestoreUploadMB))
	}
	if _, err := ParsePublicURL(c.PublicURL); err != nil {
		fail("public_url", c.PublicURL, c.src.publicURL, err.Error())
	}
	if p := c.SupervisorSocket; p != "" && (!filepath.IsAbs(p) || filepath.Clean(p) != p || len(p) > maxSocketPath) {
		fail("supervisor_socket", p, c.src.socket,
			fmt.Sprintf("is not an absolute, clean path of at most %d bytes, e.g. /run/vereinos-supervisor/supervisor.sock", maxSocketPath))
	}
	c.validateDevRelay(fail)
	if u, err := url.Parse(c.ReleaseURL); err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		fail("release_url", c.ReleaseURL, c.src.release, "is not an https:// URL without user, query or fragment such as "+DefaultReleaseURL)
	}
	for _, e := range c.TrustedProxies {
		if _, err := parseProxy(e); err != nil {
			fail("trusted_proxies", e, c.src.trustedProxies, err.Error())
		}
	}
	switch c.TLS {
	case TLSOff:
	case TLSACME:
		c.validateACME(fail, checkAddr)
	default:
		fail("tls", c.TLS, c.src.tls, `is not one of "off", "acme"`)
	}
	return errors.Join(errs...)
}

// validateDevRelay checks dev_relay_ports: the range [B, B+200) must fit
// below 65536, the core needs the supervisor, and it must not listen on
// one of the ports itself.
func (c Config) validateDevRelay(fail func(key, val, src, problem string)) {
	b := c.DevRelayPorts
	if b == 0 {
		return
	}
	val := strconv.Itoa(b)
	if b < minDevRelayBase || b > maxDevRelayBase {
		fail("dev_relay_ports", val, c.src.devRelay, fmt.Sprintf("is not a whole number from %d to %d (it reserves %d ports), or 0 for off", minDevRelayBase, maxDevRelayBase, 2*DevRelayPairs))
		return
	}
	if c.SupervisorSocket == "" {
		fail("dev_relay_ports", val, c.src.devRelay, "needs supervisor_socket: the ports are for the relays of the supervisor")
	}
	addrs := []struct{ key, val string }{{"addr", c.Addr}}
	if c.TLS == TLSACME {
		addrs = []struct{ key, val string }{{"tls_http_addr", c.TLSHTTPAddr}, {"tls_https_addr", c.TLSHTTPSAddr}}
	}
	for _, a := range addrs {
		_, port, err := net.SplitHostPort(a.val)
		if n, perr := strconv.Atoi(port); err == nil && perr == nil && n >= b && n < b+2*DevRelayPairs {
			fail("dev_relay_ports", val, c.src.devRelay, fmt.Sprintf("reserves the ports %d to %d, and %s %q is one of them; choose another base", b, b+2*DevRelayPairs-1, a.key, a.val))
		}
	}
}

// validateACME checks the settings that matter with tls "acme": the core
// itself listens on tls_http_addr and tls_https_addr and orders a
// certificate for the host of public_url, so that must be the address
// browsers open on the default https port.
func (c Config) validateACME(fail, checkAddr func(key, val, src, s string)) {
	if c.src.addr != "" {
		fail("addr", c.Addr, c.src.addr, `must not be set with tls "acme": remove it, or set tls_https_addr`)
	}
	checkAddr("tls_http_addr", c.TLSHTTPAddr, c.src.httpAddr, ":80")
	checkAddr("tls_https_addr", c.TLSHTTPSAddr, c.src.httpsAddr, ":443")
	if u, err := url.Parse(c.ACMEDirectoryURL); err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil {
		fail("acme_directory_url", c.ACMEDirectoryURL, c.src.acmeDir, "is not an https:// URL such as "+LetsEncryptURL)
	}
	u, err := ParsePublicURL(c.PublicURL)
	if err != nil {
		return // reported by Validate
	}
	if u.Scheme != "https" || u.Port() != "" {
		fail("public_url", c.PublicURL, c.src.publicURL, `must be https://<host name> without port with tls "acme", e.g. https://verein.example`)
	}
	if h := u.Hostname(); h == "localhost" || strings.HasSuffix(h, ".localhost") {
		fail("public_url", c.PublicURL, c.src.publicURL, `must not be localhost with tls "acme"; a certificate needs a public host name`)
	}
}

// LoopbackOnly reports whether addr listens on a loopback address only.
// Host names other than localhost are not resolved and count as reachable
// from the network, so in doubt the caller warns.
func (c Config) LoopbackOnly() bool {
	host, _, err := net.SplitHostPort(c.Addr)
	if err != nil {
		return false
	}
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// SlogLevel maps LogLevel to a slog.Level; unknown values fall back to info.
func (c Config) SlogLevel() slog.Level {
	if l, ok := logLevels[c.LogLevel]; ok {
		return l
	}
	return slog.LevelInfo
}

// ParsePublicURL checks a public_url and returns it normalised to scheme,
// lower-case host and port (left out if it is the default), i.e. the
// origin a browser sends. Allowed are https:// with a host name,
// http://localhost[:port] and http://<name>.localhost[:port]. Browsers
// resolve *.localhost to loopback only and treat it as a secure context
// (RFC 6761 §6.3); with a name, module hosts <id>.<name>.localhost share
// the core's site, so the SameSite=Strict session cookie reaches them.
// Plain http elsewhere would lose the Secure session cookie without
// notice, and WebAuthn accepts no IP address as relying party ID. Path, query, fragment and user info are not allowed:
// the session cookie is bound to Path=/.
func ParsePublicURL(raw string) (*url.URL, error) {
	u, err := url.Parse(raw)
	if err != nil || u.Opaque != "" || u.Host == "" {
		return nil, errors.New("is not an absolute URL such as https://verein.example")
	}
	if u.User != nil || (u.Path != "" && u.Path != "/") || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" {
		return nil, errors.New("must be only scheme and host (and port), without path, query, fragment or user info")
	}
	host := strings.ToLower(u.Hostname())
	if port := u.Port(); port != "" {
		if n, err := strconv.ParseUint(port, 10, 16); err != nil || n == 0 {
			return nil, errors.New("has an invalid port, expected 1–65535")
		}
	} else if strings.HasSuffix(u.Host, ":") {
		return nil, errors.New("has an invalid port, expected 1–65535")
	}
	if net.ParseIP(host) != nil {
		return nil, errors.New("must use a host name, not an IP address (WebAuthn does not accept IP addresses)")
	}
	switch u.Scheme {
	case "https":
		if !validHostName(host) {
			return nil, errors.New("has an invalid host name")
		}
	case "http":
		if host != "localhost" && !(strings.HasSuffix(host, ".localhost") && validHostName(host)) {
			return nil, errors.New("must use https://; plain http is only allowed for http://localhost and http://<name>.localhost")
		}
	default:
		return nil, errors.New("must start with https:// (or http://localhost or http://<name>.localhost for development)")
	}
	out := &url.URL{Scheme: u.Scheme, Host: host}
	// Browsers leave the default port out of the Origin header.
	if p := u.Port(); p != "" && !(u.Scheme == "https" && p == "443" || u.Scheme == "http" && p == "80") {
		out.Host = net.JoinHostPort(host, p)
	}
	return out, nil
}

// validHostName accepts DNS names made of letters, digits and hyphens
// (internationalised names in their xn-- form).
func validHostName(h string) bool {
	if len(h) == 0 || len(h) > 253 {
		return false
	}
	for _, label := range strings.Split(h, ".") {
		if label == "" || len(label) > 63 || label[0] == '-' || label[len(label)-1] == '-' {
			return false
		}
		for _, c := range label {
			if !('a' <= c && c <= 'z' || '0' <= c && c <= '9' || c == '-') {
				return false
			}
		}
	}
	return true
}

// ParseTrustedProxies turns trusted_proxies entries into networks. An entry
// is an IP address (a single host, /32 or /128) or a CIDR network.
// IPv4-mapped IPv6 addresses are unmapped. Rejected are zones, prefix
// length 0 (it would trust every sender) and networks with host bits set.
func ParseTrustedProxies(entries []string) ([]netip.Prefix, error) {
	out := make([]netip.Prefix, 0, len(entries))
	var errs []error
	for _, e := range entries {
		p, err := parseProxy(e)
		if err != nil {
			errs = append(errs, fmt.Errorf("%q %w", e, err))
			continue
		}
		out = append(out, p)
	}
	if err := errors.Join(errs...); err != nil {
		return nil, err
	}
	return out, nil
}

func parseProxy(e string) (netip.Prefix, error) {
	if strings.Contains(e, "%") {
		return netip.Prefix{}, errors.New("must not contain a zone (%…)")
	}
	var p netip.Prefix
	if strings.Contains(e, "/") {
		var err error
		if p, err = netip.ParsePrefix(e); err != nil {
			return netip.Prefix{}, errors.New("is not an IP address or CIDR network, e.g. 10.0.0.5 or 172.18.0.0/16")
		}
	} else {
		a, err := netip.ParseAddr(e)
		if err != nil {
			return netip.Prefix{}, errors.New("is not an IP address or CIDR network, e.g. 10.0.0.5 or 172.18.0.0/16")
		}
		p = netip.PrefixFrom(a, a.BitLen())
	}
	if a := p.Addr(); a.Is4In6() && p.Bits() >= 96 {
		p = netip.PrefixFrom(a.Unmap(), p.Bits()-96)
	}
	if p.Bits() == 0 {
		return netip.Prefix{}, errors.New("would trust every sender; list the addresses or networks of the proxies")
	}
	if m := p.Masked(); m != p {
		return netip.Prefix{}, fmt.Errorf("has host bits set; the network is written %s", m)
	}
	return p, nil
}
