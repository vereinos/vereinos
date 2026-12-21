package main

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"os"
	"slices"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"vereinos.org/vereinos/core/internal/access"
	"vereinos.org/vereinos/core/internal/i18n"
	"vereinos.org/vereinos/core/internal/ingress"
	"vereinos.org/vereinos/core/internal/jws"
	"vereinos.org/vereinos/core/internal/manifest"
	"vereinos.org/vereinos/core/internal/topbar"
)

// Paths of the test core beside those of the real core.
const (
	StatusPath = "/testcore/status"
	// addressSuffix makes the fixed module address <id>-test2345: a valid
	// address (ingress.ValidAddress), the same in every run.
	addressSuffix = "-test2345"
	selftestID    = "selftest"
	// selftestHiddenRight is held by no one (see New).
	selftestHiddenRight = "selftest.hidden"
)

// Person is a made-up account of the test core.
type Person struct {
	Sub, Name string
}

// The test person and the member directory: made-up names only, as in
// modules/imkerei/internal/api/env_test.go. The directory is sorted by sub
// like the one of the core.
var (
	anna    = Person{Sub: "sub-anna-Xy3", Name: "Anna Imkerin"}
	bernd   = Person{Sub: "sub-bernd-Q9z", Name: "Bernd Bienenfreund"}
	clara   = Person{Sub: "sub-clara-K2w", Name: "Clara Wabenfee"}
	members = []Person{anna, bernd, clara}
	// The guests are no members: they show in the helper directory only.
	tom  = Person{Sub: "sub-tom-G5h", Name: "Tom Gartenfreund"}
	gina = Person{Sub: "sub-gina-R8c", Name: "Gina Gast"}
	// Ida is member 1001 of the register (register.go) with an account
	// but without a right of the module: her own data of a module, as
	// "Meine Spenden" of modules/spenden.
	ida = Person{Sub: "sub-ida-M4k", Name: "Ida Apfel"}
	// Kai keeps the cash box of a department: the only holder of the role
	// "abteilungskasse", with the rights of -partial-rights (the sub cash
	// box of modules/finanzen). No member of the directory.
	kai = Person{Sub: "sub-kai-T7p", Name: "Kai Kassierer"}
	// Lea keeps a cash box of a department too, but reads the whole
	// cash book: the rights of -mixed-rights. She holds the role
	// "abteilungskasse" beside Kai only when -mixed-rights is set. No
	// member of the directory.
	lea = Person{Sub: "sub-lea-W3n", Name: "Lea Lindner"}
	// Ina and Ole audit the cash box: Ina with the rights of
	// -auditor-rights, Ole with those of -co-auditor-rights. No member of
	// the directory, no role.
	ina = Person{Sub: "sub-ina-P6d", Name: "Ina Innig"}
	ole = Person{Sub: "sub-ole-V2s", Name: "Ole Ortmann"}
	// Vera may decide approvals but not read the books: the rights of
	// -confirm-rights (an old role from before the core checked the
	// prerequisites of rights). No member of the directory, no role.
	vera = Person{Sub: "sub-vera-J5x", Name: "Vera Vogt"}
)

// Helper is a pair of the helper directory (vos-helpers.v1).
type Helper struct {
	Host  string `json:"host"`
	Sub   string `json:"sub"`
	Name  string `json:"name"`
	Guest bool   `json:"guest"`
}

// helpers is the helper directory, sorted by host, then sub, like the one
// of the core: Anna is the host of the member Bernd and the guest Tom,
// Clara of the guest Gina (a pair of another host for Anna).
var helpers = []Helper{
	{Host: anna.Sub, Sub: bernd.Sub, Name: bernd.Name, Guest: false},
	{Host: anna.Sub, Sub: tom.Sub, Name: tom.Name, Guest: true},
	{Host: clara.Sub, Sub: gina.Sub, Name: gina.Name, Guest: true},
}

// Role is a made-up club role with the subs of its holders.
type Role struct {
	ID      string   `json:"id"`
	Name    string   `json:"name"`
	Members []string `json:"members"`
}

