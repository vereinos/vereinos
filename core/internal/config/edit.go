package config

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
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
	"inbox_quota_mb":         {envQuota, kindInt, func(c Config) string { return strconv.Itoa(c.InboxQuotaMB) }},
	"supervisor_socket":      {envSocket, kindString, func(c Config) string { return c.SupervisorSocket }},
	"dev_relay_ports":        {envDevRelay, kindInt, func(c Config) string { return strconv.Itoa(c.DevRelayPorts) }},
	"release_url":            {envRelease, kindString, func(c Config) string { return c.ReleaseURL }},
	"restore_upload_max_mb":  {envRestore, kindInt, func(c Config) string { return strconv.Itoa(c.RestoreUploadMaxMB) }},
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

// Value returns the value of key in c as Get shows it (lists joined with
// commas), or ErrUnknownKey.
func (c Config) Value(key string) (string, error) {
	k, ok := editKeys[key]
	if !ok {
		return "", fmt.Errorf("%w %q", ErrUnknownKey, key)
	}
	return k.get(c), nil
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
	f, err := readEditable(path, false)
	if err != nil {
		return "", false, err
	}
	defer f.close()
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
// false when the file already had this value. Run as root, Set and Unset
// only write into a directory that belongs to root and that nobody else may
// write to.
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

// beforeWrite runs between reading the file and creating the temporary
// file; tests use it to swap the directory in that moment.
var beforeWrite = func() {}

// afterMkdir runs in makeDir between creating a directory and opening it;
// tests use it to swap the new directory in that moment.
var afterMkdir = func() {}

func edit(path string, change func(*editable)) (bool, error) {
	f, err := readEditable(path, true)
	if err != nil {
		return false, err
	}
	defer f.close()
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
	if f.root == nil {
		if f.root, err = makeDir(f.dir); err != nil {
			return false, fmt.Errorf("config file %s: %w", path, err)
		}
	}
	beforeWrite()
	if err := writeAtomic(f.root, f.base, after, f.info); err != nil {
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
		list := splitList(value)
		if list == nil {
			list = []string{} // [] trusts no proxy; null would only look like a value
		}
		v = list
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
// After reading, every access to its directory goes through root, which
// holds the directory open: swapping the path for a link in between has no
// effect.
type editable struct {
	dir, base string   // with symbolic links resolved, so they stay links
	root      *os.Root // nil while the directory does not exist
	exists    bool
	info      fs.FileInfo
	members   []member
}

func (f *editable) close() {
	if f.root != nil {
		f.root.Close()
	}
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
// file counts as an empty object, a missing directory as a missing file.
// With check (set, unset) the directory must pass checkDirOwner. The
// caller closes f.
func readEditable(path string, check bool) (f *editable, err error) {
	resolved := path
	if r, err := filepath.EvalSymlinks(path); err == nil {
		resolved = r
	}
	f = &editable{dir: filepath.Dir(resolved), base: filepath.Base(resolved)}
	fail := func(err error) (*editable, error) {
		f.close()
		return nil, fmt.Errorf("config file %s: %w", path, err)
	}
	f.root, err = openDir(f.dir, check)
	if errors.Is(err, fs.ErrNotExist) {
		return f, nil
	}
	if err != nil {
		return fail(err)
	}
	file, err := f.root.Open(f.base)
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

// openDir opens dir once for every later access. With check it applies
// checkDirOwner to the opened directory, not to the path.
func openDir(dir string, check bool) (*os.Root, error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, unwrapPath(err)
	}
	if check {
		if err := checkRoot(root, dir); err != nil {
			root.Close()
			return nil, err
		}
	}
	return root, nil
}

// checkRoot applies checkDirOwner to the directory root holds open.
func checkRoot(root *os.Root, dir string) error {
	info, err := root.Stat(".")
	if err == nil {
		err = checkDirOwner(dir, info, geteuid())
	}
	if err != nil {
		return fmt.Errorf("directory %s: %w", dir, unwrapPath(err))
	}
	return nil
}

// makeDir creates the missing directories of dir and returns dir opened
// and checked like openDir. It starts at the nearest existing ancestor and
// creates each level through the handle of its parent. Every directory
// this call creates gets mode 0755 through its own handle, whatever the
// umask; directories that already exist, including one that another
// process creates in between, keep their mode. So does a directory that
// someone swaps in before it is opened: ownFreshDir finds it not empty or
// not ours.
func makeDir(dir string) (*os.Root, error) {
	base, missing := dir, []string(nil)
	for {
		_, err := os.Stat(base)
		if err == nil {
			break
		}
		parent := filepath.Dir(base)
		if !errors.Is(err, fs.ErrNotExist) || parent == base {
			return nil, unwrapPath(err)
		}
		missing = append(missing, filepath.Base(base))
		base = parent
	}
	root, err := os.OpenRoot(base)
	if err != nil {
		return nil, unwrapPath(err)
	}
	for i := len(missing) - 1; i >= 0; i-- {
		err := root.Mkdir(missing[i], 0o755)
		created := err == nil
		if err != nil && !errors.Is(err, fs.ErrExist) {
			root.Close()
			return nil, unwrapPath(err)
		}
		afterMkdir()
		child, err := root.OpenRoot(missing[i])
		root.Close()
		if err != nil {
			return nil, unwrapPath(err)
		}
		root = child
		if created && ownFreshDir(root) {
			if err := root.Chmod(".", 0o755); err != nil {
				root.Close()
				return nil, unwrapPath(err)
			}
		}
	}
	if err := checkRoot(root, dir); err != nil {
		root.Close()
		return nil, err
	}
	return root, nil
}

// writeAtomic replaces base in root by a new file with data: written to a
// temporary file in the same directory, then renamed, so the core never
// reads half a file. Mode and owner come from info; without info (new
// file) the mode is 0644.
func writeAtomic(root *os.Root, base string, data []byte, info fs.FileInfo) (err error) {
	perm := fs.FileMode(0o644)
	if info != nil {
		perm = info.Mode().Perm()
	}
	tmp, name, err := createTemp(root, base)
	if err != nil {
		return unwrapPath(err)
	}
	defer func() {
		if err != nil {
			tmp.Close()
			root.Remove(name)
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
	if err := root.Rename(name, base); err != nil {
		return unwrapPath(err)
	}
	syncDir(root)
	return nil
}

// createTemp creates the new file .<base>.tmp-<random> with mode 0600 in
// root; os.Root has no CreateTemp.
func createTemp(root *os.Root, base string) (*os.File, string, error) {
	for range 5 {
		b := make([]byte, 8)
		rand.Read(b)
		name := "." + base + ".tmp-" + hex.EncodeToString(b)
		f, err := root.OpenFile(name, os.O_RDWR|os.O_CREATE|os.O_EXCL, 0o600)
		if errors.Is(err, fs.ErrExist) {
			continue
		}
		return f, name, err
	}
	return nil, "", errors.New("cannot create a temporary file")
}
