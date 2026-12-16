// Command finanzen is the club treasury of VereinOS (Vereinskasse):
// settings, fiscal years, accounts with their opening balances, the cash
// book with drafts and a daily purge and anchor run, signed in over the
// core.
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/vereinos/vereinos/modules/finanzen/internal/api"
	"github.com/vereinos/vereinos/modules/finanzen/internal/approvalnotice"
	"github.com/vereinos/vereinos/modules/finanzen/internal/coredir"
	"github.com/vereinos/vereinos/modules/finanzen/internal/daily"
	"github.com/vereinos/vereinos/modules/finanzen/internal/inbox"
	"github.com/vereinos/vereinos/modules/finanzen/internal/notify"
	"github.com/vereinos/vereinos/modules/finanzen/internal/session"
	"github.com/vereinos/vereinos/modules/finanzen/internal/store"
	"github.com/vereinos/vereinos/sdk/vosauth"
	"github.com/vereinos/vereinos/sdk/vosdatakey"
)

// config is the environment of the module (docs/supervisor.md).
type config struct {
	moduleID, version            string
	coreURL, moduleURL           string
	issuer, clientID, secretFile string
	addr, dataDir                string
	// dataKeyFile holds the data key of the core (sdk/datenschluessel.md),
	// restoredAtFile the restore marker of the supervisor.
	dataKeyFile, restoredAtFile string
}

func configFromEnv(getenv func(string) string) config {
	or := func(key, def string) string {
		if v := getenv(key); v != "" {
			return v
		}
		return def
	}
	return config{
		moduleID:       or("VOS_MODULE_ID", "finanzen"),
		version:        or("VOS_MODULE_VERSION", "dev"),
		coreURL:        strings.TrimRight(getenv("VOS_CORE_URL"), "/"),
		moduleURL:      strings.TrimRight(getenv("VOS_MODULE_URL"), "/"),
		issuer:         strings.TrimRight(getenv("VOS_OIDC_ISSUER"), "/"),
		clientID:       getenv("VOS_OIDC_CLIENT_ID"),
		secretFile:     getenv("VOS_OIDC_CLIENT_SECRET_FILE"),
		addr:           or("FINANZEN_ADDR", ":8080"),
		dataDir:        or("FINANZEN_DATA", "/data"),
		dataKeyFile:    getenv("VOS_DATA_KEY_FILE"),
		restoredAtFile: getenv("VOS_RESTORED_AT_FILE"),
	}
}

// signInConfigured reports whether everything for the sign-in is there.
func (c config) signInConfigured() bool {
	return c.coreURL != "" && c.moduleURL != "" && c.issuer != "" && c.clientID != "" && c.secretFile != ""
}

// readSecret reads the client secret from its file, never from the
// environment.
func readSecret(path string) (string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", fmt.Errorf("read client secret: %w", err)
	}
	secret := strings.TrimSpace(string(data))
	if secret == "" {
		return "", errors.New("client secret file is empty")
	}
	return secret, nil
}

