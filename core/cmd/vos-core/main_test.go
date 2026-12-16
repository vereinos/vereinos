package main

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/vereinos/vereinos/core/internal/config"
	"github.com/vereinos/vereinos/core/internal/version"
)

func TestPrintConfigErrors(t *testing.T) {
	cases := []struct {
		name string
		err  error
		want string
	}{
		{"single", errors.New("addr: bad"),
			"vos-core: invalid configuration:\n  - addr: bad\n"},
		{"nested joins become one line each",
			errors.Join(errors.New("config file x: bad"), errors.Join(errors.New("addr: bad"), errors.New("log_level: bad"))),
			"vos-core: invalid configuration:\n  - config file x: bad\n  - addr: bad\n  - log_level: bad\n"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var b strings.Builder
			printConfigErrors(&b, tc.err)
			if b.String() != tc.want {
				t.Fatalf("got:\n%s\nwant:\n%s", b.String(), tc.want)
			}
		})
	}
}

func TestLogStartup(t *testing.T) {
	const (
		netWarn = "vos-core is reachable from the network"
		envWarn = "unknown VOS_ environment variables"
		summary = "vos-core configuration"
	)
	cases := []struct {
		name     string
		addr     string
		level    string
		unknown  []string
		want     []string
		wantNot  []string
		wantLast slog.Level
	}{
		{"network warning survives log_level error", "0.0.0.0:8300", "error", nil,
			[]string{netWarn, "addr=0.0.0.0:8300"}, []string{summary, envWarn}, slog.LevelError},
		{"unknown env warning survives log_level error", "127.0.0.1:8300", "error", []string{"VOS_ADRR"},
			[]string{envWarn, "VOS_ADRR"}, []string{summary, netWarn}, slog.LevelError},
		{"both warnings and summary at info", ":8300", "info", []string{"VOS_ADRR"},
			[]string{netWarn, envWarn, summary, "config_file=none", "public_url=http://localhost:8300", "trusted_proxies=[]"}, nil, slog.LevelInfo},
		{"loopback without unknown env logs only the summary", "127.0.0.1:8300", "info", nil,
			[]string{summary}, []string{netWarn, envWarn}, slog.LevelInfo},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cfg := config.Defaults()
			cfg.Addr, cfg.LogLevel, cfg.UnknownEnv = tc.addr, tc.level, tc.unknown
			// Starts at the default level (info), like the process-wide logger.
			var lv slog.LevelVar
			var b strings.Builder
			l := slog.New(slog.NewTextHandler(&b, &slog.HandlerOptions{Level: &lv}))
			logStartup(l, lv.Set, cfg)
			out := b.String()
			for _, w := range tc.want {
				if !strings.Contains(out, w) {
					t.Errorf("output lacks %q:\n%s", w, out)
				}
			}
			for _, w := range tc.wantNot {
				if strings.Contains(out, w) {
					t.Errorf("output unexpectedly contains %q:\n%s", w, out)
				}
			}
			if lv.Level() != tc.wantLast {
				t.Errorf("level after startup = %v, want %v", lv.Level(), tc.wantLast)
			}
		})
	}
}

// TestMain lets tests run main() in a child process. The flags of the
// test binary (-test.run=^$) are not arguments of vos-core; arguments for
// main follow "--".
func TestMain(m *testing.M) {
	if os.Getenv("VOS_CORE_TEST_RUN_MAIN") == "1" {
		os.Args = childArgs(os.Args)
		main()
		os.Exit(0)
	}
	os.Exit(m.Run())
}

// childArgs keeps the program name and what follows "--".
func childArgs(args []string) []string {
	out := args[:1:1]
	if i := slices.Index(args, "--"); i > 0 {
		out = append(out, args[i+1:]...)
	}
	return out
}