// roles is the role directory, sorted by id like the one of the core,
// holders sorted by sub: Anna holds "trainer", not "kasse"; Kai only
// "abteilungskasse". rolesOf adds Lea there.
var roles = []Role{
	{ID: "abteilungskasse", Name: "Abteilungskasse", Members: []string{kai.Sub}},
	{ID: "kasse", Name: "Kasse", Members: []string{clara.Sub}},
	{ID: "trainer", Name: "Trainer", Members: []string{anna.Sub, bernd.Sub}},
}

// Config configures New.
type Config struct {
	ManifestPath string
	// Secret is the OIDC client secret of the module.
	Secret string
	// TopbarJS is the path of the built top bar (served as /sdk/topbar.v1.js).
	TopbarJS string
	// NavJS is the path of the built module menu (served as /sdk/nav.v1.js).
	NavJS string
	// Rights are those of the test person; each must be in provides.rights.
	// Empty only for a module without provides.rights (the chat: every
	// account may use it).
	Rights []string
	// PartialRights are those of Kai (PersonCookie "kai"); each must be in
	// provides.rights. Empty: Kai holds no right.
	PartialRights []string
	// MixedRights are those of Lea (PersonCookie "lea"); each must be in
	// provides.rights. Empty: Lea holds no right and no role.
	MixedRights []string
	// AuditorRights are those of Ina (PersonCookie "ina"),
	// CoAuditorRights those of Ole (PersonCookie "ole"); each must be in
	// provides.rights. Empty: the person holds no right.
	AuditorRights   []string
	CoAuditorRights []string
	// ConfirmRights are those of Vera (PersonCookie "vera"); each must be
	// in provides.rights. Empty: Vera holds no right.
	ConfirmRights []string
	// Upstream is where the module listens; empty: 127.0.0.1:<ingress.port>.
	Upstream string
	// SelftestUpstream serves the self-test page (serveSelftest); empty
	// leaves the self-test module out.
	SelftestUpstream string
	// GroupDir holds the manifests of the menu group (sdk/testdata/group,
	// group.go), served through SelftestUpstream; empty leaves them out.
	GroupDir string
	// SelfServiceDir holds the manifests of "For me"
	// (sdk/testdata/selfservice, selfservice.go), served through
	// SelftestUpstream; empty leaves them out.
	SelfServiceDir string
	Logger         *slog.Logger
	Now            func() time.Time
}

// TestCore is the core of the browser check. Build it with New.
type TestCore struct {
	moduleID  string
	moduleURL string
	upstream  string
	secret    string
	rights    []string
	partial   []string
	mixed     []string
	auditor   []string
	coAuditor []string
	confirm   []string
	topbarJS  string
	navJS     string
	log       *slog.Logger
	now       func() time.Time

	// guestRights are provides.guest_rights: the rights of Tom and Gina
	// (PersonCookie), as the core computes them for a guest of a host who
	// holds the module.
	guestRights []string

	key *ecdsa.PrivateKey
	kid string

	proxy  *ingress.Proxy
	topbar *topbar.Handler
	client *http.Client

	// mods are the modules the ingress serves; routes is the table built
	// from them, rebuilt when POST /testcore/capabilities changes the
	// capabilities of the module under test (capabilities.go).
	modsMu sync.Mutex
	mods   []ingress.Module
	routes atomic.Pointer[ingress.Routes]

	mu    sync.Mutex
	codes map[string]grant
	// ledgerSteps are the calls of POST /testcore/ledger/advance in order.
	ledgerSteps []LedgerStep

	// members is the outcome of the last call of the member directory.
	members atomic.Value // string
}

