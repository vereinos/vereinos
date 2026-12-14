package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strconv"
	"strings"
	"testing"
)

// useDefaultPath points the default file location at path for one test.
func useDefaultPath(t *testing.T, path string) {
	t.Helper()
	old := defaultPath
	defaultPath = path
	t.Cleanup(func() { defaultPath = old })
}

// noDefaultFile makes sure no real /etc/vereinos/core.json leaks into a test.
func noDefaultFile(t *testing.T) {
	t.Helper()
	useDefaultPath(t, filepath.Join(t.TempDir(), "missing.json"))
}

func writeFile(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "core.json")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func wantErrContaining(t *testing.T, err error, wants ...string) {
	t.Helper()
	if err == nil {
		t.Fatalf("want error containing %q, got nil", wants)
	}
	for _, w := range wants {
		if !strings.Contains(err.Error(), w) {
			t.Errorf("want error containing %q, got:\n%v", w, err)
		}
	}
}

func TestLoadWithoutFileAndEnvReturnsDefaults(t *testing.T) {
	noDefaultFile(t)
	cfg, err := Load([]string{"HOME=/root", "PATH=/bin"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !reflect.DeepEqual(cfg, Defaults()) {
		t.Fatalf("got %+v, want %+v", cfg, Defaults())
	}
}

func TestDefaultsAreValid(t *testing.T) {
	if err := Defaults().Validate(); err != nil {
		t.Fatalf("defaults invalid: %v", err)
	}
	if got := Defaults().Addr; !strings.HasPrefix(got, "127.0.0.1:") {
		t.Errorf("default addr %q must listen on loopback only", got)
	}
}

func TestLoadPrecedence(t *testing.T) {
	d := Defaults()
	cases := []struct {
		name string
		file string
		env  []string
		want Config
	}{
		{"file overrides default addr", `{"addr": "0.0.0.0:9000"}`, nil,
			Config{Addr: "0.0.0.0:9000", DataDir: d.DataDir, LogLevel: d.LogLevel}},
		{"file overrides default data_dir", `{"data_dir": "/srv/vos"}`, nil,
			Config{Addr: d.Addr, DataDir: "/srv/vos", LogLevel: d.LogLevel}},
		{"file overrides default log_level", `{"log_level": "debug"}`, nil,
			Config{Addr: d.Addr, DataDir: d.DataDir, LogLevel: "debug"}},
		{"env overrides file addr", `{"addr": "0.0.0.0:9000"}`, []string{"VOS_ADDR=127.0.0.1:9100"},
			Config{Addr: "127.0.0.1:9100", DataDir: d.DataDir, LogLevel: d.LogLevel}},
		{"env overrides file data_dir", `{"data_dir": "/srv/vos"}`, []string{"VOS_DATA_DIR=/tmp/vos"},
			Config{Addr: d.Addr, DataDir: "/tmp/vos", LogLevel: d.LogLevel}},
		{"env overrides file log_level", `{"log_level": "debug"}`, []string{"VOS_LOG_LEVEL=error"},
			Config{Addr: d.Addr, DataDir: d.DataDir, LogLevel: "error"}},
		{"env overrides default without file key", `{}`, []string{"VOS_LOG_LEVEL=warn"},
			Config{Addr: d.Addr, DataDir: d.DataDir, LogLevel: "warn"}},
		{"empty env var counts as unset", `{"addr": "0.0.0.0:9000"}`, []string{"VOS_ADDR="},
			Config{Addr: "0.0.0.0:9000", DataDir: d.DataDir, LogLevel: d.LogLevel}},
		{"null in file counts as unset", `{"log_level": null}`, nil,
			Config{Addr: d.Addr, DataDir: d.DataDir, LogLevel: d.LogLevel}},
		{"all three from env", `{"addr": "0.0.0.0:9000", "data_dir": "/srv", "log_level": "debug"}`,
			[]string{"VOS_ADDR=:8400", "VOS_DATA_DIR=/data", "VOS_LOG_LEVEL=warn"},
			Config{Addr: ":8400", DataDir: "/data", LogLevel: "warn"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			noDefaultFile(t)
			path := writeFile(t, tc.file)
			cfg, err := Load(append([]string{"VOS_CONFIG=" + path}, tc.env...))
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if cfg.File != path {
				t.Errorf("File = %q, want %q", cfg.File, path)
			}
			if cfg.Addr != tc.want.Addr || cfg.DataDir != tc.want.DataDir || cfg.LogLevel != tc.want.LogLevel {
				t.Errorf("got %+v, want %+v", cfg, tc.want)
			}
		})
	}
}

func TestLoadReadsDefaultPath(t *testing.T) {
	path := writeFile(t, `{"log_level": "debug"}`)
	useDefaultPath(t, path)
	cfg, err := Load(nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.LogLevel != "debug" || cfg.File != path {
		t.Fatalf("default file not used: %+v", cfg)
	}
}

func TestLoadMissingFile(t *testing.T) {
	t.Run("missing default file is fine", func(t *testing.T) {
		noDefaultFile(t)
		cfg, err := Load(nil)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if cfg.File != "" {
			t.Errorf("File = %q, want empty", cfg.File)
		}
	})
	t.Run("missing VOS_CONFIG file is an error", func(t *testing.T) {
		noDefaultFile(t)
		path := filepath.Join(t.TempDir(), "nope.json")
		_, err := Load([]string{"VOS_CONFIG=" + path})
		wantErrContaining(t, err, path, "does not exist", "VOS_CONFIG")
	})
	t.Run("empty VOS_CONFIG falls back to default path", func(t *testing.T) {
		noDefaultFile(t)
		if _, err := Load([]string{"VOS_CONFIG="}); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
	})
}

func TestLoadRejectsBadFiles(t *testing.T) {
	cases := []struct {
		name    string
		content string
		wants   []string
	}{
		{"unknown key", `{"adr": "127.0.0.1:8300"}`, []string{`"adr"`}},
		{"syntax error", "{\n  \"addr\": \"127.0.0.1:8300\",\n  \"log_level\" \"info\"\n}", []string{"line 3, column 15"}},
		{"truncated", "{\n  \"addr\": \"x\"", []string{"line 2", "unexpected end"}},
		{"wrong type", "{\n  \"addr\": 8300\n}", []string{"line 2", "addr", "expected a string"}},
		{"two objects", `{"addr": ":8300"} {"log_level": "info"}`, []string{"line 1, column 19", "after the JSON object"}},
		{"trailing garbage", "{}\nx", []string{"line 2, column 1", "after the JSON object"}},
		{"array", `[{"addr": ":8300"}]`, []string{"one JSON object"}},
		{"null", `null`, []string{"one JSON object"}},
		{"empty", "", []string{"one JSON object"}},
		{"too large", `{"addr": ":8300"}` + strings.Repeat(" ", maxFileSize), []string{"larger than"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			noDefaultFile(t)
			path := writeFile(t, tc.content)
			_, err := Load([]string{"VOS_CONFIG=" + path})
			wantErrContaining(t, err, append([]string{path}, tc.wants...)...)
		})
	}
}

func TestLoadAcceptsFileOfExactlyMaxSize(t *testing.T) {
	noDefaultFile(t)
	obj := `{"addr": ":8300"}`
	path := writeFile(t, obj+strings.Repeat(" ", maxFileSize-len(obj)))
	if _, err := Load([]string{"VOS_CONFIG=" + path}); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestLoadFilePermissions(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("file modes are not checked on Windows")
	}
	cases := []struct {
		mode    os.FileMode
		wantErr bool
	}{
		{0o644, false},
		{0o600, false},
		{0o666, true},
		{0o602, true},
	}
	for _, tc := range cases {
		t.Run(tc.mode.String(), func(t *testing.T) {
			noDefaultFile(t)
			path := writeFile(t, `{}`)
			if err := os.Chmod(path, tc.mode); err != nil {
				t.Fatal(err)
			}
			_, err := Load([]string{"VOS_CONFIG=" + path})
			if tc.wantErr {
				wantErrContaining(t, err, path, "world-writable")
			} else if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
		})
	}
}

func TestCheckOwner(t *testing.T) {
	cases := []struct {
		name          string
		fileUID, euid int
		wantErr       bool
	}{
		{"root file, root process", 0, 0, false},
		{"root file, service user", 0, 998, false},
		{"own file", 998, 998, false},
		{"foreign file", 1001, 998, true},
		{"service user file, root process", 998, 0, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := checkOwner(tc.fileUID, tc.euid)
			if !tc.wantErr {
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				return
			}
			wantErrContaining(t, err,
				fmt.Sprintf("owned by uid %d", tc.fileUID),
				fmt.Sprintf("(uid %d)", tc.euid),
				"chown")
		})
	}
}

// useEUID makes the owner check believe vos-core runs as euid.
func useEUID(t *testing.T, euid int) {
	t.Helper()
	old := geteuid
	geteuid = func() int { return euid }
	t.Cleanup(func() { geteuid = old })
}

// otherEUID returns a non-root uid different from the test user, or skips.
func otherEUID(t *testing.T) int {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("file owners are not checked on Windows")
	}
	if os.Geteuid() == 0 {
		t.Skip("files of root are always accepted, run as a normal user")
	}
	return os.Geteuid() + 1
}

func TestLoadFileOwner(t *testing.T) {
	other := otherEUID(t)
	t.Run("foreign owner is rejected", func(t *testing.T) {
		noDefaultFile(t)
		path := writeFile(t, `{}`)
		useEUID(t, other)
		_, err := Load([]string{"VOS_CONFIG=" + path})
		wantErrContaining(t, err,
			"config file "+path+": owned by uid "+strconv.Itoa(os.Geteuid()),
			fmt.Sprintf("(uid %d)", other), "chown")
	})
	t.Run("own file is accepted", func(t *testing.T) {
		noDefaultFile(t)
		path := writeFile(t, `{"log_level": "debug"}`)
		cfg, err := Load([]string{"VOS_CONFIG=" + path})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if cfg.LogLevel != "debug" {
			t.Errorf("file not used: %+v", cfg)
		}
	})
}

func TestLoadReportsOwnerAndEnvErrorsTogether(t *testing.T) {
	other := otherEUID(t)
	noDefaultFile(t)
	path := writeFile(t, `{}`)
	useEUID(t, other)
	_, err := Load([]string{"VOS_CONFIG=" + path, "VOS_LOG_LEVEL=verbose"})
	wantErrContaining(t, err, path, "owned by uid",
		`log_level: "verbose" is not one of debug, info, warn, error (from VOS_LOG_LEVEL)`)
	var joined interface{ Unwrap() []error }
	if !errors.As(err, &joined) {
		t.Fatalf("want joined error, got %T", err)
	}
}

func TestLoopbackOnly(t *testing.T) {
	cases := map[string]bool{
		"127.0.0.1:8300":        true,
		"127.0.0.2:8300":        true,
		"[::1]:8300":            true,
		"localhost:8300":        true,
		":8300":                 false,
		"0.0.0.0:8300":          false,
		"[::]:8300":             false,
		"192.168.1.10:8300":     false,
		"vereinos.example:8300": false,
		"8300":                  false,
	}
	for addr, want := range cases {
		if got := (Config{Addr: addr}).LoopbackOnly(); got != want {
			t.Errorf("LoopbackOnly(%q) = %v, want %v", addr, got, want)
		}
	}
	if !Defaults().LoopbackOnly() {
		t.Error("defaults must listen on loopback only")
	}
}

func TestValidate(t *testing.T) {
	cases := []struct {
		name    string
		mod     func(*Config)
		wantErr string
	}{
		{"defaults", func(*Config) {}, ""},
		{"addr without host", func(c *Config) { c.Addr = ":8300" }, ""},
		{"addr with host name", func(c *Config) { c.Addr = "localhost:8300" }, ""},
		{"addr ipv6", func(c *Config) { c.Addr = "[::1]:8300" }, ""},
		{"addr max port", func(c *Config) { c.Addr = "host:65535" }, ""},
		{"addr port only", func(c *Config) { c.Addr = "8300" }, `addr: "8300" is not host:port, e.g. 127.0.0.1:8300`},
		{"addr empty", func(c *Config) { c.Addr = "" }, `addr: "" is not host:port, e.g. 127.0.0.1:8300`},
		{"addr port zero", func(c *Config) { c.Addr = "host:0" }, `addr: "host:0" has an invalid port`},
		{"addr port too large", func(c *Config) { c.Addr = "host:70000" }, `addr: "host:70000" has an invalid port`},
		{"addr port not numeric", func(c *Config) { c.Addr = "host:abc" }, `addr: "host:abc" has an invalid port`},
		{"addr port with sign", func(c *Config) { c.Addr = "host:+80" }, `addr: "host:+80" has an invalid port`},
		{"addr port missing", func(c *Config) { c.Addr = "host:" }, `addr: "host:" has an invalid port`},
		{"log_level debug", func(c *Config) { c.LogLevel = "debug" }, ""},
		{"log_level info", func(c *Config) { c.LogLevel = "info" }, ""},
		{"log_level warn", func(c *Config) { c.LogLevel = "warn" }, ""},
		{"log_level error", func(c *Config) { c.LogLevel = "error" }, ""},
		{"log_level verbose", func(c *Config) { c.LogLevel = "verbose" }, `log_level: "verbose" is not one of debug, info, warn, error`},
		{"log_level upper case", func(c *Config) { c.LogLevel = "INFO" }, `log_level: "INFO"`},
		{"data_dir set", func(c *Config) { c.DataDir = "/srv/vereinos" }, ""},
		{"data_dir empty", func(c *Config) { c.DataDir = "" }, `data_dir: "" must not be empty`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c := Defaults()
			tc.mod(&c)
			err := c.Validate()
			if tc.wantErr == "" {
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				return
			}
			wantErrContaining(t, err, tc.wantErr)
		})
	}
}

