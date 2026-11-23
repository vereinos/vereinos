// Command beitraege is the membership fee module of VereinOS: fee rates,
// reductions, payers, charges and payments of the members, signed in over
// the core.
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
	_ "time/tzdata"

	"codeberg.org/oerm/vereinos/modules/beitraege/internal/api"
	"codeberg.org/oerm/vereinos/modules/beitraege/internal/coredir"
	"codeberg.org/oerm/vereinos/modules/beitraege/internal/session"
	"codeberg.org/oerm/vereinos/modules/beitraege/internal/store"
	"codeberg.org/oerm/vereinos/sdk/vosauth"
)

// config is the environment of the module (docs/supervisor.md).
type config struct {
	moduleID, version            string
	coreURL, moduleURL           string
	issuer, clientID, secretFile string
	addr, dataDir                string
	// timezone is the IANA name of the time zone of the club.
	timezone string
}

func configFromEnv(getenv func(string) string) config {
	or := func(key, def string) string {
		if v := getenv(key); v != "" {
			return v
		}
		return def
	}
	return config{
		moduleID:   or("VOS_MODULE_ID", "beitraege"),
		version:    or("VOS_MODULE_VERSION", "dev"),
		coreURL:    strings.TrimRight(getenv("VOS_CORE_URL"), "/"),
		moduleURL:  strings.TrimRight(getenv("VOS_MODULE_URL"), "/"),
		issuer:     strings.TrimRight(getenv("VOS_OIDC_ISSUER"), "/"),
		clientID:   getenv("VOS_OIDC_CLIENT_ID"),
		secretFile: getenv("VOS_OIDC_CLIENT_SECRET_FILE"),
		addr:       or("BEITRAEGE_ADDR", ":8080"),
		dataDir:    or("BEITRAEGE_DATA", "/data"),
		timezone:   or("VOS_TIMEZONE", store.DefaultZone),
	}
}

// loadZone loads the time zone of the club. There is no fallback to UTC;
// "Local" is refused because it depends on the host.
func loadZone(name string) (*time.Location, error) {
	if name == "Local" {
		return nil, fmt.Errorf("beitraege: VOS_TIMEZONE %q: not an IANA time zone", name)
	}
	loc, err := time.LoadLocation(name)
	if err != nil {
		return nil, fmt.Errorf("beitraege: VOS_TIMEZONE %q: %w", name, err)
	}
	return loc, nil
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

// purgeEvery is how often charges past their retention are purged.
const purgeEvery = 24 * time.Hour

// purger deletes charges and payments past retain_until (*store.Store).
type purger interface {
	PurgeCharges(ctx context.Context) (store.Purged, error)
}

// purgeCharges purges at once and at every tick until ctx ends. Only the
// numbers go to the log.
func purgeCharges(ctx context.Context, p purger, log *slog.Logger, tick <-chan time.Time) {
	for {
		n, err := p.PurgeCharges(ctx)
		switch {
		case err != nil && ctx.Err() == nil:
			log.Error("beitraege: purging charges failed", "err", err)
		case n.Keys > 0 || n.Holds > 0:
			log.Info("beitraege: charges purged", "keys", n.Keys, "charges", n.Charges, "payments", n.Payments, "holds", n.Holds)
		}
		select {
		case <-ctx.Done():
			return
		case <-tick:
		}
	}
}

func main() {
	log := slog.New(slog.NewJSONHandler(os.Stderr, nil))
	slog.SetDefault(log)
	if err := run(log); err != nil {
		log.Error("beitraege: stopped", "err", err)
		os.Exit(1)
	}
}

func run(log *slog.Logger) error {
	cfg := configFromEnv(os.Getenv)
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, os.Interrupt)
	defer stop()

	loc, err := loadZone(cfg.timezone)
	if err != nil {
		return err
	}
	st, err := store.Open(ctx, filepath.Join(cfg.dataDir, "beitraege.db"), store.Options{Location: loc})
	if err != nil {
		return err
	}
	defer st.Close()

	client := coreClient()
	apiCfg := api.Config{Store: st, ModuleID: cfg.moduleID, Version: cfg.version, Logger: log, CorePublicURL: cfg.issuer}
	if cfg.coreURL != "" && cfg.issuer != "" {
		keys := vosauth.NewCache(cfg.coreURL+"/oidc/jwks", client, nil, func(err error) {
			log.Warn("beitraege: loading the JWKS of the core failed", "err", err)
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
			apiCfg.Directory = coredir.New(coredir.Config{CoreURL: cfg.coreURL, ClientID: cfg.clientID, ClientSecret: secret, Client: client})
		}
	} else {
		log.Warn("beitraege: VOS_CORE_URL or VOS_OIDC_ISSUER missing, /vos/* refuses every call")
	}
	if apiCfg.Sessions == nil {
		log.Warn("beitraege: sign-in is not configured, /login and /api answer 503")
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
	tick := time.NewTicker(purgeEvery)
	defer tick.Stop()
	go purgeCharges(ctx, st, log, tick.C)
	log.Info("beitraege: listening", "addr", ln.Addr().String(), "version", cfg.version, "zone", loc.String())

	select {
	case err := <-errc:
		return err
	case <-ctx.Done():
	}
	log.Info("beitraege: shutting down")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		return fmt.Errorf("shutdown: %w", err)
	}
	return nil
}