// New reads the manifest, makes a fresh signing key and wires the ingress.
func New(cfg Config) (*TestCore, error) {
	m, err := manifest.Load(cfg.ManifestPath)
	if err != nil {
		return nil, err
	}
	if m.Ingress == nil {
		return nil, fmt.Errorf("module %s has no surface (ingress)", m.ID)
	}
	if cfg.Secret == "" {
		return nil, errors.New("the client secret is empty")
	}
	// A module with rights needs at least one, so a typo in -rights does
	// not pass silently as "no rights".
	if len(cfg.Rights) == 0 && len(m.Provides.Rights) > 0 {
		return nil, fmt.Errorf("the test person needs at least one right of %s (-rights)", m.ID)
	}
	for _, r := range slices.Concat(cfg.Rights, cfg.PartialRights, cfg.MixedRights, cfg.AuditorRights, cfg.CoAuditorRights, cfg.ConfirmRights) {
		if !slices.Contains(m.Provides.Rights, r) {
			return nil, fmt.Errorf("right %q is not in provides.rights of %s", r, m.ID)
		}
	}
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, fmt.Errorf("signing key: %w", err)
	}
	label := m.ID + addressSuffix
	moduleURL, err := ingress.ModuleURL(PublicURL, label)
	if err != nil {
		return nil, err
	}
	tc := &TestCore{
		moduleID:  m.ID,
		moduleURL: moduleURL[:len(moduleURL)-1],
		upstream:  cfg.Upstream,
		secret:    cfg.Secret,
		rights:    slices.Clone(cfg.Rights),
		partial:   slices.Clone(cfg.PartialRights),
		mixed:     slices.Clone(cfg.MixedRights),
		auditor:   slices.Clone(cfg.AuditorRights),
		coAuditor: slices.Clone(cfg.CoAuditorRights),
		confirm:   slices.Clone(cfg.ConfirmRights),
		topbarJS:  cfg.TopbarJS,
		navJS:     cfg.NavJS,
		log:       cfg.Logger,
		now:       cfg.Now,
		key:       key,
		kid:       randomString(8),
		codes:     map[string]grant{},
		client:    &http.Client{Timeout: 3 * time.Second, Transport: &http.Transport{Proxy: nil}},

		guestRights: slices.Clone(m.Provides.GuestRights),
	}
	if tc.log == nil {
		tc.log = slog.Default()
	}
	if tc.now == nil {
		tc.now = time.Now
	}
	if tc.upstream == "" {
		tc.upstream = "http://" + net.JoinHostPort("127.0.0.1", strconv.Itoa(m.Ingress.Port))
	}
	tc.members.Store(membersPending)
	// The capabilities the module asks for count as allowed: the flows
	// run as after the consent of the administration.
	offline, wasm := moduleCapabilities(m)
	mods := []ingress.Module{{ID: m.ID, Label: label, Upstream: tc.upstream, Path: m.Ingress.Path, Name: m.Name, Rights: m.Provides.Rights, Group: m.Provides.Group, SelfService: m.Provides.SelfService,
		BrowserOrigins: browserOrigins(m), Offline: offline, Wasm: wasm}}
	bar := []topbar.Module{{ID: m.ID, Name: m.Name, URL: moduleURL, Rights: m.Provides.Rights, GuestRights: m.Provides.GuestRights, Group: m.Provides.Group, SelfService: m.Provides.SelfService}}
	if cfg.SelftestUpstream != "" {
		mods = append(mods, ingress.Module{ID: selftestID, Label: selftestID + addressSuffix, Upstream: cfg.SelftestUpstream, Path: "/"})
		mods = append(mods, selftestCapabilityModules(cfg.SelftestUpstream)...)
		selftestURL, err := ingress.ModuleURL(PublicURL, selftestID+addressSuffix)
		if err != nil {
			return nil, err
		}
		// The menu test page shows the top bar, so its origin needs the
		// CORS answer of a module host. A right nobody holds keeps it out
		// of the app grid of the flows.
		bar = append(bar, topbar.Module{ID: selftestID, URL: selftestURL, Rights: []string{selftestHiddenRight}})
		if cfg.GroupDir != "" {
			fixtures, err := loadGroupFixtures(cfg.GroupDir)
			if err != nil {
				return nil, err
			}
			for _, f := range fixtures {
				// The module under test replaces its namesake (finanzen): its
				// own manifest names its pages in the group (group.go).
				if f.ID == m.ID {
					continue
				}
				label := f.ID + addressSuffix
				u, err := ingress.ModuleURL(PublicURL, label)
				if err != nil {
					return nil, err
				}
				mods = append(mods, ingress.Module{ID: f.ID, Label: label, Upstream: cfg.SelftestUpstream, Path: f.Ingress.Path, Name: f.Name, Group: f.Provides.Group})
				bar = append(bar, topbar.Module{ID: f.ID, Name: f.Name, URL: u, Group: f.Provides.Group})
			}
		}
		if cfg.SelfServiceDir != "" {
			fixtures, err := loadSelfServiceFixtures(cfg.SelfServiceDir)
			if err != nil {
				return nil, err
			}
			for _, f := range fixtures {
				if f.ID == m.ID {
					continue
				}
				label := f.ID + addressSuffix
				u, err := ingress.ModuleURL(PublicURL, label)
				if err != nil {
					return nil, err
				}
				mods = append(mods, ingress.Module{ID: f.ID, Label: label, Upstream: cfg.SelftestUpstream, Path: f.Ingress.Path, Name: f.Name, Rights: f.Provides.Rights, SelfService: f.Provides.SelfService})
				bar = append(bar, topbar.Module{ID: f.ID, Name: f.Name, URL: u, Rights: f.Provides.Rights, SelfService: f.Provides.SelfService})
			}
		}
	}
	tc.proxy, err = ingress.New(nil, ingress.Options{PublicURL: PublicURL, Logger: tc.log})
	if err != nil {
		return nil, err
	}
	routes, err := tc.proxy.Build(mods, nil)
	if err != nil {
		return nil, err
	}
	tc.mods = mods
	tc.routes.Store(routes)
	tc.proxy.Use(tc.routes.Load)
	tc.topbar, err = topbar.NewHandler(topbar.Options{
		CoreURL:    PublicURL,
		Modules:    bar,
		Identifier: person{},
		Accounts:   person{},
		Rights:     personRights{rights: tc.rights, partial: tc.partial, mixed: tc.mixed, auditor: tc.auditor, coAuditor: tc.coAuditor, confirm: tc.confirm},
		Logger:     tc.log,
	})
	if err != nil {
		return nil, err
	}
	return tc, nil
}