func TestLoadNamesSourceOfEachError(t *testing.T) {
	cases := []struct {
		name string
		file string
		env  []string
		want string
	}{
		{"addr from env", `{}`, []string{"VOS_ADDR=8300"}, `addr: "8300" is not host:port, e.g. 127.0.0.1:8300 (from VOS_ADDR)`},
		{"addr from file", `{"addr": "8300"}`, nil, `addr: "8300" is not host:port, e.g. 127.0.0.1:8300 (from FILE)`},
		{"data_dir from file", `{"data_dir": ""}`, nil, `data_dir: "" must not be empty (from FILE)`},
		{"log_level from env", `{}`, []string{"VOS_LOG_LEVEL=verbose"}, `log_level: "verbose" is not one of debug, info, warn, error (from VOS_LOG_LEVEL)`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			noDefaultFile(t)
			path := writeFile(t, tc.file)
			_, err := Load(append([]string{"VOS_CONFIG=" + path}, tc.env...))
			wantErrContaining(t, err, strings.ReplaceAll(tc.want, "FILE", path))
		})
	}
}

func TestLoadReportsAllErrorsAtOnce(t *testing.T) {
	noDefaultFile(t)
	path := writeFile(t, `{"addr": "host:70000", "data_dir": ""}`)
	cfg, err := Load([]string{"VOS_CONFIG=" + path, "VOS_LOG_LEVEL=verbose"})
	wantErrContaining(t, err,
		`addr: "host:70000" has an invalid port, expected 1–65535 (from `+path+`)`,
		`data_dir: "" must not be empty (from `+path+`)`,
		`log_level: "verbose" is not one of debug, info, warn, error (from VOS_LOG_LEVEL)`,
	)
	if !reflect.DeepEqual(cfg, Config{}) {
		t.Errorf("want zero Config on error, got %+v", cfg)
	}
}

