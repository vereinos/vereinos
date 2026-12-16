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

	"github.com/vereinos/vereinos/modules/beitraege/internal/api"
	"github.com/vereinos/vereinos/modules/beitraege/internal/coredir"
	"github.com/vereinos/vereinos/modules/beitraege/internal/crypt"
	"github.com/vereinos/vereinos/modules/beitraege/internal/session"
	"github.com/vereinos/vereinos/modules/beitraege/internal/store"
	"github.com/vereinos/vereinos/sdk/vosauth"
)

// config is the environment of the module (docs/supervisor.md).
type config struct {
	moduleID, version            string
	coreURL, moduleURL           string
	issuer, clientID, secretFile string
	addr, dataDir                string
	// timezone is the IANA name of the time zone of the club.
	timezone string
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

		dataKeyFile:    getenv("VOS_DATA_KEY_FILE"),
		restoredAtFile: getenv("VOS_RESTORED_AT_FILE"),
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

// purgeEvery is how often data past its retention is purged.
const purgeEvery = 24 * time.Hour

// purger deletes charges, payments, mandates, audit rows and entries of
// the feed for the cash book past their retention and ends mandates not collected for too long
// (*store.Store).
type purger interface {
	PurgeCharges(ctx context.Context) (store.Purged, error)
	ExpireMandates(ctx context.Context) (int, error)
	PurgeMandates(ctx context.Context) (store.PurgedMandates, error)
	PurgeCollections(ctx context.Context) (store.PurgedCollections, error)
	PurgeLedger(ctx context.Context) (int, error)
}

// purge purges at once and at every tick until ctx ends. Only the numbers
// go to the log.
func purge(ctx context.Context, p purger, log *slog.Logger, tick <-chan time.Time) {
	for {
		n, err := p.PurgeCharges(ctx)
		switch {
		case err != nil && ctx.Err() == nil:
			log.Error("beitraege: purging charges failed", "err", err)
		case n.Keys > 0 || n.Holds > 0:
			log.Info("beitraege: charges purged", "keys", n.Keys, "charges", n.Charges, "payments", n.Payments, "holds", n.Holds)
		}
		e, err := p.ExpireMandates(ctx)
		switch {
		case err != nil && ctx.Err() == nil:
			log.Error("beitraege: expiring mandates failed", "err", err)
		case e > 0:
			log.Info("beitraege: mandates expired", "mandates", e)
		}
		m, err := p.PurgeMandates(ctx)
		switch {
		case err != nil && ctx.Err() == nil:
			log.Error("beitraege: purging mandates failed", "err", err)
		case m.Mandates > 0 || m.Audit > 0:
			log.Info("beitraege: mandates purged", "mandates", m.Mandates, "audit", m.Audit)
		}
		c, err := p.PurgeCollections(ctx)
		switch {
		case err != nil && ctx.Err() == nil:
			log.Error("beitraege: purging collections failed", "err", err)
		case c.Collections > 0 || c.Items > 0:
			log.Info("beitraege: collections purged", "collections", c.Collections, "items", c.Items)
		}
		// The feed for the cash book counts its own period and gets no
		// revision for charges and collections purged above.
		l, err := p.PurgeLedger(ctx)
		switch {
		case err != nil && ctx.Err() == nil:
			log.Error("beitraege: purging the ledger feed failed", "err", err)
		case l > 0:
			log.Info("beitraege: ledger feed purged", "entries", l)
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
	// Without a valid data key the module runs on; mandates are read-only
	// then (store.KeyUnavailable). The error names no key material.
	keys, err := crypt.Load(cfg.dataKeyFile)
	if err != nil {
		log.Warn("beitraege: no data key, mandates are read-only", "err", err)
		keys = nil
	}
	st, err := store.Open(ctx, filepath.Join(cfg.dataDir, "beitraege.db"), store.Options{Location: loc, Keys: keys, RestoredAtFile: cfg.restoredAtFile})
	if err != nil {
		return err
	}
	defer st.Close()
	if ks := st.KeyState(); ks == store.KeyChanged {
		log.Error("beitraege: the data key differs from the one the IBANs were sealed with; restore core.key from the backup of the core", "key_state", ks.String())
	} else {
		log.Info("beitraege: data key", "key_state", ks.String())
	}
	if cfg.restoredAtFile == "" {
		log.Warn("beitraege: VOS_RESTORED_AT_FILE missing, a restore of the data does not lock collections")
	}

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
			apiCfg.Directory = coredir.New(coredir.Config{CoreURL: cfg.coreURL, ClientID: cfg.clientID, ClientSecret: secret, Client: client, Logger: log})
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
	go purge(ctx, st, log, tick.C)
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