// Close closes idle connections to the module.
func (tc *TestCore) Close() { tc.proxy.Close() }

// Handler serves the module host through the real ingress, the tile host
// (TileHost) with gray tiles, the geocoder (GeocoderHost) with one fixed
// answer and everything else as the core, with a hint page for the core
// pages the top bar links to (corepage.go).
func (tc *TestCore) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /.well-known/openid-configuration", tc.discovery)
	mux.HandleFunc("GET /oidc/jwks", tc.jwks)
	mux.HandleFunc("GET /oidc/authorize", tc.authorize)
	mux.HandleFunc("POST /oidc/token", tc.token)
	mux.HandleFunc("GET /api/v1/module/members", tc.directory)
	mux.HandleFunc("GET /api/v1/module/roles", tc.roleDirectory)
	mux.HandleFunc("GET /api/v1/module/helpers", tc.helperDirectory)
	mux.HandleFunc("GET /api/v1/module/departments", tc.backChannel(departmentsAnswer))
	mux.HandleFunc("GET /api/v1/module/register", tc.backChannel(registerAnswer))
	mux.HandleFunc("GET /api/v1/module/memberships", tc.backChannel(membershipsAnswer))
	mux.HandleFunc("GET /api/v1/module/club", tc.backChannel(clubAnswer))
	mux.HandleFunc("GET /api/v1/module/ledger", tc.ledgerSourcesAnswer)
	mux.HandleFunc("GET /api/v1/module/ledger/{module}", tc.ledgerFeed)
	mux.HandleFunc("POST /testcore/ledger/advance", tc.ledgerAdvance)
	mux.HandleFunc("POST /testcore/capabilities", tc.setCapabilities)
	mux.HandleFunc("GET /api/v1/module/ledger/{module}/ids", tc.ledgerIDs)
	mux.HandleFunc("POST /api/v1/module/notifications", tc.discard)
	mux.HandleFunc("POST /api/v1/module/counters", tc.discard)
	mux.Handle(topbar.Prefix, withLanguage(tc.topbar))
	mux.HandleFunc("GET /sdk/topbar.v1.js", script(tc.topbarJS))
	mux.HandleFunc("GET /sdk/nav.v1.js", script(tc.navJS))
	mux.HandleFunc("GET "+StatusPath, tc.status)
	for _, pattern := range corePagePaths {
		mux.HandleFunc(pattern, tc.corePage)
	}
	core := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		mux.ServeHTTP(w, r)
	})
	modules := tc.proxy.Wrap(core)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if isTileHost(r.Host) {
			tiles(w, r)
			return
		}
		if isGeocoderHost(r.Host) {
			geocoder(w, r)
			return
		}
		if isWithoutVary(r.Host) {
			w = &stripVary{ResponseWriter: w}
		}
		modules.ServeHTTP(w, r)
	})
}