func TestLoadReportsFileAndEnvErrorsTogether(t *testing.T) {
	noDefaultFile(t)
	path := writeFile(t, `{"adr": ":8300"}`)
	_, err := Load([]string{"VOS_CONFIG=" + path, "VOS_ADDR=8300"})
	wantErrContaining(t, err, `"adr"`, `addr: "8300" is not host:port, e.g. 127.0.0.1:8300 (from VOS_ADDR)`)
	var joined interface{ Unwrap() []error }
	if !errors.As(err, &joined) {
		t.Fatalf("want joined error, got %T", err)
	}
}

func TestLoadCollectsUnknownEnv(t *testing.T) {
	noDefaultFile(t)
	cfg, err := Load([]string{
		"VOS_ADRR=x", "VOS_ZZZ=1", "VOS_ADRR=y", "VOS_EMPTY=", "VOS_ADDR=:8300", "OTHER=1", "VOSX=1",
		// Read by vos-core backup create, not unknown.
		"VOS_BACKUP_DIR=/var/backups/vereinos/core",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if want := []string{"VOS_ADRR", "VOS_ZZZ"}; !reflect.DeepEqual(cfg.UnknownEnv, want) {
		t.Fatalf("UnknownEnv = %q, want %q", cfg.UnknownEnv, want)
	}
	if cfg.Addr != ":8300" {
		t.Errorf("Addr = %q, want :8300", cfg.Addr)
	}
}

func TestSlogLevel(t *testing.T) {
	cases := map[string]slog.Level{
		"debug": slog.LevelDebug,
		"info":  slog.LevelInfo,
		"warn":  slog.LevelWarn,
		"error": slog.LevelError,
		"":      slog.LevelInfo,
	}
	for in, want := range cases {
		if got := (Config{LogLevel: in}).SlogLevel(); got != want {
			t.Errorf("SlogLevel(%q) = %v, want %v", in, got, want)
		}
	}
}

func TestMemberRetentionYears(t *testing.T) {
	if got := Defaults().MemberRetentionYears; got != 3 {
		t.Fatalf("default member_retention_years = %d, want 3", got)
	}
	cases := []struct {
		name string
		file string
		env  []string
		want int
	}{
		{"default", `{}`, nil, 3},
		{"file", `{"member_retention_years": 10}`, nil, 10},
		{"file zero", `{"member_retention_years": 0}`, nil, 0},
		{"env overrides file", `{"member_retention_years": 10}`, []string{"VOS_MEMBER_RETENTION_YEARS=5"}, 5},
		{"env zero", `{}`, []string{"VOS_MEMBER_RETENTION_YEARS=0"}, 0},
		{"null in file counts as unset", `{"member_retention_years": null}`, nil, 3},
		{"empty env counts as unset", `{"member_retention_years": 7}`, []string{"VOS_MEMBER_RETENTION_YEARS="}, 7},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			noDefaultFile(t)
			path := writeFile(t, tc.file)
			cfg, err := Load(append([]string{"VOS_CONFIG=" + path}, tc.env...))
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if cfg.MemberRetentionYears != tc.want {
				t.Fatalf("MemberRetentionYears = %d, want %d", cfg.MemberRetentionYears, tc.want)
			}
			if len(cfg.UnknownEnv) > 0 {
				t.Fatalf("UnknownEnv = %q, want none", cfg.UnknownEnv)
			}
		})
	}
}

