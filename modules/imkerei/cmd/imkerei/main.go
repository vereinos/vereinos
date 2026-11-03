// Command imkerei is the beekeeping module of VereinOS: apiaries and hives
// of the members who keep bees, signed in over the core.
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"os/signal"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"syscall"
	"time"
	// The image is scratch and has no zoneinfo of its own.
	_ "time/tzdata"

	"codeberg.org/oerm/vereinos/modules/imkerei/internal/api"
	"codeberg.org/oerm/vereinos/modules/imkerei/internal/directory"
	"codeberg.org/oerm/vereinos/modules/imkerei/internal/session"
	"codeberg.org/oerm/vereinos/modules/imkerei/internal/store"
	"codeberg.org/oerm/vereinos/modules/imkerei/internal/vosauth"
)

// config is the environment of the module (docs/supervisor.md).
type config struct {
	moduleID, version            string
	coreURL, moduleURL           string
	issuer, clientID, secretFile string
	addr, dataDir                string
	// timezone is the IANA name of the time zone of the club.
	timezone string
	// mapTiles is the tile URL of the map or "off"; mapAttribution the
	// plain-text credit of a tile host of one's own.
	mapTiles, mapAttribution string
}

func configFromEnv(getenv func(string) string) config {
	or := func(key, def string) string {
		if v := getenv(key); v != "" {
			return v
		}
		return def
	}
	return config{
		moduleID:   or("VOS_MODULE_ID", "imkerei"),
		version:    or("VOS_MODULE_VERSION", "dev"),
		coreURL:    strings.TrimRight(getenv("VOS_CORE_URL"), "/"),
		moduleURL:  strings.TrimRight(getenv("VOS_MODULE_URL"), "/"),
		issuer:     strings.TrimRight(getenv("VOS_OIDC_ISSUER"), "/"),
		clientID:   getenv("VOS_OIDC_CLIENT_ID"),
		secretFile: getenv("VOS_OIDC_CLIENT_SECRET_FILE"),
		addr:       or("IMKEREI_ADDR", ":8080"),
		dataDir:    or("IMKEREI_DATA", "/data"),
		timezone:   or("VOS_TIMEZONE", store.DefaultZone),
		// The default is the public tile server of OpenStreetMap
		// (decision of the maintainer, 2026-11-03).
		mapTiles:       or("IMKEREI_MAP_TILES", "https://tile.openstreetmap.org/{z}/{x}/{y}.png"),
		mapAttribution: strings.TrimSpace(getenv("IMKEREI_MAP_ATTRIBUTION")),
	}
}

// mapConfig checks the tile URL of the map: the browser loads the tiles
// from there, so it goes into the CSP of the UI. Only {z}, {x} and {y},
// https, and http for the loopback only (the test core). nil is "off".
func mapConfig(tiles, attribution string) (*api.MapConfig, error) {
	if tiles == "off" {
		return nil, nil
	}
	bad := func(why string) error {
		return fmt.Errorf("imkerei: IMKEREI_MAP_TILES %q: %s", tiles, why)
	}
	filled := tiles
	for _, p := range []string{"{z}", "{x}", "{y}"} {
		if !strings.Contains(filled, p) {
			return nil, bad("needs " + p)
		}
		filled = strings.ReplaceAll(filled, p, "0")
	}
	if strings.ContainsAny(filled, "{}") {
		return nil, bad("only {z}, {x} and {y} may be placeholders")
	}
	u, err := url.Parse(filled)
	if err != nil {
		return nil, bad(err.Error())
	}
	if u.Host == "" || u.User != nil || u.Fragment != "" || u.Opaque != "" {
		return nil, bad("not a URL of a tile server")
	}
	if !validHost(u.Hostname()) || !validPort(u.Port()) {
		return nil, bad("the host must be a host name or an IP address, the port a number")
	}
	switch u.Scheme {
	case "https":
	case "http":
		if !loopback(u.Hostname()) {
			return nil, bad("http only for the loopback, else https")
		}
	default:
		return nil, bad("https only")
	}
	return &api.MapConfig{Tiles: tiles, Origin: u.Scheme + "://" + strings.ToLower(u.Host), Attribution: attribution}, nil
}