// The test person stands behind every request to the core: there is no
// sign-in at the core (docs/browserpruefung.md). It is Anna unless
// PersonCookie names a guest.
type person struct{}

func (person) Identify(r *http.Request) (access.Principal, error) {
	p, guest := cookiePerson(r)
	return access.Principal{ID: p.Sub, Fresh: true, Guest: guest}, nil
}

func (person) Account(ctx context.Context, id string) (topbar.Account, error) {
	var name string
	for _, p := range []Person{anna, tom, gina, ida, kai, lea, ina, ole, vera} {
		if p.Sub == id {
			name = p.Name
		}
	}
	if name == "" {
		return topbar.Account{}, access.ErrUnauthenticated
	}
	lang, _ := ctx.Value(languageKey{}).(string)
	return topbar.Account{DisplayName: name, Language: lang}, nil
}

// PersonCookie names the test person for one browser context: "tom" or
// "gina" sign in that guest (vos_guest, the guest rights of the module),
// "ida" the member Ida without any right, "kai" Kai with the rights of
// -partial-rights, "lea" Lea with those of -mixed-rights, "ina" Ina with
// those of -auditor-rights, "ole" Ole with those of -co-auditor-rights,
// "vera" Vera with those of -confirm-rights,
// any other value or none Anna, as before. Like LanguageCookie only the
// test core knows it, never vos-core; the guests are made up.
const PersonCookie = "vos_testcore_person"

// guestCookies are the values of PersonCookie that name a guest.
var guestCookies = map[string]Person{"tom": tom, "gina": gina}

// cookiePerson is the person PersonCookie names and whether it is a guest.
func cookiePerson(r *http.Request) (Person, bool) {
	c, err := r.Cookie(PersonCookie)
	if err != nil {
		return anna, false
	}
	switch c.Value {
	case "ida":
		return ida, false
	case "kai":
		return kai, false
	case "lea":
		return lea, false
	case "ina":
		return ina, false
	case "ole":
		return ole, false
	case "vera":
		return vera, false
	}
	p, ok := guestCookies[c.Value]
	if !ok {
		return anna, false
	}
	return p, true
}

// LanguageCookie holds the account language of the test person for one
// browser context: a flow sets it to see a module follow the account
// language. Only the test core knows it, never vos-core. Each of the
// parallel workers has its own browser context, so the flows do not share
// a language.
const LanguageCookie = "vos-testcore-language"

type languageKey struct{}

// cookieLanguage is the value of LanguageCookie if it is one of
// i18n.Codes, otherwise "" (no language chosen).
func cookieLanguage(r *http.Request) string {
	c, err := r.Cookie(LanguageCookie)
	if err != nil || !i18n.Valid(c.Value) {
		return ""
	}
	return c.Value
}

// withLanguage hands the language of the request to person.Account.
func withLanguage(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if lang := cookieLanguage(r); lang != "" {
			r = r.WithContext(context.WithValue(r.Context(), languageKey{}, lang))
		}
		next.ServeHTTP(w, r)
	})
}

// personRights are the rights of the test person (-rights), of Kai
// (-partial-rights), of Lea (-mixed-rights), of Ina (-auditor-rights) and
// of Ole (-co-auditor-rights) and of Vera (-confirm-rights). Clara, the host of Gina, holds those of Anna too, so
// that each guest has a host who holds the module and sees it in the bar
// (access.GuestRights).
type personRights struct{ rights, partial, mixed, auditor, coAuditor, confirm []string }

func (p personRights) HasRight(_ context.Context, id string, right access.Right) (bool, error) {
	switch id {
	case anna.Sub, clara.Sub:
		return slices.Contains(p.rights, string(right)), nil
	case kai.Sub:
		return slices.Contains(p.partial, string(right)), nil
	case lea.Sub:
		return slices.Contains(p.mixed, string(right)), nil
	case ina.Sub:
		return slices.Contains(p.auditor, string(right)), nil
	case ole.Sub:
		return slices.Contains(p.coAuditor, string(right)), nil
	case vera.Sub:
		return slices.Contains(p.confirm, string(right)), nil
	}
	return false, nil
}