func TestMemberRetentionYearsRejected(t *testing.T) {
	cases := []struct {
		name  string
		file  string
		env   []string
		wants []string
	}{
		{"file -1", `{"member_retention_years": -1}`, nil,
			[]string{`member_retention_years: "-1" is not a whole number from 0 to 10 (from FILE)`}},
		{"file 11", `{"member_retention_years": 11}`, nil,
			[]string{`member_retention_years: "11" is not a whole number from 0 to 10 (from FILE)`}},
		{"file text", `{"member_retention_years": "drei"}`, nil,
			[]string{"config file FILE: line 1, column", "member_retention_years: expected a whole number, got string"}},
		{"file fraction", `{"member_retention_years": 3.5}`, nil,
			[]string{"config file FILE:", "member_retention_years: expected a whole number"}},
		{"env -1", `{}`, []string{"VOS_MEMBER_RETENTION_YEARS=-1"},
			[]string{`member_retention_years: "-1" is not a whole number from 0 to 10 (from VOS_MEMBER_RETENTION_YEARS)`}},
		{"env 11", `{}`, []string{"VOS_MEMBER_RETENTION_YEARS=11"},
			[]string{`member_retention_years: "11" is not a whole number from 0 to 10 (from VOS_MEMBER_RETENTION_YEARS)`}},
		{"env text", `{}`, []string{"VOS_MEMBER_RETENTION_YEARS=drei"},
			[]string{`member_retention_years: "drei" is not a whole number from 0 to 10 (from VOS_MEMBER_RETENTION_YEARS)`}},
		{"env text with valid file value", `{"member_retention_years": 5}`, []string{"VOS_MEMBER_RETENTION_YEARS=drei"},
			[]string{`"drei" is not a whole number from 0 to 10 (from VOS_MEMBER_RETENTION_YEARS)`}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			noDefaultFile(t)
			path := writeFile(t, tc.file)
			cfg, err := Load(append([]string{"VOS_CONFIG=" + path}, tc.env...))
			wants := make([]string, len(tc.wants))
			for i, w := range tc.wants {
				wants[i] = strings.ReplaceAll(w, "FILE", path)
			}
			wantErrContaining(t, err, wants...)
			if !reflect.DeepEqual(cfg, Config{}) {
				t.Errorf("want zero Config on error, got %+v", cfg)
			}
		})
	}
}

