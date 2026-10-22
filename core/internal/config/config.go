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
	"os"
	"runtime"
	"sort"
	"strconv"
	"strings"
)

const (
	envPrefix   = "VOS_"
	envConfig   = "VOS_CONFIG"
	envAddr     = "VOS_ADDR"
	envDataDir  = "VOS_DATA_DIR"
	envLogLevel = "VOS_LOG_LEVEL"

	maxFileSize = 1 << 20
)

// defaultPath is a variable so tests can point it at a temporary directory.
var defaultPath = "/etc/vereinos/core.json"

// geteuid is a variable so tests can pretend to run as another user.
var geteuid = os.Geteuid

// Config holds the core settings. Precedence: defaults < file < environment.
type Config struct {
	Addr     string `json:"addr"`
	DataDir  string `json:"data_dir"`
	LogLevel string `json:"log_level"`

	// File is the configuration file that was read, or "" if none was used.
	File string `json:"-"`
	// UnknownEnv lists VOS_* variables vos-core does not know (names only).
	UnknownEnv []string `json:"-"`

	// src remembers where each value came from, for error messages.
	// An empty source means the value is a default or was set in code.
	src sources
}

type sources struct {
	addr, dataDir, logLevel string
}

// fileConfig uses pointers to tell a missing key from an empty value.
type fileConfig struct {
	Addr     *string `json:"addr"`
	DataDir  *string `json:"data_dir"`
	LogLevel *string `json:"log_level"`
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
		cfg.File = path
		set(&cfg.Addr, &cfg.src.addr, fc.Addr, path)
		set(&cfg.DataDir, &cfg.src.dataDir, fc.DataDir, path)
		set(&cfg.LogLevel, &cfg.src.logLevel, fc.LogLevel, path)
	}

	for _, e := range []struct {
		name     string
		val, src *string
	}{
		{envAddr, &cfg.Addr, &cfg.src.addr},
		{envDataDir, &cfg.DataDir, &cfg.src.dataDir},
		{envLogLevel, &cfg.LogLevel, &cfg.src.logLevel},
	} {
		if v, ok := env[e.name]; ok {
			*e.val, *e.src = v, e.name
		}
	}

	if err := errors.Join(fileErr, cfg.Validate()); err != nil {
		return Config{}, err
	}
	return cfg, nil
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
		case envConfig, envAddr, envDataDir, envLogLevel:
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
		return fmt.Sprintf("%s: %s: expected a string, got %s", position(data, typ.Offset), typ.Field, typ.Value)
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

	if _, port, err := net.SplitHostPort(c.Addr); err != nil {
		fail("addr", c.Addr, c.src.addr, "is not host:port, e.g. 127.0.0.1:8300")
	} else if n, err := strconv.ParseUint(port, 10, 16); err != nil || n == 0 {
		fail("addr", c.Addr, c.src.addr, "has an invalid port, expected 1–65535")
	}
	if c.DataDir == "" {
		fail("data_dir", c.DataDir, c.src.dataDir, "must not be empty")
	}
	if _, ok := logLevels[c.LogLevel]; !ok {
		fail("log_level", c.LogLevel, c.src.logLevel, "is not one of debug, info, warn, error")
	}
	return errors.Join(errs...)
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