func TestDispatch(t *testing.T) {
	cases := []struct {
		args       []string
		code       int
		serve      bool
		stdout     string // exact; "usage" stands for the usage
		stderrHas  string
		wantStderr bool
	}{
		{args: nil, serve: true},
		{args: []string{"version"}, stdout: version.Version + "\n"},
		{args: []string{"--version"}, stdout: version.Version + "\n"},
		{args: []string{"help"}, stdout: "usage"},
		{args: []string{"-h"}, stdout: "usage"},
		{args: []string{"--help"}, stdout: "usage"},
		{args: []string{"bakup"}, code: exitUsage, stderrHas: `vos-core: unknown command "bakup"`, wantStderr: true},
		{args: []string{"--foo"}, code: exitUsage, stderrHas: `vos-core: unknown command "--foo"`, wantStderr: true},
		{args: []string{"version", "x"}, code: exitUsage, stderrHas: `vos-core: unknown command "version"`, wantStderr: true},
		{args: []string{"-version"}, code: exitUsage, stderrHas: "unknown command", wantStderr: true},
		{args: []string{""}, code: exitUsage, stderrHas: "unknown command", wantStderr: true},
	}
	for _, tc := range cases {
		t.Run(strings.Join(tc.args, " "), func(t *testing.T) {
			var stdout, stderr strings.Builder
			env := recoverEnv{stdout: &stdout, stderr: &stderr, euid: func() int { t.Fatal("euid called"); return 0 }}
			code, serve := dispatch(tc.args, env)
			if code != tc.code || serve != tc.serve {
				t.Fatalf("dispatch = %d, %v; want %d, %v", code, serve, tc.code, tc.serve)
			}
			want := tc.stdout
			if want == "usage" {
				want = coreUsage
			}
			if stdout.String() != want {
				t.Errorf("stdout = %q, want %q", stdout.String(), want)
			}
			if !tc.wantStderr {
				if stderr.Len() != 0 {
					t.Errorf("stderr = %q, want empty", stderr.String())
				}
				return
			}
			if !strings.Contains(stderr.String(), tc.stderrHas) || !strings.HasSuffix(stderr.String(), coreUsage) {
				t.Errorf("stderr = %q, want %q and the usage", stderr.String(), tc.stderrHas)
			}
		})
	}
}

// subcommands are the commands of coreUsage that take arguments.
var subcommands = []string{"recover", "oidc-client", "audit", "inbox", "ingress", "module-health", "external-login", "tls", "config", "backup"}

// TestSubcommandHelp: after a subcommand only -h and --help show the help;
// a bare "help" is an ordinary argument there, as in vos and vos-supervisor.
func TestSubcommandHelp(t *testing.T) {
	for _, cmd := range subcommands {
		for _, arg := range []string{"-h", "--help", "help"} {
			t.Run(cmd+" "+arg, func(t *testing.T) {
				f := newRecoverFixture(t)
				var stdout, stderr strings.Builder
				code, serve := dispatch([]string{cmd, arg}, recoverEnv{
					environ: f.environ,
					stdout:  &stdout,
					stderr:  &stderr,
					euid:    os.Geteuid,
					now:     func() time.Time { return f.now },
				})
				out := stdout.String() + stderr.String()
				if serve {
					t.Fatal("dispatch wants to serve")
				}
				if arg == "help" {
					if code == 0 {
						t.Fatalf("exit 0, want an error; output:\n%s", out)
					}
					return
				}
				if code != 0 || !strings.Contains(out, "usage:") {
					t.Fatalf("exit %d, want 0 and the help; output:\n%s", code, out)
				}
			})
		}
	}
}

func TestModuleHealthHelpIsModuleID(t *testing.T) {
	f := newRecoverFixture(t)
	var stdout, stderr strings.Builder
	code, _ := dispatch([]string{"module-health", "help"}, recoverEnv{environ: f.environ, stdout: &stdout, stderr: &stderr, euid: os.Geteuid, now: func() time.Time { return f.now }})
	if code != exitConfig || stdout.Len() != 0 || !strings.Contains(stderr.String(), `there is no module "help"`) {
		t.Fatalf("exit %d, stdout %q, stderr %q; want 2 and the unknown module", code, stdout.String(), stderr.String())
	}
}

func TestUsageNamesEveryCommand(t *testing.T) {
	for _, cmd := range append(slices.Clone(subcommands), "version", "help") {
		if !strings.Contains(coreUsage, "vos-core "+cmd+" ") && !strings.Contains(coreUsage, "vos-core "+cmd+"\n") {
			t.Errorf("usage lacks %s", cmd)
		}
	}
	for _, s := range []string{"without arguments", "Exit codes:"} {
		if !strings.Contains(coreUsage, s) {
			t.Errorf("usage lacks %q", s)
		}
	}
}

