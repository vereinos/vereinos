package modules

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/rand/v2"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/ssh"

	"vereinos.org/vereinos/core/internal/access"
	"vereinos.org/vereinos/core/internal/audit"
	"vereinos.org/vereinos/core/internal/auth"
	"vereinos.org/vereinos/core/internal/i18n"
	"vereinos.org/vereinos/core/internal/notify"
	"vereinos.org/vereinos/core/internal/store"
)

// PublishersPath lists, adds and (with /{publisher}) ends the
// subscriptions to catalogs of other publishers
// (docs/supervisor-schnittstelle.md, "Kataloge Dritter").
const PublishersPath = Prefix + "/publishers"

// Audit actions of the subscriptions; actor the person, target
// publisher/<p>, details fingerprint and host of the address.
const (
	ActionPublisherAdded   = "module.publisher_added"
	ActionPublisherRemoved = "module.publisher_removed"
	// ActionPublisherKeyRotated: the supervisor took a catalog signed with
	// the replacement key the publisher announced before; actor the
	// system, details old_fingerprint and fingerprint.
	ActionPublisherKeyRotated = "module.publisher_key_rotated"
)

// catalogFetcher is the actor of what the hourly fetch of catalogs
// records.
var fetchActor = audit.Actor{Type: audit.ActorSystem, ID: "modules.catalog_fetch"}

// NotifySource is the sender of the notifications of this package.
const NotifySource = "core.modules"

const (
	// maxPublisherBody bounds POST PublishersPath.
	maxPublisherBody = 4 << 10
	// fetchEvery is how often a catalog is fetched; fetchCheck how often
	// the core looks for one that is due. fetchSlack makes a catalog due a
	// little early: the check runs just before last+fetchEvery, and
	// without it the fetch would only come every second check.
	fetchEvery = time.Hour
	fetchCheck = time.Hour
	fetchSlack = 5 * time.Minute
	// refreshAfter is how long ago the last fetch of a subscription must
	// be for opening the modules page to fetch it again (refreshPublishers),
	// so many tabs or managers never make a series of requests.
	refreshAfter = 15 * time.Minute
	// firstFetchWait is how long adding waits for the first fetch before
	// it answers "pending"; below the WriteTimeout of the core.
	firstFetchWait = 20 * time.Second
	// FetchPending: the first fetch has not ended when adding answered.
	FetchPending = "pending"
)

// PublisherSupervisor keeps the keys and catalogs of the publishers
// entered in the browser; *Client is one.
type PublisherSupervisor interface {
	Publishers(ctx context.Context) ([]SupervisorPublisher, error)
	AddPublisher(ctx context.Context, p, key string) (SupervisorPublisher, error)
	RemovePublisher(ctx context.Context, p string) error
	ImportCatalog(ctx context.Context, p string, raw, sig []byte) (CatalogImported, error)
}

// Notifier sends a notification (*notify.Service).
type Notifier interface {
	Send(ctx context.Context, n notify.Notification) error
}

// subscription is a row of module_publishers.
type subscription struct {
	Publisher, URL, Fingerprint string
	CreatedAt                   time.Time
	LastFetchAt                 *time.Time
	LastFetchResult             string
}

// publisherJSON is a publisher in the answers of PublishersPath. URL,
// last fetch and result are those of the subscription ("" and null for a
// publisher kept on the server); Modules are its installed modules.
type publisherJSON struct {
	Publisher   string `json:"publisher"`
	Source      string `json:"source"`
	URL         string `json:"url"`
	Fingerprint string `json:"fingerprint"`
	// ReplacementFingerprint is that of the replacement key the catalog
	// of the publisher announced, "" without one.
	ReplacementFingerprint string            `json:"replacement_fingerprint"`
	Issued                 *time.Time        `json:"issued"`
	LastFetchAt            *time.Time        `json:"last_fetch_at"`
	LastFetchResult        string            `json:"last_fetch_result"`
	Modules                []publisherModule `json:"modules"`
}

// publisherModule is an installed module of a publisher, for the dialog
// that ends its subscription.
type publisherModule struct {
	ID   string            `json:"id"`
	Name map[string]string `json:"name"`
}

// HasSubscriptions reports whether the club subscribed to the catalog of
// at least one publisher: the record of processing activities lists the
// fetch only then.
func HasSubscriptions(ctx context.Context, st *store.Store) (bool, error) {
	var n int
	if err := st.DB().QueryRowContext(ctx, `SELECT count(*) FROM module_publishers`).Scan(&n); err != nil {
		return false, fmt.Errorf("modules: count subscriptions: %w", err)
	}
	return n > 0, nil
}

