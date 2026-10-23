package main

import (
	"errors"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"codeberg.org/oerm/vereinos/core/internal/config"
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

// TestMain lets TestMainExitCode run main() in a child process.
func TestMain(m *testing.M) {
	if os.Getenv("VOS_CORE_TEST_RUN_MAIN") == "1" {
		main()
		os.Exit(0)
	}
	os.Exit(m.Run())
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