func (personRights) Guest(_ context.Context, id string) (bool, error) {
	return id == tom.Sub || id == gina.Sub, nil
}

// HasMember: Anna, Ida and Kai have a member, the guests Tom and Gina
// none (access.SelfServiceVisible).
func (personRights) HasMember(_ context.Context, id string) (bool, error) {
	return id == anna.Sub || id == ida.Sub || id == kai.Sub, nil
}

// GuestHosts are the hosts of the guest in the helper directory.
func (personRights) GuestHosts(_ context.Context, id string) ([]string, error) {
	hosts := []string{}
	for _, h := range helpers {
		if h.Sub == id && h.Guest {
			hosts = append(hosts, h.Host)
		}
	}
	return hosts, nil
}

// script serves a built SDK script (web/topbar) as the core does.
func script(path string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		f, err := os.Open(path)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		defer f.Close()
		fi, err := f.Stat()
		if err != nil || fi.IsDir() {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
		w.Header().Set("Cache-Control", "no-cache")
		http.ServeContent(w, r, fi.Name(), fi.ModTime(), f)
	}
}

// Outcomes of the member directory in the status.
const (
	membersPending = "pending"
	membersOK      = "ok"
	membersRefused = "refused"
)

// directory is GET /api/v1/module/members (sdk/kern-erreichen.md) with
// the made-up members, behind the client secret of the module.
func (tc *TestCore) directory(w http.ResponseWriter, r *http.Request) {
	if !tc.clientOK(r) {
		tc.members.Store(membersRefused)
		tc.log.Warn("vos-testcore: member directory: wrong client credentials")
		w.Header().Set("WWW-Authenticate", `Basic realm="vereinos"`)
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "invalid_client"})
		return
	}
	tc.members.Store(membersOK)
	type entry struct {
		Sub  string `json:"sub"`
		Name string `json:"name"`
	}
	list := struct {
		Members []entry `json:"members"`
	}{}
	for _, m := range members {
		list.Members = append(list.Members, entry{m.Sub, m.Name})
	}
	writeTagged(w, r, list)
}

// roleDirectory is GET /api/v1/module/roles (sdk/kern-erreichen.md) with
// the made-up roles, behind the client secret of the module. It leaves the
// status alone: that tells about the member directory only.
func (tc *TestCore) roleDirectory(w http.ResponseWriter, r *http.Request) {
	if !tc.clientOK(r) {
		tc.log.Warn("vos-testcore: role directory: wrong client credentials")
		w.Header().Set("WWW-Authenticate", `Basic realm="vereinos"`)
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "invalid_client"})
		return
	}
	writeTagged(w, r, struct {
		Roles []Role `json:"roles"`
	}{tc.rolesOf()})
}

// rolesOf is roles, with Lea beside Kai in "abteilungskasse" when she
// holds a right (-mixed-rights).
func (tc *TestCore) rolesOf() []Role {
	if len(tc.mixed) == 0 {
		return roles
	}
	out := make([]Role, len(roles))
	for i, r := range roles {
		out[i] = r
		if r.ID == "abteilungskasse" {
			out[i].Members = slices.Sorted(slices.Values(append(slices.Clone(r.Members), lea.Sub)))
		}
	}
	return out
}

// helperDirectory is GET /api/v1/module/helpers (sdk/kern-erreichen.md)
// with the made-up pairs, behind the client secret of the module. Like
// roleDirectory it leaves the status alone.
func (tc *TestCore) helperDirectory(w http.ResponseWriter, r *http.Request) {
	if !tc.clientOK(r) {
		tc.log.Warn("vos-testcore: helper directory: wrong client credentials")
		w.Header().Set("WWW-Authenticate", `Basic realm="vereinos"`)
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "invalid_client"})
		return
	}
	writeTagged(w, r, struct {
		Helpers []Helper `json:"helpers"`
	}{helpers})
}