func (h *Handler) subscriptions(ctx context.Context) ([]subscription, error) {
	rows, err := h.opts.Store.DB().QueryContext(ctx,
		`SELECT publisher, url, fingerprint, created_at, last_fetch_at, coalesce(last_fetch_result, '') FROM module_publishers ORDER BY publisher`)
	if err != nil {
		return nil, fmt.Errorf("modules: read subscriptions: %w", err)
	}
	defer rows.Close()
	var out []subscription
	for rows.Next() {
		var s subscription
		var created string
		var fetched sql.NullString
		if err := rows.Scan(&s.Publisher, &s.URL, &s.Fingerprint, &created, &fetched, &s.LastFetchResult); err != nil {
			return nil, fmt.Errorf("modules: read subscriptions: %w", err)
		}
		if s.CreatedAt, err = time.Parse(time.RFC3339, created); err != nil {
			return nil, fmt.Errorf("modules: read subscriptions: %w", err)
		}
		if fetched.Valid {
			t, err := time.Parse(time.RFC3339, fetched.String)
			if err != nil {
				return nil, fmt.Errorf("modules: read subscriptions: %w", err)
			}
			s.LastFetchAt = &t
		}
		out = append(out, s)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("modules: read subscriptions: %w", err)
	}
	return out, nil
}

func (h *Handler) subscription(ctx context.Context, p string) (subscription, bool, error) {
	subs, err := h.subscriptions(ctx)
	if err != nil {
		return subscription{}, false, err
	}
	i := slices.IndexFunc(subs, func(s subscription) bool { return s.Publisher == p })
	if i < 0 {
		return subscription{}, false, nil
	}
	return subs[i], true, nil
}

// managePublishers runs next for a principal with access.ModulesManage
// in a browser with a freshly confirmed session: a web terminal never
// adds or removes a publisher (403 not_in_terminal).
func (h *Handler) managePublishers(next func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc {
	return h.manage(false, func(w http.ResponseWriter, r *http.Request, p access.Principal) {
		if _, viaTerminal := auth.TerminalOf(r.Context()); viaTerminal {
			writeError(w, http.StatusForbidden, "not_in_terminal")
			return
		}
		if !p.Fresh {
			writeError(w, http.StatusForbidden, "reauth_required")
			return
		}
		next(w, r, p)
	})
}

// publisherSupervisor returns the supervisor of the publishers, or
// answers 503 supervisor_off.
func (h *Handler) publisherSupervisor(w http.ResponseWriter) PublisherSupervisor {
	if h.opts.Publishers == nil {
		writeError(w, http.StatusServiceUnavailable, "supervisor_off")
	}
	return h.opts.Publishers
}

// listPublishers joins the publishers of the supervisor with the
// subscriptions of the core and the installed modules of each.
func (h *Handler) listPublishers(w http.ResponseWriter, r *http.Request, _ access.Principal) {
	sup := h.publisherSupervisor(w)
	if sup == nil {
		return
	}
	out, err := h.publisherList(r.Context(), sup)
	if errors.Is(err, errStore) {
		h.log.ErrorContext(r.Context(), "modules api: reading the subscriptions failed", "err", err)
		writeError(w, http.StatusInternalServerError, "internal")
		return
	}
	if err != nil {
		h.unavailable(w, r, "reading the publishers", err)
		return
	}
	writeJSON(w, http.StatusOK, struct {
		Publishers []publisherJSON `json:"publishers"`
	}{out})
}

var errStore = errors.New("modules: store")

func (h *Handler) publisherList(ctx context.Context, sup PublisherSupervisor) ([]publisherJSON, error) {
	subs, err := h.subscriptions(ctx)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", errStore, err)
	}
	known, err := sup.Publishers(ctx)
	if err != nil {
		return nil, err
	}
	installed := map[string][]publisherModule{}
	if h.opts.Supervisor != nil {
		cat, err := h.opts.Supervisor.Catalog(ctx)
		if err != nil {
			return nil, err
		}
		for _, m := range cat {
			if m.Installed && m.Publisher != PublisherVereinOS {
				installed[m.Publisher] = append(installed[m.Publisher], publisherModule{ID: m.ID, Name: m.Name})
			}
		}
	}
	byName := map[string]publisherJSON{}
	for _, k := range known {
		e := publisherJSON{Publisher: k.Publisher, Source: k.Source, Fingerprint: k.Fingerprint, ReplacementFingerprint: k.ReplacementFingerprint}
		if !k.Issued.IsZero() {
			issued := k.Issued
			e.Issued = &issued
		}
		byName[k.Publisher] = e
	}
	for _, s := range subs {
		e, ok := byName[s.Publisher]
		if !ok {
			// The supervisor lost the key (a new state directory): the
			// subscription is still shown, so it can end.
			e = publisherJSON{Publisher: s.Publisher, Source: SourceBrowser, Fingerprint: s.Fingerprint}
		}
		e.URL, e.LastFetchAt, e.LastFetchResult = s.URL, s.LastFetchAt, s.LastFetchResult
		byName[s.Publisher] = e
	}
	out := make([]publisherJSON, 0, len(byName))
	for _, e := range byName {
		e.Modules = installed[e.Publisher]
		if e.Modules == nil {
			e.Modules = []publisherModule{}
		}
		out = append(out, e)
	}
	slices.SortFunc(out, func(a, b publisherJSON) int { return strings.Compare(a.Publisher, b.Publisher) })
	return out, nil
}