// hostName is a DNS name in lower case: the host goes into the CSP, where
// ";", "'", ",", "*" or a space would change the policy.
var hostName = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]*[a-z0-9])?(\.[a-z0-9]([a-z0-9-]*[a-z0-9])?)*$`)

// validHost reports a host name or an IP address without a zone.
func validHost(host string) bool {
	if ip, err := netip.ParseAddr(host); err == nil {
		return ip.Zone() == ""
	}
	return hostName.MatchString(strings.ToLower(host))
}

// validPort reports an empty port or a number from 1 to 65535.
func validPort(port string) bool {
	if port == "" {
		return true
	}
	n, err := strconv.Atoi(port)
	return err == nil && n >= 1 && n <= 65535 && strconv.Itoa(n) == port
}

// loopback reports a loopback IP, localhost and *.localhost.
func loopback(host string) bool {
	host = strings.ToLower(host)
	if host == "localhost" || strings.HasSuffix(host, ".localhost") {
		return true
	}
	ip, err := netip.ParseAddr(host)
	return err == nil && ip.IsLoopback()
}

// loadZone loads the time zone of the club. A wrong one would move when
// the medicine record is deleted, so there is no fallback; "Local" is
// refused because it depends on the host.
func loadZone(name string) (*time.Location, error) {
	if name == "Local" {
		return nil, fmt.Errorf("imkerei: VOS_TIMEZONE %q: not an IANA time zone", name)
	}
	loc, err := time.LoadLocation(name)
	if err != nil {
		return nil, fmt.Errorf("imkerei: VOS_TIMEZONE %q: %w", name, err)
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

// purgeEvery is how often expired holds of the medicine record and old
// tombstones of deleted inspections go.
const purgeEvery = time.Hour

// purger deletes expired holds and old tombstones (*store.Store).
type purger interface {
	PurgeHolds(ctx context.Context) (int, error)
	PurgeDeletions(ctx context.Context) (int, error)
}

// purgeHolds deletes the expired holds and the old tombstones of deleted
// inspections at once and at every tick until ctx ends. Only the numbers
// go to the log.
func purgeHolds(ctx context.Context, p purger, log *slog.Logger, tick <-chan time.Time) {
	for {
		n, err := p.PurgeHolds(ctx)
		switch {
		case err != nil && ctx.Err() == nil:
			log.Error("imkerei: purging held medicine records failed", "err", err)
		case n > 0:
			log.Info("imkerei: held medicine records purged", "count", n)
		}
		n, err = p.PurgeDeletions(ctx)
		switch {
		case err != nil && ctx.Err() == nil:
			log.Error("imkerei: purging tombstones of deleted inspections failed", "err", err)
		case n > 0:
			log.Info("imkerei: tombstones of deleted inspections purged", "count", n)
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
		log.Error("imkerei: stopped", "err", err)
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
	mapCfg, err := mapConfig(cfg.mapTiles, cfg.mapAttribution)
	if err != nil {
		return err
	}
	st, err := store.Open(ctx, filepath.Join(cfg.dataDir, "imkerei.db"), store.Options{Location: loc})
	if err != nil {
		return err
	}
	defer st.Close()
	// Held entries of the medicine record end five years after the year
	// of the keeper's latest entry, with or without the directory of the
	// core.
	ticker := time.NewTicker(purgeEvery)
	defer ticker.Stop()
	go purgeHolds(ctx, st, log, ticker.C)

	client := coreClient()
	// The issuer is the public address of the core, where the UI loads the
	// top bar from.
	apiCfg := api.Config{Store: st, ModuleID: cfg.moduleID, Version: cfg.version, Logger: log, CorePublicURL: cfg.issuer, Map: mapCfg}
	if cfg.coreURL != "" && cfg.issuer != "" {
		keys := vosauth.NewCache(cfg.coreURL+"/oidc/jwks", client, nil, func(err error) {
			log.Warn("imkerei: loading the JWKS of the core failed", "err", err)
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
			apiCfg.Directory = directory.New(directory.Config{
				CoreURL: cfg.coreURL, ClientID: cfg.clientID, ClientSecret: secret, Client: client,
				Reconcile: api.ReconcileShares(st, log), Logger: log,
			})
			go apiCfg.Directory.Run(ctx)
		}
	} else {
		log.Warn("imkerei: VOS_CORE_URL or VOS_OIDC_ISSUER missing, /vos/* refuses every call")
	}
	if apiCfg.Sessions == nil {
		log.Warn("imkerei: sign-in is not configured, /login and /api answer 503, shares never count")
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
	tileHost := "off"
	if mapCfg != nil {
		tileHost = mapCfg.Origin
	}
	log.Info("imkerei: listening", "addr", ln.Addr().String(), "version", cfg.version, "zone", loc.String(), "map_tiles", tileHost)

	select {
	case err := <-errc:
		return err
	case <-ctx.Done():
	}
	log.Info("imkerei: shutting down")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		return fmt.Errorf("shutdown: %w", err)
	}
	return nil
}