func TestParsePublicURL(t *testing.T) {
	cases := []struct {
		raw     string
		want    string
		wantErr string
	}{
		{"http://localhost:8300", "http://localhost:8300", ""},
		{"http://localhost", "http://localhost", ""},
		{"http://LOCALHOST:5173/", "http://localhost:5173", ""},
		{"https://verein.example", "https://verein.example", ""},
		{"HTTPS://Verein.Example:8443/", "https://verein.example:8443", ""},
		{"https://verein.example:443", "https://verein.example", ""},
		{"http://localhost:80", "http://localhost", ""},
		{"https://xn--mnchen-3ya.example", "https://xn--mnchen-3ya.example", ""},
		{"http://192.168.1.5:8300", "", "not an IP address"},
		{"https://192.168.1.5", "", "not an IP address"},
		{"http://127.0.0.1:8300", "", "not an IP address"},
		{"https://[::1]:8443", "", "not an IP address"},
		{"ftp://verein.example", "", "must start with https://"},
		{"http://verein.example", "", "plain http is only allowed for http://localhost and http://<name>.localhost"},
		{"http://verein.localhost:8300", "http://verein.localhost:8300", ""},
		{"http://Verein.LOCALHOST", "http://verein.localhost", ""},
		{"http://a.b.localhost:80", "http://a.b.localhost", ""},
		{"http://localhost.example", "", "plain http is only allowed"},
		{"http://xlocalhost", "", "plain http is only allowed"},
		{"http://-x.localhost", "", "plain http is only allowed"},
		{"http://a..localhost", "", "plain http is only allowed"},
		{"http://verein.localhost.", "", "plain http is only allowed"},
		{"http://.localhost", "", "plain http is only allowed"},
		{"http://verein.localhost/pfad", "", "without path"},
		{"https://verein.example/vos", "", "without path"},
		{"https://verein.example/?a=1", "", "without path"},
		{"https://verein.example/#x", "", "without path"},
		{"https://user@verein.example", "", "without path"},
		{"https://verein.example:0", "", "invalid port"},
		{"https://verein.example:99999", "", "invalid port"},
		{"https://verein.example:", "", "invalid port"},
		{"https://-bad-.example", "", "invalid host name"},
		{"https://verein.example.", "", "invalid host name"},
		{"https://ver_ein.example", "", "invalid host name"},
		{"verein.example", "", "not an absolute URL"},
		{"", "", "not an absolute URL"},
		{"mailto:x@verein.example", "", "not an absolute URL"},
	}
	for _, tc := range cases {
		t.Run(tc.raw, func(t *testing.T) {
			u, err := ParsePublicURL(tc.raw)
			if tc.wantErr != "" {
				wantErrContaining(t, err, tc.wantErr)
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if u.String() != tc.want {
				t.Fatalf("got %q, want %q", u, tc.want)
			}
		})
	}
}

func TestPublicURL(t *testing.T) {
	if got := Defaults().PublicURL; got != "http://localhost:8300" {
		t.Fatalf("default public_url = %q", got)
	}
	cases := []struct {
		name    string
		file    string
		env     []string
		want    string
		wantErr string
	}{
		{"default", `{}`, nil, "http://localhost:8300", ""},
		{"file", `{"public_url": "https://verein.example"}`, nil, "https://verein.example", ""},
		{"env overrides file", `{"public_url": "https://a.example"}`, []string{"VOS_PUBLIC_URL=https://b.example"}, "https://b.example", ""},
		{"localhost subdomain from env", `{}`, []string{"VOS_PUBLIC_URL=http://verein.localhost:8300"}, "http://verein.localhost:8300", ""},
		{"ip from env", `{}`, []string{"VOS_PUBLIC_URL=http://192.168.1.5:8300"}, "",
			`public_url: "http://192.168.1.5:8300" must use a host name, not an IP address (WebAuthn does not accept IP addresses) (from VOS_PUBLIC_URL)`},
		{"ftp from file", `{"public_url": "ftp://verein.example"}`, nil, "",
			`public_url: "ftp://verein.example" must start with https:// (or http://localhost or http://<name>.localhost for development) (from FILE)`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			noDefaultFile(t)
			path := writeFile(t, tc.file)
			cfg, err := Load(append([]string{"VOS_CONFIG=" + path}, tc.env...))
			if tc.wantErr != "" {
				wantErrContaining(t, err, strings.ReplaceAll(tc.wantErr, "FILE", path))
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if cfg.PublicURL != tc.want || len(cfg.UnknownEnv) > 0 {
				t.Fatalf("PublicURL = %q (unknown env %q), want %q", cfg.PublicURL, cfg.UnknownEnv, tc.want)
			}
		})
	}
}

func TestParseTrustedProxies(t *testing.T) {
	cases := []struct {
		in      string
		want    string
		wantErr string
	}{
		{"10.0.0.5", "10.0.0.5/32", ""},
		{"::1", "::1/128", ""},
		{"172.18.0.0/16", "172.18.0.0/16", ""},
		{"fd00::/8", "fd00::/8", ""},
		{"::ffff:10.0.0.5", "10.0.0.5/32", ""},
		{"::ffff:10.0.0.0/104", "10.0.0.0/8", ""},
		{"0.0.0.0/0", "", "would trust every sender"},
		{"::/0", "", "would trust every sender"},
		{"::ffff:0.0.0.0/96", "", "would trust every sender"},
		{"10.0.0.5/8", "", "has host bits set; the network is written 10.0.0.0/8"},
		{"fe80::1%eth0", "", "must not contain a zone"},
		{"abc", "", "is not an IP address or CIDR network"},
		{"10.0.0.0/33", "", "is not an IP address or CIDR network"},
		{"", "", "is not an IP address or CIDR network"},
	}
	for _, tc := range cases {
		t.Run(tc.in, func(t *testing.T) {
			got, err := ParseTrustedProxies([]string{tc.in})
			if tc.wantErr != "" {
				wantErrContaining(t, err, strconv.Quote(tc.in), tc.wantErr)
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if len(got) != 1 || got[0].String() != tc.want {
				t.Fatalf("got %v, want [%s]", got, tc.want)
			}
		})
	}
	if _, err := ParseTrustedProxies([]string{"abc", "10.0.0.1", "::/0"}); err == nil || len(err.(interface{ Unwrap() []error }).Unwrap()) != 2 {
		t.Fatalf("want both bad entries reported, got %v", err)
	}
	if got, err := ParseTrustedProxies(nil); err != nil || len(got) != 0 {
		t.Fatalf("empty list: %v, %v", got, err)
	}
}

func TestTrustedProxies(t *testing.T) {
	if got := Defaults().TrustedProxies; len(got) != 0 {
		t.Fatalf("default trusted_proxies = %q, want none", got)
	}
	cases := []struct {
		name  string
		file  string
		env   []string
		want  []string
		wants []string
	}{
		{"default", `{}`, nil, nil, nil},
		{"file", `{"trusted_proxies": ["10.0.0.0/8", "::1"]}`, nil, []string{"10.0.0.0/8", "::1"}, nil},
		{"env with spaces", `{}`, []string{"VOS_TRUSTED_PROXIES= 10.0.0.1 , fd00::/8"}, []string{"10.0.0.1", "fd00::/8"}, nil},
		{"env with empty entries", `{}`, []string{"VOS_TRUSTED_PROXIES=10.0.0.1, ,,::1,"}, []string{"10.0.0.1", "::1"}, nil},
		{"env with only commas", `{"trusted_proxies": ["10.0.0.0/8"]}`, []string{"VOS_TRUSTED_PROXIES= , "}, []string{}, nil},
		{"env overrides file", `{"trusted_proxies": ["10.0.0.0/8"]}`, []string{"VOS_TRUSTED_PROXIES=192.0.2.1"}, []string{"192.0.2.1"}, nil},
		{"empty list in file", `{"trusted_proxies": []}`, nil, []string{}, nil},
		{"all bad entries from file", `{"trusted_proxies": ["0.0.0.0/0", "::/0", "10.0.0.5/8", "fe80::1%eth0", "abc"]}`, nil, nil, []string{
			`trusted_proxies: "0.0.0.0/0" would trust every sender; list the addresses or networks of the proxies (from FILE)`,
			`trusted_proxies: "::/0" would trust every sender`,
			`trusted_proxies: "10.0.0.5/8" has host bits set; the network is written 10.0.0.0/8 (from FILE)`,
			`trusted_proxies: "fe80::1%eth0" must not contain a zone`,
			`trusted_proxies: "abc" is not an IP address or CIDR network, e.g. 10.0.0.5 or 172.18.0.0/16 (from FILE)`,
		}},
		{"bad entry from env", `{}`, []string{"VOS_TRUSTED_PROXIES=10.0.0.1,abc"}, nil, []string{
			`trusted_proxies: "abc" is not an IP address or CIDR network, e.g. 10.0.0.5 or 172.18.0.0/16 (from VOS_TRUSTED_PROXIES)`,
		}},
		{"string instead of list", `{"trusted_proxies": "10.0.0.1"}`, nil, nil, []string{
			"config file FILE: line 1, column", "trusted_proxies: expected a list of strings, got string",
		}},
		{"number in list", `{"trusted_proxies": [1]}`, nil, nil, []string{
			"config file FILE: line 1, column", "trusted_proxies: expected a list of strings, got number",
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			noDefaultFile(t)
			path := writeFile(t, tc.file)
			cfg, err := Load(append([]string{"VOS_CONFIG=" + path}, tc.env...))
			if tc.wants != nil {
				wants := make([]string, len(tc.wants))
				for i, w := range tc.wants {
					wants[i] = strings.ReplaceAll(w, "FILE", path)
				}
				wantErrContaining(t, err, wants...)
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if !reflect.DeepEqual(cfg.TrustedProxies, tc.want) || len(cfg.UnknownEnv) > 0 {
				t.Fatalf("TrustedProxies = %q (unknown env %q), want %q", cfg.TrustedProxies, cfg.UnknownEnv, tc.want)
			}
		})
	}
}

func TestSupervisorSocket(t *testing.T) {
	abs := filepath.Join(t.TempDir(), "s.sock")
	if Defaults().SupervisorSocket != "" {
		t.Fatal("the core must not be connected to a supervisor by default")
	}
	noDefaultFile(t)
	quoted, _ := json.Marshal(abs)
	path := writeFile(t, `{"supervisor_socket": `+string(quoted)+`}`)
	cfg, err := Load([]string{"VOS_CONFIG=" + path})
	if err != nil || cfg.SupervisorSocket != abs {
		t.Fatalf("from file: %q, %v", cfg.SupervisorSocket, err)
	}
	other := abs + "2"
	if cfg, err = Load([]string{"VOS_CONFIG=" + path, "VOS_SUPERVISOR_SOCKET=" + other}); err != nil || cfg.SupervisorSocket != other || len(cfg.UnknownEnv) != 0 {
		t.Fatalf("env over file: %+v, %v", cfg, err)
	}

	for _, tc := range []struct {
		name, value string
		ok          bool
	}{
		{"empty is off", "", true},
		{"absolute", abs, true},
		{"relative", "run/s.sock", false},
		{"dot", "./s.sock", false},
		{"unclean", abs + "/../s.sock", false},
		{"too long", filepath.Join(abs, strings.Repeat("s", 120)), false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := Defaults()
			c.SupervisorSocket = tc.value
			err := c.Validate()
			if tc.ok {
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				return
			}
			wantErrContaining(t, err, `supervisor_socket: `, "is not an absolute, clean path")
		})
	}
	_, err = Load([]string{"VOS_CONFIG=" + path, "VOS_SUPERVISOR_SOCKET=run/s.sock"})
	wantErrContaining(t, err, `supervisor_socket: "run/s.sock" is not an absolute`, "(from VOS_SUPERVISOR_SOCKET)")
}

func TestReleaseURL(t *testing.T) {
	if Defaults().ReleaseURL != DefaultReleaseURL || !strings.HasPrefix(DefaultReleaseURL, "https://") {
		t.Fatalf("default %q", Defaults().ReleaseURL)
	}
	noDefaultFile(t)
	path := writeFile(t, `{"release_url": "https://mirror.example/vereinos"}`)
	cfg, err := Load([]string{"VOS_CONFIG=" + path})
	if err != nil || cfg.ReleaseURL != "https://mirror.example/vereinos" {
		t.Fatalf("from file: %q, %v", cfg.ReleaseURL, err)
	}
	if cfg, err = Load([]string{"VOS_CONFIG=" + path, "VOS_RELEASE_URL=https://other.example/r"}); err != nil || cfg.ReleaseURL != "https://other.example/r" || len(cfg.UnknownEnv) != 0 {
		t.Fatalf("env over file: %+v, %v", cfg, err)
	}
	for v, ok := range map[string]bool{
		"https://github.com/vereinos/vereinos/releases/download": true,
		"http://github.com/vereinos/vereinos/releases/download":  false,
		"https://":                       false,
		"https://x.example/r?token=1":    false,
		"https://x.example/r#a":          false,
		"file:///var/lib/vereinos/rel":   false,
		"https://user@x.example/release": false,
	} {
		c := Defaults()
		c.ReleaseURL = v
		if err := c.Validate(); (err == nil) != ok || err != nil && !strings.Contains(err.Error(), "release_url") {
			t.Errorf("%s: %v", v, err)
		}
	}
}