// TestMainUnknownCommand runs the built program: an unknown command ends
// before the configuration is loaded, the startup is logged or the data
// directory is locked.
func TestMainUnknownCommand(t *testing.T) {
	dir := t.TempDir()
	// A valid configuration: without the check the server would start.
	cfgFile := filepath.Join(t.TempDir(), "core.json")
	if err := os.WriteFile(cfgFile, []byte(`{}`), 0o600); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^$", "--", "bakup")
	cmd.Env = []string{"VOS_CORE_TEST_RUN_MAIN=1", "VOS_DATA_DIR=" + dir, "VOS_ADDR=127.0.0.1:0", "VOS_CONFIG=" + cfgFile}
	var stdout, stderr strings.Builder
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	var exit *exec.ExitError
	if !errors.As(err, &exit) || exit.ExitCode() != exitUsage {
		t.Fatalf("exit = %v, want code %d; stderr:\n%s", err, exitUsage, stderr.String())
	}
	if !strings.Contains(stderr.String(), `unknown command "bakup"`) || strings.Contains(stderr.String(), "vos-core configuration") {
		t.Errorf("stderr:\n%s", stderr.String())
	}
	if stdout.Len() != 0 {
		t.Errorf("stdout = %q, want empty", stdout.String())
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Errorf("data directory holds %v, want nothing (no core.lock)", entries)
	}
}

func TestChildArgs(t *testing.T) {
	cases := []struct{ in, want []string }{
		{[]string{"bin", "-test.run=^$"}, []string{"bin"}},
		{[]string{"bin", "-test.run=^$", "--", "backup", "create"}, []string{"bin", "backup", "create"}},
		{[]string{"bin", "-test.run=^$", "--"}, []string{"bin"}},
	}
	for _, tc := range cases {
		if got := childArgs(tc.in); !slices.Equal(got, tc.want) {
			t.Errorf("childArgs(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestMainRejectsBadPublicURL(t *testing.T) {
	cases := []struct {
		url, want string
	}{
		{"http://192.168.1.5:8300", `public_url: "http://192.168.1.5:8300" must use a host name, not an IP address`},
		{"ftp://verein.example", `public_url: "ftp://verein.example" must start with https://`},
	}
	for _, tc := range cases {
		t.Run(tc.url, func(t *testing.T) {
			cfgFile := filepath.Join(t.TempDir(), "core.json")
			if err := os.WriteFile(cfgFile, []byte(`{}`), 0o600); err != nil {
				t.Fatal(err)
			}
			cmd := exec.Command(os.Args[0], "-test.run=^$")
			cmd.Env = []string{
				"VOS_CORE_TEST_RUN_MAIN=1",
				"VOS_CONFIG=" + cfgFile,
				"VOS_DATA_DIR=" + t.TempDir(),
				"VOS_ADDR=127.0.0.1:0",
				"VOS_PUBLIC_URL=" + tc.url,
			}
			var stderr strings.Builder
			cmd.Stderr = &stderr
			err := cmd.Run()
			var exit *exec.ExitError
			if !errors.As(err, &exit) || exit.ExitCode() != exitConfig {
				t.Fatalf("exit = %v, want code %d; stderr:\n%s", err, exitConfig, stderr.String())
			}
			if !strings.Contains(stderr.String(), "vos-core: invalid configuration:") || !strings.Contains(stderr.String(), tc.want) {
				t.Fatalf("stderr lacks %q:\n%s", tc.want, stderr.String())
			}
		})
	}
}

func TestSetupCodeLoggerIgnoresLogLevel(t *testing.T) {
	old := slog.SetLogLoggerLevel(slog.LevelError)
	t.Cleanup(func() { slog.SetLogLoggerLevel(old) })
	var b strings.Builder
	setupCodeLogger(&b).Warn("setup", "code", "X")
	setupCodeLogger(&b).Info("noise")
	if !strings.Contains(b.String(), "code=X") || strings.Contains(b.String(), "noise") {
		t.Fatalf("output = %q, want the warning only", b.String())
	}
}
