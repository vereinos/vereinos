// Package config reads the settings of the chat module from the
// environment the supervisor gives a module (docs/module-anmeldung.md),
// plus a few variables of its own with defaults for development and tests.
package config

import (
	"errors"
	"fmt"
	"net/url"
	"os"
	"strconv"
	"strings"
)

// Defaults of the module's own variables.
const (
	DefaultAddr          = ":8080"
	DefaultDataDir       = "/data"
	DefaultRetentionDays = 365
	DefaultModuleID      = "chat"
	DefaultMaxFileMB     = 25
	DefaultQuotaMB       = 5120
)

// Config holds the settings. The client secret is read from its file and
// never comes from the environment itself.
type Config struct {
	ModuleID      string
	ModuleURL     string // scheme://host[:port], no trailing slash
	Issuer        string // public issuer of the core, empty if unknown
	ClientID      string
	ClientSecret  string
	CoreURL       string // back channel to the core, no trailing slash
	Addr          string
	DataDir       string
	RetentionDays int
	// MaxFileBytes is the largest file one may attach, QuotaBytes what all
	// files of the club may take together (both from MiB in the
	// environment).
	MaxFileBytes int64
	QuotaBytes   int64
}

// SignIn reports whether sign-in through the core is configured.
func (c Config) SignIn() bool {
	return c.ModuleURL != "" && c.Issuer != "" && c.ClientID != "" && c.ClientSecret != "" && c.CoreURL != ""
}

// SecureCookies reports whether the module is reached over https.
func (c Config) SecureCookies() bool { return strings.HasPrefix(c.ModuleURL, "https://") }

// signInVars must all be set, or none of them.
var signInVars = []string{"VOS_MODULE_URL", "VOS_OIDC_ISSUER", "VOS_OIDC_CLIENT_ID", "VOS_OIDC_CLIENT_SECRET_FILE"}

// Load reads the configuration through getenv (os.Getenv in production)
// and readFile (os.ReadFile). Sign-in stays off when the sign-in variables
// are missing; a partial or invalid set is an error, so a broken setup is
// noticed at start and not at the first sign-in.
func Load(getenv func(string) string, readFile func(string) ([]byte, error)) (Config, error) {
	c := Config{
		ModuleID:      strings.TrimSpace(getenv("VOS_MODULE_ID")),
		Addr:          getenv("VOS_CHAT_ADDR"),
		DataDir:       getenv("VOS_CHAT_DATA_DIR"),
		RetentionDays: DefaultRetentionDays,
		MaxFileBytes:  DefaultMaxFileMB << 20,
		QuotaBytes:    DefaultQuotaMB << 20,
	}
	if c.ModuleID == "" {
		c.ModuleID = DefaultModuleID
	}
	if c.Addr == "" {
		c.Addr = DefaultAddr
	}
	if c.DataDir == "" {
		c.DataDir = DefaultDataDir
	}
	if v := getenv("VOS_CHAT_RETENTION_DAYS"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > 3650 {
			return Config{}, errors.New("config: VOS_CHAT_RETENTION_DAYS must be a whole number from 1 to 3650")
		}
		c.RetentionDays = n
	}
	for _, n := range []struct {
		key      string
		min, max int64
		dst      *int64
	}{
		{"VOS_CHAT_MAX_FILE_MB", 1, 100, &c.MaxFileBytes},
		{"VOS_CHAT_QUOTA_MB", 100, 1 << 20, &c.QuotaBytes},
	} {
		if v := getenv(n.key); v != "" {
			mb, err := strconv.ParseInt(v, 10, 64)
			if err != nil || mb < n.min || mb > n.max {
				return Config{}, fmt.Errorf("config: %s must be a whole number from %d to %d", n.key, n.min, n.max)
			}
			*n.dst = mb << 20
		}
	}
	if v := getenv("VOS_CORE_URL"); v != "" {
		u, err := baseURL(v)
		if err != nil {
			return Config{}, fmt.Errorf("config: VOS_CORE_URL: %w", err)
		}
		c.CoreURL = u
	}

	set := 0
	var missing []string
	for _, k := range signInVars {
		if getenv(k) != "" {
			set++
		} else {
			missing = append(missing, k)
		}
	}
	if set == 0 {
		return c, nil
	}
	if set < len(signInVars) {
		return Config{}, fmt.Errorf("config: sign-in is partly configured, missing %s", strings.Join(missing, ", "))
	}
	if c.CoreURL == "" {
		return Config{}, errors.New("config: sign-in needs VOS_CORE_URL")
	}
	var err error
	if c.ModuleURL, err = baseURL(getenv("VOS_MODULE_URL")); err != nil {
		return Config{}, fmt.Errorf("config: VOS_MODULE_URL: %w", err)
	}
	if c.Issuer, err = issuerURL(getenv("VOS_OIDC_ISSUER")); err != nil {
		return Config{}, fmt.Errorf("config: VOS_OIDC_ISSUER: %w", err)
	}
	c.ClientID = getenv("VOS_OIDC_CLIENT_ID")
	if c.ClientID != c.ModuleID {
		return Config{}, errors.New("config: VOS_OIDC_CLIENT_ID must equal VOS_MODULE_ID")
	}
	raw, err := readFile(getenv("VOS_OIDC_CLIENT_SECRET_FILE"))
	if err != nil {
		// The path is not secret, but the error text may hold it; keep
		// the message generic.
		return Config{}, errors.New("config: cannot read VOS_OIDC_CLIENT_SECRET_FILE")
	}
	c.ClientSecret = strings.TrimSpace(string(raw))
	if c.ClientSecret == "" {
		return Config{}, errors.New("config: VOS_OIDC_CLIENT_SECRET_FILE is empty")
	}
	return c, nil
}

// FromEnv is Load with the process environment.
func FromEnv() (Config, error) { return Load(os.Getenv, os.ReadFile) }

// issuerURL is like baseURL but allows a path: the issuer is the public
// address of the core, which a module only compares and extends.
func issuerURL(raw string) (string, error) {
	s := strings.TrimSuffix(raw, "/")
	u, err := url.Parse(s)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil || u.Opaque != "" {
		return "", errors.New("must be an http(s) URL without query")
	}
	return s, nil
}

// baseURL accepts http(s)://host[:port] with an optional trailing slash and
// returns it without the slash. Paths, queries, fragments and user info are
// refused: these values are compared with Origin and iss byte for byte.
func baseURL(raw string) (string, error) {
	s := strings.TrimSuffix(raw, "/")
	u, err := url.Parse(s)
	if err != nil {
		return "", errors.New("not a URL")
	}
	if (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.Path != "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil || u.Opaque != "" {
		return "", errors.New("must be http(s)://host[:port] without path")
	}
	return s, nil
}