// publisherKey checks key: one line "ssh-ed25519 <base64>", a comment
// after it is dropped (as in a .pub file; like ssh-keygen -C it may have
// several words). It returns the line the supervisor gets and the
// fingerprint of the key.
func publisherKey(key string) (line, fingerprint string, ok bool) {
	key = strings.TrimSpace(key)
	if strings.ContainsAny(key, "\r\n") {
		return "", "", false
	}
	f := strings.Fields(key)
	if len(f) < 2 || f[0] != ssh.KeyAlgoED25519 {
		return "", "", false
	}
	blob, err := base64.StdEncoding.DecodeString(f[1])
	if err != nil {
		return "", "", false
	}
	pub, err := ssh.ParsePublicKey(blob)
	if err != nil || pub.Type() != ssh.KeyAlgoED25519 {
		return "", "", false
	}
	return f[0] + " " + f[1], ssh.FingerprintSHA256(pub), true
}

// addPublisher subscribes to the catalog of a publisher: the audit log
// first, then the key to the supervisor, the row, the notification of
// everybody who manages modules, and the first fetch.
func (h *Handler) addPublisher(w http.ResponseWriter, r *http.Request, p access.Principal) {
	body, ok := readBody(w, r, maxPublisherBody)
	if !ok {
		return
	}
	var in struct {
		Publisher *string `json:"publisher"`
		URL       *string `json:"url"`
		Key       *string `json:"key"`
	}
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&in); err != nil || in.Publisher == nil || in.URL == nil || in.Key == nil {
		writeError(w, http.StatusBadRequest, "invalid_request")
		return
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		writeError(w, http.StatusBadRequest, "invalid_request")
		return
	}
	name, url := *in.Publisher, strings.TrimSpace(*in.URL)
	line, fp, keyOK := publisherKey(*in.Key)
	switch {
	case !ValidPublisher(name):
		writeError(w, http.StatusBadRequest, "invalid_publisher")
		return
	case !CheckCatalogURL(url):
		writeError(w, http.StatusBadRequest, "invalid_url")
		return
	case !keyOK:
		writeError(w, http.StatusBadRequest, "invalid_key")
		return
	}
	sup := h.publisherSupervisor(w)
	if sup == nil {
		return
	}
	ctx := r.Context()
	if _, exists, err := h.subscription(ctx, name); err != nil {
		h.log.ErrorContext(ctx, "modules api: reading the subscriptions failed", "err", err)
		writeError(w, http.StatusInternalServerError, "internal")
		return
	} else if exists {
		writeError(w, http.StatusConflict, "publisher_exists")
		return
	}
	actor := audit.Actor{Type: audit.ActorUser, ID: p.ID}
	target := audit.Target{Type: "publisher", ID: name}
	details := map[string]string{"fingerprint": fp, "host": hostOf(url)}
	if _, err := h.opts.Audit.Append(ctx, audit.Entry{Actor: actor, Action: ActionPublisherAdded, Target: target, Details: details}); err != nil {
		h.log.ErrorContext(ctx, "modules api: recording a new publisher failed; it was not added", "publisher", name, "err", err)
		writeError(w, http.StatusInternalServerError, "internal")
		return
	}
	got, err := sup.AddPublisher(ctx, name, line)
	switch {
	case errors.Is(err, ErrPublisherExists):
		writeError(w, http.StatusConflict, "publisher_exists")
		return
	case errors.Is(err, ErrTooManyPublishers):
		writeError(w, http.StatusConflict, "too_many_publishers")
		return
	case errors.Is(err, ErrInvalidPublisher):
		writeError(w, http.StatusBadRequest, "invalid_key")
		return
	case err != nil:
		h.unavailable(w, r, "adding a publisher", err)
		return
	case got.Fingerprint != fp:
		h.log.ErrorContext(ctx, "modules api: the supervisor keeps another key than the one sent", "publisher", name)
		_ = sup.RemovePublisher(context.WithoutCancel(ctx), name)
		writeError(w, http.StatusServiceUnavailable, "supervisor_unavailable")
		return
	}
	now := h.opts.Now().UTC().Truncate(time.Second)
	if _, err := h.opts.Store.DB().ExecContext(ctx, `INSERT INTO module_publishers (publisher, url, fingerprint, created_at) VALUES (?, ?, ?, ?)`,
		name, url, fp, now.Format(time.RFC3339)); err != nil {
		h.log.ErrorContext(ctx, "modules api: storing a subscription failed; the publisher is removed again", "publisher", name, "err", err)
		if rerr := sup.RemovePublisher(context.WithoutCancel(ctx), name); rerr != nil {
			h.log.ErrorContext(ctx, "modules api: removing the publisher again failed", "publisher", name, "err", rerr)
		}
		writeError(w, http.StatusInternalServerError, "internal")
		return
	}
	h.notifyManagers(ctx, "added", name, fp)

	first := h.fetchFirst(ctx, name, url, 0)
	entry := publisherJSON{Publisher: name, Source: SourceBrowser, URL: url, Fingerprint: fp, Modules: []publisherModule{}}
	if s, ok, err := h.subscription(ctx, name); err == nil && ok {
		entry.LastFetchAt, entry.LastFetchResult = s.LastFetchAt, s.LastFetchResult
	}
	writeJSON(w, http.StatusCreated, struct {
		Publisher  publisherJSON `json:"publisher"`
		FirstFetch string        `json:"first_fetch"`
	}{entry, first})
}

