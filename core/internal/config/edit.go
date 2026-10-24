package config

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
)

// The file editing behind `vos-core config set|unset|get`: one key changes,
// all other keys keep their value and order, and the result passes the
// same validation as a start would, so nobody has to edit JSON by hand.

type keyKind int

const (
	kindString keyKind = iota
	kindInt
	kindList
)

type editKey struct {
	env  string
	kind keyKind
	get  func(Config) string
}

var editKeys = map[string]editKey{
	"addr":                   {envAddr, kindString, func(c Config) string { return c.Addr }},
	"data_dir":               {envDataDir, kindString, func(c Config) string { return c.DataDir }},
	"log_level":              {envLogLevel, kindString, func(c Config) string { return c.LogLevel }},
	"member_retention_years": {envRetention, kindInt, func(c Config) string { return strconv.Itoa(c.MemberRetentionYears) }},
	"public_url":             {envPublicURL, kindString, func(c Config) string { return c.PublicURL }},
	"trusted_proxies":        {envProxies, kindList, func(c Config) string { return strings.Join(c.TrustedProxies, ",") }},
	"tls":                    {envTLS, kindString, func(c Config) string { return c.TLS }},
	"tls_http_addr":          {envHTTPAddr, kindString, func(c Config) string { return c.TLSHTTPAddr }},
	"tls_https_addr":         {envHTTPSAddr, kindString, func(c Config) string { return c.TLSHTTPSAddr }},
	"acme_directory_url":     {envACMEDir, kindString, func(c Config) string { return c.ACMEDirectoryURL }},
}

