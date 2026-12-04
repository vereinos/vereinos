// Command vos-testcore is the test core of the browser check
// (scripts/browsercheck, docs/browserpruefung.md): the real ingress proxy
// of the core in front of one module, with a made-up OIDC provider, member
// directory, top bar and module menu for one made-up person, and made-up
// departments, register and memberships for the fees (register.go). It is
// a test tool only:
// it listens on 127.0.0.1:8399 and nowhere else, keeps its keys in memory
// and is never part of a release (scripts/release, packaging/build-deb).
//
// Usage:
//
//	vos-testcore -manifest module.json -secret-file <file> [-rights a,b] [-partial-rights c] [-mixed-rights d] [-auditor-rights e] [-co-auditor-rights f] [-confirm-rights g] [-selftest-socket <path> [-group <dir>] [-selfservice <dir>]]
//	vos-testcore probe [-members-optional]    exit 0: module ready, 1: not yet, 3: set-up broken
//
// -rights may be empty only for a module without provides.rights.
// probe -members-optional: ready without a call of the member directory.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"
)

// Addr is the only address the test core listens on; PublicURL is the
// address the browser uses for it (Chromium resolves *.localhost to the
// loopback interface itself).
const (
	Addr      = "127.0.0.1:8399"
	PublicURL = "http://localhost:8399"
)

func main() {
	log := slog.New(slog.NewJSONHandler(os.Stderr, nil))
	if len(os.Args) > 1 && os.Args[1] == "probe" {
		os.Exit(probeCmd(os.Stdout, os.Args[2:]))
	}
	if err := run(log, os.Args[1:]); err != nil {
		log.Error("vos-testcore: stopped", "err", err)
		os.Exit(1)
	}
}

// checkAddr refuses every listen address but Addr: the test core signs
// anyone in without asking and must not be reachable from outside.
func checkAddr(addr string) error {
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return fmt.Errorf("listen address %q: %w", addr, err)
	}
	if host != "127.0.0.1" || port != "8399" {
		return fmt.Errorf("listen address %q refused: the test core listens on %s only", addr, Addr)
	}
	return nil
}

func run(log *slog.Logger, args []string) error {
	fs := flag.NewFlagSet("vos-testcore", flag.ContinueOnError)
	addr := fs.String("addr", Addr, "listen address; only "+Addr+" is accepted")
	manifestPath := fs.String("manifest", "", "module.json of the module under test")
	secretFile := fs.String("secret-file", "", "file with the OIDC client secret of the module")
	topbarJS := fs.String("topbar", "/sdk/topbar.v1.js", "the built top bar script (web/topbar)")
	navJS := fs.String("nav", "/sdk/nav.v1.js", "the built module menu script (web/topbar)")
	rights := fs.String("rights", "", "comma-separated rights of the test person, from provides.rights; empty only without provides.rights")
	partialRights := fs.String("partial-rights", "", "comma-separated rights of Kai (cookie kai), from provides.rights; empty: none")
	mixedRights := fs.String("mixed-rights", "", "comma-separated rights of Lea (cookie lea), from provides.rights; empty: none")
	auditorRights := fs.String("auditor-rights", "", "comma-separated rights of Ina (cookie ina), from provides.rights; empty: none")
	coAuditorRights := fs.String("co-auditor-rights", "", "comma-separated rights of Ole (cookie ole), from provides.rights; empty: none")
	confirmRights := fs.String("confirm-rights", "", "comma-separated rights of Vera (cookie vera), from provides.rights; empty: none")
	socket := fs.String("selftest-socket", "", "unix socket for the self-test page; empty: no self-test")
	groupDir := fs.String("group", "", "directory of the manifests of the menu group (sdk/testdata/group), served with the self-test; empty: none")
	selfServiceDir := fs.String("selfservice", "", "directory of the manifests of \"For me\" (sdk/testdata/selfservice), served with the self-test; empty: none")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if err := checkAddr(*addr); err != nil {
		return err
	}
	secret, err := readSecret(*secretFile)
	if err != nil {
		return err
	}
	cfg := Config{ManifestPath: *manifestPath, Secret: secret, TopbarJS: *topbarJS, NavJS: *navJS, Rights: splitRights(*rights), PartialRights: splitRights(*partialRights), MixedRights: splitRights(*mixedRights),
		AuditorRights: splitRights(*auditorRights), CoAuditorRights: splitRights(*coAuditorRights),
		ConfirmRights: splitRights(*confirmRights), Logger: log}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, os.Interrupt)
	defer stop()
	if *socket != "" {
		up, closeSelftest, err := serveSelftest(*socket, log)
		if err != nil {
			return err
		}
		defer closeSelftest()
		cfg.SelftestUpstream = up
		cfg.GroupDir = *groupDir
		cfg.SelfServiceDir = *selfServiceDir
	}
	tc, err := New(cfg)
	if err != nil {
		return err
	}
	defer tc.Close()

	srv := &http.Server{
		Handler:           tc.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      35 * time.Second,
		IdleTimeout:       120 * time.Second,
		MaxHeaderBytes:    32 << 10,
		ErrorLog:          slog.NewLogLogger(log.Handler(), slog.LevelWarn),
	}
	ln, err := net.Listen("tcp4", *addr)
	if err != nil {
		return fmt.Errorf("listen: %w", err)
	}
	errc := make(chan error, 1)
	go func() { errc <- srv.Serve(ln) }()
	log.Info("vos-testcore: listening", "addr", ln.Addr().String(), "module", tc.moduleID, "module_url", tc.moduleURL)
	select {
	case err := <-errc:
		return err
	case <-ctx.Done():
	}
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	return srv.Shutdown(shutdownCtx)
}

// readSecret reads the client secret from its file, never from the
// environment.
func readSecret(path string) (string, error) {
	if path == "" {
		return "", errors.New("-secret-file is required")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return "", fmt.Errorf("read client secret: %w", err)
	}
	s := strings.TrimSpace(string(data))
	if s == "" {
		return "", errors.New("client secret file is empty")
	}
	return s, nil
}

// probeCmd is "vos-testcore probe [-members-optional]"; a wrong argument
// is exit 3, the set-up is broken.
func probeCmd(out io.Writer, args []string) int {
	fs := flag.NewFlagSet("vos-testcore probe", flag.ContinueOnError)
	fs.SetOutput(out)
	optional := fs.Bool("members-optional", false, "ready without a call of the member directory (modules that call it only on demand)")
	if err := fs.Parse(args); err != nil || fs.NArg() > 0 {
		return 3
	}
	return probe(out, "http://"+Addr+StatusPath, *optional)
}

// probe asks the running test core whether the module is ready and prints
// the answer: exit 0 ready, 1 not yet, 3 the set-up is broken (the module
// signs in with a wrong secret), which waiting does not fix.
func probe(out io.Writer, url string, membersOptional bool) int {
	c := &http.Client{Timeout: 3 * time.Second}
	resp, err := c.Get(url)
	if err != nil {
		fmt.Fprintln(out, "test core not reachable")
		return 1
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<10))
	fmt.Fprintln(out, strings.TrimSpace(string(body)))
	st, err := parseStatus(body)
	if err != nil {
		return 1
	}
	return st.exitCode(membersOptional)
}

// splitRights splits a comma-separated list of rights, dropping blanks.
func splitRights(list string) []string {
	var rs []string
	for r := range strings.SplitSeq(list, ",") {
		if r = strings.TrimSpace(r); r != "" {
			rs = append(rs, r)
		}
	}
	return rs
}