// removePublisher ends the subscription of the publisher of the path:
// audit log, supervisor, row, notification.
func (h *Handler) removePublisher(w http.ResponseWriter, r *http.Request, p access.Principal) {
	name := r.PathValue("publisher")
	if !ValidPublisher(name) {
		writeError(w, http.StatusBadRequest, "invalid_publisher")
		return
	}
	sup := h.publisherSupervisor(w)
	if sup == nil {
		return
	}
	ctx := r.Context()
	s, ok, err := h.subscription(ctx, name)
	if err != nil {
		h.log.ErrorContext(ctx, "modules api: reading the subscriptions failed", "err", err)
		writeError(w, http.StatusInternalServerError, "internal")
		return
	}
	if !ok {
		// No row, but the supervisor may still keep a key entered in the
		// browser (the answer to adding it got lost, or an older database
		// was restored): it must end here too, not only on the server.
		known, err := sup.Publishers(ctx)
		if err != nil {
			h.unavailable(w, r, "reading the publishers", err)
			return
		}
		i := slices.IndexFunc(known, func(k SupervisorPublisher) bool { return k.Publisher == name })
		switch {
		case i < 0:
			writeError(w, http.StatusNotFound, "not_found")
			return
		case known[i].Source != SourceBrowser:
			writeError(w, http.StatusConflict, "server_managed")
			return
		}
		s = subscription{Publisher: name, Fingerprint: known[i].Fingerprint}
	}
	details := map[string]string{"fingerprint": s.Fingerprint, "host": hostOf(s.URL)}
	if _, err := h.opts.Audit.Append(ctx, audit.Entry{Actor: audit.Actor{Type: audit.ActorUser, ID: p.ID}, Action: ActionPublisherRemoved,
		Target: audit.Target{Type: "publisher", ID: name}, Details: details}); err != nil {
		h.log.ErrorContext(ctx, "modules api: recording the end of a subscription failed; it goes on", "publisher", name, "err", err)
		writeError(w, http.StatusInternalServerError, "internal")
		return
	}
	switch err := sup.RemovePublisher(ctx, name); {
	case errors.Is(err, ErrServerManaged):
		writeError(w, http.StatusConflict, "server_managed")
		return
	case errors.Is(err, ErrPublisherUnknown):
		// Gone already: only the row is left.
	case err != nil:
		h.unavailable(w, r, "removing a publisher", err)
		return
	}
	if _, err := h.opts.Store.DB().ExecContext(ctx, `DELETE FROM module_publishers WHERE publisher = ?`, name); err != nil {
		h.log.ErrorContext(ctx, "modules api: deleting a subscription failed", "publisher", name, "err", err)
		writeError(w, http.StatusInternalServerError, "internal")
		return
	}
	h.callsMu.Lock()
	delete(h.refreshed, name)
	h.callsMu.Unlock()
	h.notifyManagers(ctx, "removed", name, s.Fingerprint)
	w.WriteHeader(http.StatusNoContent)
}