// coreClient calls the core over VOS_CORE_URL only: no proxy from the
// environment, short time limits, few connections.
func coreClient() *http.Client {
	return &http.Client{
		Timeout: 15 * time.Second,
		Transport: &http.Transport{
			Proxy:                  nil,
			DialContext:            (&net.Dialer{Timeout: 5 * time.Second}).DialContext,
			ResponseHeaderTimeout:  10 * time.Second,
			MaxIdleConns:           2,
			MaxConnsPerHost:        4,
			IdleConnTimeout:        60 * time.Second,
			MaxResponseHeaderBytes: 64 << 10,
		},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
}

func main() {
	log := slog.New(slog.NewJSONHandler(os.Stderr, nil))
	slog.SetDefault(log)
	if err := run(log); err != nil {
		log.Error("finanzen: stopped", "err", err)
		os.Exit(1)
	}
}

func run(log *slog.Logger) error {
	cfg := configFromEnv(os.Getenv)
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, os.Interrupt)
	defer stop()

	// Without a valid data key the module runs on (key_unavailable); the
	// error names no key material.
	key, err := vosdatakey.Load(cfg.dataKeyFile)
	if err != nil {
		log.Warn("finanzen: no data key", "err", err)
		key = nil
	}
	st, err := store.Open(ctx, filepath.Join(cfg.dataDir, "finanzen.db"), store.Options{Key: key, RestoredAtFile: cfg.restoredAtFile})
	if err != nil {
		return err
	}
	defer st.Close()
	if ks := st.KeyState(); ks == store.KeyChanged {
		log.Error("finanzen: the data key differs from the one of the first start; restore core.key from the backup of the core", "key_state", string(ks))
	} else {
		log.Info("finanzen: data key", "key_state", string(ks))
	}
	if cfg.restoredAtFile == "" {
		log.Warn("finanzen: VOS_RESTORED_AT_FILE missing, a restore of the data goes unnoticed")
	}

	client := coreClient()
	apiCfg := api.Config{Store: st, ModuleID: cfg.moduleID, Version: cfg.version, Logger: log, CorePublicURL: cfg.issuer}
	var sender *notify.Sender
	var fetcher *inbox.Fetcher
	if cfg.coreURL != "" && cfg.issuer != "" {
		keys := vosauth.NewCache(cfg.coreURL+"/oidc/jwks", client, nil, func(err error) {
			log.Warn("finanzen: loading the JWKS of the core failed", "err", err)
		})
		apiCfg.Calls = vosauth.CallGuard{Keys: keys, Issuer: cfg.issuer, ModuleID: cfg.moduleID}
		if cfg.signInConfigured() {
			secret, err := readSecret(cfg.secretFile)
			if err != nil {
				return err
			}
			apiCfg.Sessions = session.New(session.Config{
				Issuer: cfg.issuer, CoreURL: cfg.coreURL, ModuleURL: cfg.moduleURL,
				ClientID: cfg.clientID, ClientSecret: secret, Keys: keys, Client: client, Logger: log,
			})
			apiCfg.Directory = coredir.New(coredir.Config{CoreURL: cfg.coreURL, ClientID: cfg.clientID, ClientSecret: secret, Client: client, Logger: log})
			sender = notify.New(notify.Config{CoreURL: cfg.coreURL, ClientID: cfg.clientID, ClientSecret: secret, Client: client})
			inboxCfg := inbox.Config{CoreURL: cfg.coreURL, ClientID: cfg.clientID, ClientSecret: secret, Client: client, Store: st, Logger: log}
			if sender != nil {
				inboxCfg.Notifier = sender
			}
			fetcher = inbox.New(inboxCfg)
			apiCfg.Inbox = fetcher
		}
	} else {
		log.Warn("finanzen: VOS_CORE_URL or VOS_OIDC_ISSUER missing, /vos/* refuses every call")
	}
	if apiCfg.Sessions == nil {
		log.Warn("finanzen: sign-in is not configured, /login and /api answer 503 and no monthly anchor is sent")
	}

	if sender != nil {
		// Only then: a nil *notify.Sender must not become a non-nil interface.
		apiCfg.Notifier = sender
	}
	apiCfg.ModuleURL = cfg.moduleURL
	// One notice for the requests and the daily run: both update whether
	// the core takes finanzen.approval.
	approvals := approvalnotice.New(apiCfg.Notifier, cfg.moduleURL)
	apiCfg.Approvals = approvals
	srv := &http.Server{
		Handler:           api.New(apiCfg),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       120 * time.Second,
		MaxHeaderBytes:    32 << 10,
		ErrorLog:          slog.NewLogLogger(log.Handler(), slog.LevelWarn),
	}
	ln, err := net.Listen("tcp", cfg.addr)
	if err != nil {
		return fmt.Errorf("listen: %w", err)
	}
	errc := make(chan error, 1)
	go func() { errc <- srv.Serve(ln) }()
	tick := time.NewTicker(daily.Every)
	defer tick.Stop()
	// A nil *notify.Sender must not become a non-nil interface.
	var notifier daily.Notifier
	if sender != nil {
		notifier = sender
	}
	// A nil *inbox.Fetcher must not become a non-nil interface either.
	var inboxFetcher daily.InboxFetcher
	if fetcher != nil {
		inboxFetcher = fetcher
	}
	go daily.Loop(ctx, st, notifier, approvals, inboxFetcher, log, tick.C)
	log.Info("finanzen: listening", "addr", ln.Addr().String(), "version", cfg.version)

	select {
	case err := <-errc:
		return err
	case <-ctx.Done():
	}
	log.Info("finanzen: shutting down")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		return fmt.Errorf("shutdown: %w", err)
	}
	return nil
}