// writeTagged answers with v as JSON and a strong ETag of it, or 304 if
// If-None-Match names that ETag.
func writeTagged(w http.ResponseWriter, r *http.Request, v any) {
	body, err := json.Marshal(v)
	if err != nil {
		http.Error(w, "encode", http.StatusInternalServerError)
		return
	}
	sum := sha256.Sum256(body)
	etag := `"` + hex.EncodeToString(sum[:16]) + `"`
	w.Header().Set("ETag", etag)
	w.Header().Set("Cache-Control", "private, no-cache")
	if r.Header.Get("If-None-Match") == etag {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write(body)
}

// maxDiscard is how much of a body discard reads at most.
const maxDiscard = 64 << 10

// discard stands in for POST /api/v1/module/notifications and
// /api/v1/module/counters (sdk/kern-erreichen.md, sdk/counters.md): behind
// the client secret of the module it reads at most maxDiscard of the body,
// throws it away and answers 202. Nothing is kept or logged, the answer
// holds nothing of the body.
func (tc *TestCore) discard(w http.ResponseWriter, r *http.Request) {
	if !tc.clientOK(r) {
		w.Header().Set("WWW-Authenticate", `Basic realm="vereinos"`)
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "invalid_client"})
		return
	}
	_, _ = io.CopyN(io.Discard, r.Body, maxDiscard)
	w.WriteHeader(http.StatusAccepted)
}

// clientOK checks client_secret_basic: both parts form-encoded (RFC 6749
// §2.3.1).
func (tc *TestCore) clientOK(r *http.Request) bool {
	id, secret, ok := r.BasicAuth()
	if !ok {
		return false
	}
	id, err1 := url.QueryUnescape(id)
	secret, err2 := url.QueryUnescape(secret)
	if err1 != nil || err2 != nil {
		return false
	}
	idOK := subtle.ConstantTimeCompare([]byte(id), []byte(tc.moduleID)) == 1
	secretOK := subtle.ConstantTimeCompare([]byte(secret), []byte(tc.secret)) == 1
	return idOK && secretOK
}

// Status is the answer of StatusPath: whether the module answers
// /vos/health and how its last call of the member directory went.
type Status struct {
	Module  string `json:"module"`
	Members string `json:"members"`
}

func parseStatus(data []byte) (Status, error) {
	var st Status
	err := json.Unmarshal(data, &st)
	return st, err
}

// exitCode is the exit code of probe for st. With membersOptional the
// module is ready without a call of the member directory: the chat calls
// it only when someone looks for a person, not at start.
func (st Status) exitCode(membersOptional bool) int {
	switch {
	case st.Members == membersRefused:
		return 3
	case st.Module == "ok" && (st.Members == membersOK || membersOptional):
		return 0
	}
	return 1
}

func (tc *TestCore) status(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, Status{Module: tc.health(r.Context()), Members: tc.members.Load().(string)})
}

// health calls /vos/health of the module directly, with a call token as
// the core would (sdk/pflicht-endpunkte.md): "ok" or what went wrong.
func (tc *TestCore) health(ctx context.Context) string {
	const target = "/vos/health"
	tok, err := tc.callToken(http.MethodGet, target)
	if err != nil {
		return "no call token"
	}
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, tc.upstream+target, nil)
	if err != nil {
		return "bad upstream"
	}
	req.Header.Set("Authorization", "Bearer "+tok)
	resp, err := tc.client.Do(req)
	if err != nil {
		return "unreachable"
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "status " + strconv.Itoa(resp.StatusCode)
	}
	return "ok"
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// randomString returns n random bytes, base64url without padding.
func randomString(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b) // never fails; crashes the program without randomness
	return base64.RawURLEncoding.EncodeToString(b)
}

// sign signs claims as compact JWS with the key of this run.
func (tc *TestCore) sign(typ string, claims any) (string, error) {
	return jws.SignES256Typed(tc.key, typ, tc.kid, claims)
}

// browserOrigins are the origins the ceiling CSP of the module under test
// allows: the browser check has no way out, so the beekeeping module loads
// its map and address search from the test core instead of the origins of
// its manifest (TileHost, GeocoderHost); every other module keeps its own.
func browserOrigins(m *manifest.Manifest) []string {
	if m.ID == "imkerei" {
		return []string{"http://" + TileHost, "http://" + GeocoderHost}
	}
	return m.BrowserOrigins
}