// Keys returns the keys of the configuration file, sorted.
func Keys() []string {
	keys := make([]string, 0, len(editKeys))
	for k := range editKeys {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
}

// ErrUnknownKey is returned for a key the configuration file does not have.
var ErrUnknownKey = errors.New("unknown key")

// InvalidError means the file would not pass the validation at start; it
// holds every problem, as Load reports them.
type InvalidError struct{ Err error }

func (e *InvalidError) Error() string { return e.Err.Error() }
func (e *InvalidError) Unwrap() error { return e.Err }

// FilePath is the configuration file vos-core reads with this environment:
// VOS_CONFIG, else the default path.
func FilePath(environ []string) string {
	env, _ := parseEnv(environ)
	if p := env[envConfig]; p != "" {
		return p
	}
	return defaultPath
}

// EnvOverride returns the name of the VOS_* variable in environ that sets
// key and so takes precedence over the file, or "".
func EnvOverride(environ []string, key string) string {
	k, ok := editKeys[key]
	if !ok {
		return ""
	}
	env, _ := parseEnv(environ)
	if _, set := env[k.env]; set {
		return k.env
	}
	return ""
}

// Get returns the value of key as the file sets it, or the default when
// the file (or the whole file) leaves it out; inFile tells which.
// Lists are joined with commas.
func Get(path, key string) (value string, inFile bool, err error) {
	k, ok := editKeys[key]
	if !ok {
		return "", false, fmt.Errorf("%w %q", ErrUnknownKey, key)
	}
	f, err := readEditable(path)
	if err != nil {
		return "", false, err
	}
	cfg := Defaults()
	if f.exists {
		fc, err := parse(f.encode())
		if err != nil {
			return "", false, fmt.Errorf("config file %s: %w", path, err)
		}
		cfg.applyFile(fc, path)
	}
	return k.get(cfg), f.index(key) >= 0, nil
}

// Set sets key to value in the file at path and writes it atomically,
// keeping mode and owner; a missing file is created (mode 0644). The
// result must pass Validate as the file alone (defaults < file); the
// environment is not taken into account, see EnvOverride. changed is
// false when the file already had this value.
func Set(path, key, value string) (changed bool, err error) {
	k, ok := editKeys[key]
	if !ok {
		return false, fmt.Errorf("%w %q", ErrUnknownKey, key)
	}
	raw, err := encodeValue(key, k.kind, value)
	if err != nil {
		return false, &InvalidError{err}
	}
	return edit(path, func(f *editable) {
		if i := f.index(key); i >= 0 {
			f.members[i].raw = raw
			f.drop(key, i+1)
		} else {
			f.members = append(f.members, member{key, raw})
		}
	})
}

// Unset removes key from the file, so the default applies again. changed is
// false when the file did not set it.
func Unset(path, key string) (changed bool, err error) {
	if _, ok := editKeys[key]; !ok {
		return false, fmt.Errorf("%w %q", ErrUnknownKey, key)
	}
	return edit(path, func(f *editable) { f.drop(key, 0) })
}

func edit(path string, change func(*editable)) (bool, error) {
	f, err := readEditable(path)
	if err != nil {
		return false, err
	}
	before := f.encode()
	change(f)
	after := f.encode()
	if f.exists && bytes.Equal(before, after) {
		return false, nil
	}
	fc, err := parse(after)
	if err != nil {
		return false, fmt.Errorf("config file %s: %w", path, err)
	}
	cfg := Defaults()
	cfg.applyFile(fc, path)
	if err := cfg.Validate(); err != nil {
		return false, &InvalidError{err}
	}
	if err := writeAtomic(f.path, after, f.info); err != nil {
		return false, fmt.Errorf("config file %s: %w", path, err)
	}
	return true, nil
}

func encodeValue(key string, kind keyKind, value string) (json.RawMessage, error) {
	var v any = value
	switch kind {
	case kindInt:
		n, err := strconv.Atoi(strings.TrimSpace(value))
		if err != nil {
			return nil, fmt.Errorf("%s: %q is not a whole number", key, value)
		}
		v = n
	case kindList:
		v = splitList(value)
	}
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	return bytes.TrimSpace(b.Bytes()), nil
}

type member struct {
	key string
	raw json.RawMessage
}

// editable is the configuration file as an ordered list of its keys.
type editable struct {
	path    string // with symbolic links resolved, so they stay links
	exists  bool
	info    fs.FileInfo
	members []member
}

func (f *editable) index(key string) int {
	return slices.IndexFunc(f.members, func(m member) bool { return m.key == key })
}

// drop removes key from members[from:]; JSON allows a key twice, the
// last one wins, so all copies go.
func (f *editable) drop(key string, from int) {
	f.members = append(f.members[:from:from], slices.DeleteFunc(f.members[from:], func(m member) bool { return m.key == key })...)
}

// encode writes the members as an indented JSON object; values keep their
// content and are only re-indented.
func (f *editable) encode() []byte {
	var b bytes.Buffer
	b.WriteString("{")
	for i, m := range f.members {
		if i > 0 {
			b.WriteString(",")
		}
		key, _ := json.Marshal(m.key)
		var val bytes.Buffer
		if err := json.Indent(&val, m.raw, "  ", "  "); err != nil {
			val.Write(m.raw)
		}
		fmt.Fprintf(&b, "\n  %s: %s", key, val.Bytes())
	}
	if len(f.members) > 0 {
		b.WriteString("\n")
	}
	b.WriteString("}\n")
	return b.Bytes()
}

// readEditable reads the file with the checks of a start, except the
// owner: root may edit a file that belongs to the service user. An empty
// file counts as an empty object.
func readEditable(path string) (*editable, error) {
	f := &editable{path: path}
	if resolved, err := filepath.EvalSymlinks(path); err == nil {
		f.path = resolved
	}
	fail := func(err error) (*editable, error) { return nil, fmt.Errorf("config file %s: %w", path, err) }
	file, err := os.Open(f.path)
	if errors.Is(err, fs.ErrNotExist) {
		return f, nil
	}
	if err != nil {
		return fail(unwrapPath(err))
	}
	defer file.Close()
	if f.info, err = file.Stat(); err != nil {
		return fail(unwrapPath(err))
	}
	if !f.info.Mode().IsRegular() {
		return fail(errors.New("is not a regular file"))
	}
	if perm := f.info.Mode().Perm(); runtime.GOOS != "windows" && perm&0o002 != 0 {
		return fail(fmt.Errorf("is world-writable (mode %04o), remove write access for others (chmod o-w)", perm))
	}
	data, err := io.ReadAll(io.LimitReader(file, maxFileSize+1))
	if err != nil {
		return fail(unwrapPath(err))
	}
	if len(data) > maxFileSize {
		return fail(fmt.Errorf("larger than %d bytes", maxFileSize))
	}
	f.exists = true
	if len(bytes.TrimSpace(data)) == 0 {
		return f, nil
	}
	if _, err := parse(data); err != nil {
		return fail(err)
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	if _, err := dec.Token(); err != nil { // {
		return fail(err)
	}
	for dec.More() {
		tok, err := dec.Token()
		if err != nil {
			return fail(err)
		}
		var raw json.RawMessage
		if err := dec.Decode(&raw); err != nil {
			return fail(err)
		}
		f.members = append(f.members, member{tok.(string), raw})
	}
	return f, nil
}

// writeAtomic replaces path by a new file with data: written to a
// temporary file in the same directory, then renamed, so the core never
// reads half a file. Mode and owner come from info; without info (new
// file) the directory is created and the mode is 0644.
func writeAtomic(path string, data []byte, info fs.FileInfo) (err error) {
	dir := filepath.Dir(path)
	perm := fs.FileMode(0o644)
	if info != nil {
		perm = info.Mode().Perm()
	} else if err := os.MkdirAll(dir, 0o755); err != nil {
		return unwrapPath(err)
	}
	tmp, err := os.CreateTemp(dir, "."+filepath.Base(path)+".tmp-*")
	if err != nil {
		return unwrapPath(err)
	}
	defer func() {
		if err != nil {
			tmp.Close()
			os.Remove(tmp.Name())
		}
	}()
	if _, err := tmp.Write(data); err != nil {
		return unwrapPath(err)
	}
	if err := tmp.Chmod(perm); err != nil {
		return unwrapPath(err)
	}
	if info != nil {
		if err := keepOwner(tmp, info); err != nil {
			return err
		}
	}
	if err := tmp.Sync(); err != nil {
		return unwrapPath(err)
	}
	if err := tmp.Close(); err != nil {
		return unwrapPath(err)
	}
	if err := os.Rename(tmp.Name(), path); err != nil {
		return unwrapPath(err)
	}
	syncDir(dir)
	return nil
}
