// Command spenden is the donations module of VereinOS: club data, the
// notices of the tax office and, in later steps, donors, donations and
// donation receipts, signed in over the core.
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

	"github.com/vereinos/vereinos/modules/spenden/internal/api"
	"github.com/vereinos/vereinos/modules/spenden/internal/coredir"
	"github.com/vereinos/vereinos/modules/spenden/internal/daily"
	"github.com/vereinos/vereinos/modules/spenden/internal/notify"
	"github.com/vereinos/vereinos/modules/spenden/internal/receiptmail"
	"github.com/vereinos/vereinos/modules/spenden/internal/session"
	"github.com/vereinos/vereinos/modules/spenden/internal/store"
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
		moduleID:       or("VOS_MODULE_ID", "spenden"),
		version:        or("VOS_MODULE_VERSION", "dev"),
		coreURL:        strings.TrimRight(getenv("VOS_CORE_URL"), "/"),
		moduleURL:      strings.TrimRight(getenv("VOS_MODULE_URL"), "/"),
		issuer:         strings.TrimRight(getenv("VOS_OIDC_ISSUER"), "/"),
		clientID:       getenv("VOS_OIDC_CLIENT_ID"),
		secretFile:     getenv("VOS_OIDC_CLIENT_SECRET_FILE"),
		addr:           or("SPENDEN_ADDR", ":8080"),
		dataDir:        or("SPENDEN_DATA", "/data"),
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

// mailWorker is the worker of the mail "receipt ready", or nil without
// module URL, core URL or secret: the rows then stay PENDING.
func mailWorker(cfg config, secret string, st *store.Store, dir *coredir.Client, client *http.Client, log *slog.Logger) *receiptmail.Worker {
	sender := receiptmail.New(receiptmail.Config{CoreURL: cfg.coreURL, ClientID: cfg.clientID, ClientSecret: secret, Client: client})
	if sender == nil || cfg.moduleURL == "" {
		return nil
	}
	return &receiptmail.Worker{Store: st, Directory: dir, Mailer: sender, ModuleURL: cfg.moduleURL, Log: log}
}

func main() {
	log := slog.New(slog.NewJSONHandler(os.Stderr, nil))
	slog.SetDefault(log)
	if err := run(log); err != nil {
		log.Error("spenden: stopped", "err", err)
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
		log.Warn("spenden: no data key", "err", err)
		key = nil
	}
	st, err := store.Open(ctx, filepath.Join(cfg.dataDir, "spenden.db"), store.Options{Key: key, RestoredAtFile: cfg.restoredAtFile})
	if err != nil {
		return err
	}
	defer st.Close()
	if ks := st.KeyState(); ks == store.KeyChanged {
		log.Error("spenden: the data key differs from the one of the first start; restore core.key from the backup of the core", "key_state", string(ks))
	} else {
		log.Info("spenden: data key", "key_state", string(ks))
	}
	if cfg.restoredAtFile == "" {
		log.Warn("spenden: VOS_RESTORED_AT_FILE missing, a restore of the data goes unnoticed")
	}

	client := coreClient()
	apiCfg := api.Config{Store: st, ModuleID: cfg.moduleID, Version: cfg.version, Logger: log, CorePublicURL: cfg.issuer}
	var sender *notify.Sender
	var mails *receiptmail.Worker
	if cfg.coreURL != "" && cfg.issuer != "" {
		keys := vosauth.NewCache(cfg.coreURL+"/oidc/jwks", client, nil, func(err error) {
			log.Warn("spenden: loading the JWKS of the core failed", "err", err)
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
			dir := coredir.New(coredir.Config{CoreURL: cfg.coreURL, ClientID: cfg.clientID, ClientSecret: secret, Client: client, Logger: log})
			apiCfg.Directory = dir
			sender = notify.New(notify.Config{CoreURL: cfg.coreURL, ClientID: cfg.clientID, ClientSecret: secret, Client: client})
			mails = mailWorker(cfg, secret, st, dir, client, log)
		}
	} else {
		log.Warn("spenden: VOS_CORE_URL or VOS_OIDC_ISSUER missing, /vos/* refuses every call")
	}
	if apiCfg.Sessions == nil {
		log.Warn("spenden: sign-in is not configured, /login and /api answer 503 and no notification or mail is sent")
	}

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
	go daily.Loop(ctx, st, notifier, log, tick.C)
	if mails != nil {
		mailTick := time.NewTicker(receiptmail.Every)
		defer mailTick.Stop()
		go mails.Loop(ctx, mailTick.C)
	}
	log.Info("spenden: listening", "addr", ln.Addr().String(), "version", cfg.version)

	select {
	case err := <-errc:
		return err
	case <-ctx.Done():
	}
	log.Info("spenden: shutting down")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		return fmt.Errorf("shutdown: %w", err)
	}
	return nil
}