// fetchPublisher fetches the catalog of a subscription now ("Fetch now"
// after the publisher fixed its catalog) and answers the result, or
// FetchPending as adding does. It only reads from an address already
// subscribed to, so it needs no fresh session.
func (h *Handler) fetchPublisher(w http.ResponseWriter, r *http.Request, _ access.Principal) {
	name := r.PathValue("publisher")
	if !ValidPublisher(name) {
		writeError(w, http.StatusBadRequest, "invalid_publisher")
		return
	}
	if h.publisherSupervisor(w) == nil {
		return
	}
	ctx := r.Context()
	s, ok, err := h.subscription(ctx, name)
	if err != nil {
		h.log.ErrorContext(ctx, "modules api: reading the subscriptions failed", "err", err)
		writeError(w, http.StatusInternalServerError, "internal")
		return
	}
	if !ok {
		writeError(w, http.StatusNotFound, "not_found")
		return
	}
	writeJSON(w, http.StatusOK, struct {
		Result string `json:"result"`
	}{h.fetchFirst(ctx, name, s.URL, 0)})
}

// refreshPublishers fetches, when the modules page opens, the catalogs
// of the subscriptions whose last fetch is missing or refreshAfter ago,
// all at once through fetchFirst, and waits for them together at most
// firstFetchWait. The core keeps the pace, not the surface: a fetch it
// started here counts as the last one even before its result is stored,
// so concurrent calls start each fetch once. Like fetchPublisher it only
// reads from addresses already subscribed to.
func (h *Handler) refreshPublishers(w http.ResponseWriter, r *http.Request, _ access.Principal) {
	if h.publisherSupervisor(w) == nil {
		return
	}
	ctx := r.Context()
	subs, err := h.subscriptions(ctx)
	if err != nil {
		h.log.ErrorContext(ctx, "modules api: reading the subscriptions failed", "err", err)
		writeError(w, http.StatusInternalServerError, "internal")
		return
	}
	now := h.opts.Now()
	var due []subscription
	h.callsMu.Lock()
	if h.refreshed == nil {
		h.refreshed = map[string]time.Time{}
	}
	for _, s := range subs {
		last, ok := h.refreshed[s.Publisher]
		if s.LastFetchAt != nil && (!ok || s.LastFetchAt.After(last)) {
			last, ok = *s.LastFetchAt, true
		}
		if ok && now.Sub(last) < refreshAfter {
			continue
		}
		h.refreshed[s.Publisher] = now
		due = append(due, s)
	}
	h.callsMu.Unlock()

	results := make(map[string]string, len(due))
	var mu sync.Mutex
	var wg sync.WaitGroup
	for _, s := range due {
		wg.Go(func() {
			code := h.fetchFirst(ctx, s.Publisher, s.URL, refreshAfter)
			mu.Lock()
			results[s.Publisher] = code
			mu.Unlock()
		})
	}
	wg.Wait()
	writeJSON(w, http.StatusOK, struct {
		Results map[string]string `json:"results"`
	}{results})
}

// notifyManagers tells every account that manages modules that publisher
// p was added or removed (kind), with the fingerprint of its key. A
// failure is logged and changes nothing else.
func (h *Handler) notifyManagers(ctx context.Context, kind, p, fp string) {
	if h.opts.Notifier == nil || h.opts.Managers == nil {
		return
	}
	ctx = context.WithoutCancel(ctx)
	accounts, err := h.opts.Managers(ctx)
	if err != nil {
		h.log.WarnContext(ctx, "modules api: reading who manages modules failed; nobody was notified", "publisher", p, "err", err)
		return
	}
	title, text := map[string]string{}, map[string]string{}
	vars := map[string]string{"publisher": p, "fingerprint": fp}
	for _, lang := range []string{"de", "en"} {
		title[lang] = i18n.T(lang, "modules.notify."+kind+".title", vars)
		text[lang] = i18n.T(lang, "modules.notify."+kind+".text", vars)
	}
	key := fmt.Sprintf("publisher.%s.%s.%d", kind, p, h.opts.Now().UnixNano())
	for _, a := range accounts {
		err := h.opts.Notifier.Send(ctx, notify.Notification{
			To: notify.Recipient{AccountID: a}, Source: NotifySource, Kind: "modules.publisher", Importance: notify.High,
			Title: title, Text: text, URL: publishersPage, Key: key,
		})
		if err != nil {
			h.log.WarnContext(ctx, "modules api: a notification about a publisher failed", "publisher", p, "err", err)
		}
	}
}

// publishersPage is the tab of the surface with the publishers.
const publishersPage = "/verwaltung/module?tab=publishers"

// fetchCall is a fetch fetchFirst started; code is set before done closes.
type fetchCall struct {
	done chan struct{}
	code string
}

// fetchFirst fetches the catalog of a new subscription and waits for the
// result at most firstFetchWait; then it answers FetchPending and the
// fetch goes on. While a fetch of p at url it started is running or
// waiting, it waits for that one instead of starting another, so asking
// again and again never piles up fetches. With fresh > 0 a fetch that
// finds a result younger than fresh, once it is its turn, answers that
// one instead of asking the publisher again (see fetchOne).
func (h *Handler) fetchFirst(ctx context.Context, p, url string, fresh time.Duration) string {
	id := p + "\x00" + url
	h.callsMu.Lock()
	c := h.fetchCalls[id]
	if c == nil {
		c = &fetchCall{done: make(chan struct{})}
		if h.fetchCalls == nil {
			h.fetchCalls = map[string]*fetchCall{}
		}
		h.fetchCalls[id] = c
		go func() {
			c.code = h.fetchOne(context.WithoutCancel(ctx), p, url, fresh)
			h.callsMu.Lock()
			delete(h.fetchCalls, id)
			h.callsMu.Unlock()
			close(c.done)
		}()
	}
	h.callsMu.Unlock()
	select {
	case <-c.done:
		if c.code == "" {
			return FetchPending
		}
		return c.code
	case <-h.after(firstFetchWait):
		return FetchPending
	}
}

// fetchOne fetches the catalog of publisher p at url, hands it to the
// supervisor and keeps the result code with the time. Only the code is
// kept or logged, never content. It returns "" when the supervisor did
// not answer; the result stays as it was then. With fresh > 0 it first
// looks, once it holds fetchMu, whether another fetch (the hourly one)
// stored a result less than fresh ago while it waited, and answers that.
func (h *Handler) fetchOne(ctx context.Context, p, url string, fresh time.Duration) string {
	h.fetchMu.Lock()
	defer h.fetchMu.Unlock()
	if fresh > 0 {
		if code := h.fetchedSince(ctx, p, h.opts.Now().Add(-fresh)); code != "" {
			return code
		}
	}
	raw, sig, code := h.fetcher.fetch(ctx, url)
	rotated := ""
	if code == "" {
		res, err := h.opts.Publishers.ImportCatalog(ctx, p, raw, sig)
		var ok bool
		if code, ok = importResult(err); !ok {
			h.log.WarnContext(ctx, "modules: handing a catalog to the supervisor failed; tried again later", "publisher", p)
			h.syncKey(ctx, p, "")
			return ""
		}
		if err == nil && res.Rotated {
			rotated = res.Fingerprint
		}
	}
	h.syncKey(ctx, p, rotated)
	at := h.opts.Now().UTC().Truncate(time.Second).Format(time.RFC3339)
	if _, err := h.opts.Store.DB().ExecContext(ctx, `UPDATE module_publishers SET last_fetch_at = ?, last_fetch_result = ? WHERE publisher = ?`,
		at, code, p); err != nil {
		h.log.ErrorContext(ctx, "modules: storing the result of a fetch failed", "publisher", p, "err", err)
	}
	h.log.InfoContext(ctx, "modules: catalog of a publisher fetched", "publisher", p, "result", code)
	return code
}

// syncKey compares the key the supervisor holds for the browser
// publisher p with the fingerprint of the subscription and records a
// change with keyRotated. It works from state, not from the answer of
// one import, so a rotation by "vos-supervisor catalog import", a lost
// answer or a catalog not stored after the keys changed still reach the
// audit log and the managers, once: afterwards both fingerprints match.
// rotated is the fingerprint an import just reported; it only counts
// when the supervisor cannot be asked.
func (h *Handler) syncKey(ctx context.Context, p, rotated string) {
	ctx = context.WithoutCancel(ctx)
	fp := rotated
	known, err := h.opts.Publishers.Publishers(ctx)
	if err == nil {
		fp = ""
		for _, k := range known {
			if k.Publisher == p && k.Source == SourceBrowser {
				fp = k.Fingerprint
			}
		}
	}
	if fp != "" {
		h.keyRotated(ctx, p, fp)
	}
}

// keyRotated records that the supervisor changed the key of publisher p
// to the key with fingerprint fp, when the subscription still names
// another: the fingerprint of the subscription, the audit log and a
// notification of everybody who manages modules, so they can compare the
// new key on a second channel. The supervisor changed the key already; a
// failure here is logged.
func (h *Handler) keyRotated(ctx context.Context, p, fp string) {
	s, ok, err := h.subscription(ctx, p)
	if err != nil {
		h.log.ErrorContext(ctx, "modules: reading the subscription failed; key not compared", "publisher", p, "err", err)
		return
	}
	if !ok || s.Fingerprint == fp {
		return
	}
	old := s.Fingerprint
	if _, err := h.opts.Store.DB().ExecContext(ctx, `UPDATE module_publishers SET fingerprint = ? WHERE publisher = ?`, fp, p); err != nil {
		h.log.ErrorContext(ctx, "modules: storing the new key of a publisher failed", "publisher", p, "err", err)
	}
	if _, err := h.opts.Audit.Append(ctx, audit.Entry{Actor: fetchActor, Action: ActionPublisherKeyRotated,
		Target: audit.Target{Type: "publisher", ID: p}, Details: map[string]string{"old_fingerprint": old, "fingerprint": fp}}); err != nil {
		h.log.ErrorContext(ctx, "modules: recording the new key of a publisher failed", "publisher", p, "err", err)
	}
	h.log.WarnContext(ctx, "modules: a publisher changed its key to its replacement key", "publisher", p, "old_key", old, "key", fp)
	h.notifyManagers(ctx, "key_rotated", p, fp)
}

// fetchedSince answers the stored result of p when its last fetch is
// after since, else "".
func (h *Handler) fetchedSince(ctx context.Context, p string, since time.Time) string {
	var at sql.NullString
	var code string
	err := h.opts.Store.DB().QueryRowContext(ctx,
		`SELECT last_fetch_at, coalesce(last_fetch_result, '') FROM module_publishers WHERE publisher = ?`, p).Scan(&at, &code)
	if err != nil || !at.Valid {
		return ""
	}
	t, err := time.Parse(time.RFC3339, at.String)
	if err != nil || !t.After(since) {
		return ""
	}
	return code
}

// fetchDue fetches every catalog whose last fetch is fetchEvery (less
// fetchSlack) ago or that was never fetched.
func (h *Handler) fetchDue(ctx context.Context) {
	if h.opts.Publishers == nil {
		return
	}
	subs, err := h.subscriptions(ctx)
	if err != nil {
		h.log.ErrorContext(ctx, "modules: reading the subscriptions failed; no catalog fetched", "err", err)
		return
	}
	now := h.opts.Now()
	for _, s := range subs {
		if ctx.Err() != nil {
			return
		}
		if s.LastFetchAt == nil || !now.Before(s.LastFetchAt.Add(fetchEvery-fetchSlack)) {
			h.fetchOne(ctx, s.Publisher, s.URL, 0)
		}
	}
}

// RunCatalogFetch fetches the catalogs of the subscriptions every hour
// until ctx ends: it looks every fetchCheck for those due, the first time
// after a random part of fetchCheck, so servers do not all ask at the
// same minute.
func (h *Handler) RunCatalogFetch(ctx context.Context) {
	wait := h.jitter()
	for {
		select {
		case <-ctx.Done():
			return
		case <-h.after(wait):
		}
		h.fetchDue(ctx)
		wait = fetchCheck
	}
}

func defaultJitter() time.Duration { return rand.N(fetchCheck) }
