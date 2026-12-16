package inbox

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"slices"
	"sync"
	"time"

	"github.com/vereinos/vereinos/modules/finanzen/internal/notify"
	"github.com/vereinos/vereinos/modules/finanzen/internal/retention"
	"github.com/vereinos/vereinos/modules/finanzen/internal/store"
)

// NotifyKind is the kind of notification of a disturbed source
// (provides.notifications).
const NotifyKind = "finanzen.inbox"

// Failures is how many failed fetches in a row make a source disturbed:
// one notification, and the daily run tries it once a day only.
const Failures = 3

// The time limits of a fetch (docs/finanzen-verfahren.md section 17).
const (
	// PageTimeout bounds one page; the core waits 8 s for the source.
	PageTimeout = 10 * time.Second
	// SourcesTimeout bounds the list of sources.
	SourcesTimeout = 3 * time.Second
	// Pause lies between two pages.
	Pause = 100 * time.Millisecond
	// BusyWait lies before the one repetition after a 429 of the core.
	BusyWait = time.Second
	// ManualBudget: "Jetzt abholen" starts no page after it; ManualHard
	// ends the fetch, so the answer comes before the WriteTimeout (30 s).
	ManualBudget = 20 * time.Second
	ManualHard   = 29 * time.Second
	// DailyBudget, DailyHard: the same for the daily run, which reads at
	// most DailyPages pages per source.
	DailyBudget = 5*time.Minute - PageTimeout
	DailyHard   = 5 * time.Minute
	DailyPages  = 50
	// ReconcileRest lies between the end of a successful reconciliation
	// and the next one of the same account.
	ReconcileRest = 5 * time.Second
)

// ErrFetchRunning means a fetch runs already.
var ErrFetchRunning = errors.New("inbox: fetch running")

// Store is what the fetch needs of the database (*store.Store).
type Store interface {
	Today() time.Time
	Settings(ctx context.Context) (store.Settings, error)
	RestorePending(ctx context.Context) (bool, error)
	LedgerSources(ctx context.Context) ([]store.LedgerSource, error)
	LedgerSource(ctx context.Context, module string) (store.LedgerSource, error)
	StoreInboxPage(ctx context.Context, p store.InboxPage, sub string, audited bool) (store.PageResult, error)
	ResetInboxSource(ctx context.Context, module, epoch string, head int64, sub string) error
	InboxSourceFailed(ctx context.Context, module, code string) (store.LedgerSource, error)
	MarkInboxNotified(ctx context.Context, module, failingSince string) error
	ReconcileRows(ctx context.Context, module string, year int) (store.ReconcileInput, error)
}

// Notifier sends a notification (*notify.Sender).
type Notifier interface {
	Send(ctx context.Context, n notify.Notification) (int, error)
}

// Config wires a Fetcher. Zero durations are the constants above; only
// tests set others.
type Config struct {
	CoreURL      string
	ClientID     string
	ClientSecret string
	// Client must have time limits.
	Client *http.Client
	Store  Store
	// Notifier is nil when nothing is sent.
	Notifier Notifier
	Logger   *slog.Logger

	PageTimeout    time.Duration
	SourcesTimeout time.Duration
	Pause          time.Duration
	BusyWait       time.Duration
	ManualBudget   time.Duration
	ManualHard     time.Duration
	DailyBudget    time.Duration
	DailyHard      time.Duration
	DailyPages     int
	ReconcileRest  time.Duration
}

// Fetcher fetches the sources; one fetch at a time in the module.
type Fetcher struct {
	cfg Config
	// running holds a token while a fetch runs.
	running chan struct{}
	// reconciling holds a token while a reconciliation runs (ids.go).
	reconciling chan struct{}

	mu sync.Mutex
	// dailyTried is the day the daily run last tried each source.
	dailyTried map[string]time.Time
	// reconcileRest is, per account, the end of its rest after a
	// successful reconciliation (ids.go).
	reconcileRest map[string]time.Time
}

// New returns a fetcher.
func New(cfg Config) *Fetcher {
	def := func(d *time.Duration, v time.Duration) {
		if *d <= 0 {
			*d = v
		}
	}
	def(&cfg.PageTimeout, PageTimeout)
	def(&cfg.SourcesTimeout, SourcesTimeout)
	def(&cfg.Pause, Pause)
	def(&cfg.BusyWait, BusyWait)
	def(&cfg.ManualBudget, ManualBudget)
	def(&cfg.ManualHard, ManualHard)
	def(&cfg.DailyBudget, DailyBudget)
	def(&cfg.DailyHard, DailyHard)
	def(&cfg.ReconcileRest, ReconcileRest)
	if cfg.DailyPages <= 0 {
		cfg.DailyPages = DailyPages
	}
	if cfg.Logger == nil {
		cfg.Logger = slog.New(slog.DiscardHandler)
	}
	return &Fetcher{cfg: cfg, running: make(chan struct{}, 1), reconciling: make(chan struct{}, 1), dailyTried: map[string]time.Time{},
		reconcileRest: map[string]time.Time{}}
}

// Result is what a fetch did with one source. Error is the code of a
// failure (invalid, unavailable, missing, storage); More says the source has more
// than this fetch read (time or page limit, a busy core).
type Result struct {
	Module     string `json:"module"`
	Stored     int    `json:"stored"`
	Ignored    int    `json:"ignored"`
	Superseded int    `json:"superseded"`
	Conflicts  int    `json:"conflicts"`
	More       bool   `json:"more"`
	Error      string `json:"error,omitempty"`
}

// run is one fetch over sources.
type run struct {
	sub      string
	daily    bool
	budget   time.Time
	maxPages int
}

// Fetch is "Jetzt abholen" by sub: module, or every connected source not
// disconnected for "". Errors: ErrFetchRunning, store.ErrRestoreUnconfirmed,
// store.ErrNotFound (module not connected), store.ErrSourceDisconnected.
// The fetch ends within ManualHard, even when the caller goes away.
func (f *Fetcher) Fetch(ctx context.Context, module, sub string) ([]Result, error) {
	select {
	case f.running <- struct{}{}:
	default:
		return nil, ErrFetchRunning
	}
	defer func() { <-f.running }()
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), f.cfg.ManualHard)
	defer cancel()
	start := time.Now()
	pending, err := f.cfg.Store.RestorePending(ctx)
	if err != nil {
		return nil, err
	}
	if pending {
		return nil, store.ErrRestoreUnconfirmed
	}
	var sources []store.LedgerSource
	if module != "" {
		src, err := f.cfg.Store.LedgerSource(ctx, module)
		if err != nil {
			return nil, err
		}
		if src.DisconnectedAt != nil {
			return nil, store.ErrSourceDisconnected
		}
		sources = []store.LedgerSource{src}
	} else if sources, err = f.cfg.Store.LedgerSources(ctx); err != nil {
		return nil, err
	}
	sources = slices.DeleteFunc(sources, disconnected)
	return f.fetch(ctx, sources, run{sub: sub, budget: start.Add(f.cfg.ManualBudget)}), nil
}

// FetchDaily is the fetch of the daily run: every connected source not
// disconnected one after the other, at most DailyPages pages each and DailyHard in all; a
// disturbed source (Failures in a row) only once a day. It waits for a
// running "Jetzt abholen" and skips everything while a restore waits for
// its confirmation.
func (f *Fetcher) FetchDaily(ctx context.Context) []Result {
	select {
	case f.running <- struct{}{}:
	case <-ctx.Done():
		return nil
	}
	defer func() { <-f.running }()
	ctx, cancel := context.WithTimeout(ctx, f.cfg.DailyHard)
	defer cancel()
	start := time.Now()
	log := f.cfg.Logger
	pending, err := f.cfg.Store.RestorePending(ctx)
	switch {
	case err != nil:
		log.ErrorContext(ctx, "finanzen: inbox: restore state", "err", err)
		return nil
	case pending:
		log.InfoContext(ctx, "finanzen: inbox: skipped, restore unconfirmed")
		return nil
	}
	all, err := f.cfg.Store.LedgerSources(ctx)
	if err != nil {
		log.ErrorContext(ctx, "finanzen: inbox: sources", "err", err)
		return nil
	}
	today := f.cfg.Store.Today()
	var sources []store.LedgerSource
	f.mu.Lock()
	for _, src := range slices.DeleteFunc(all, disconnected) {
		if src.Failures >= Failures && f.dailyTried[src.Module].Equal(today) {
			log.InfoContext(ctx, "finanzen: inbox: disturbed source skipped today", "source", src.Module, "failures", src.Failures)
			continue
		}
		f.dailyTried[src.Module] = today
		sources = append(sources, src)
	}
	f.mu.Unlock()
	return f.fetch(ctx, sources, run{daily: true, budget: start.Add(f.cfg.DailyBudget), maxPages: f.cfg.DailyPages})
}

// disconnected reports whether src is disconnected (F8-ii-d): no fetch,
// no reconciliation asks for it.
func disconnected(src store.LedgerSource) bool { return src.DisconnectedAt != nil }

// fetch reads sources one after the other.
func (f *Fetcher) fetch(ctx context.Context, sources []store.LedgerSource, r run) []Result {
	out := make([]Result, 0, len(sources))
	if len(sources) == 0 {
		return out
	}
	core, err := f.CoreSources(ctx)
	for _, src := range sources {
		res := Result{Module: src.Module}
		var cs *CoreSource
		for i := range core {
			if core[i].Module == src.Module {
				cs = &core[i]
			}
		}
		switch {
		case ctx.Err() != nil || time.Now().After(r.budget):
			res.More = true
		case err != nil:
			f.failed(ctx, src.Module, store.SourceUnavailable, &res)
		case cs == nil:
			f.failed(ctx, src.Module, store.SourceMissing, &res)
		default:
			f.fetchSource(ctx, src, *cs, r, &res)
		}
		out = append(out, res)
	}
	return out
}

// fetchSource reads the pages of src until head, a limit or a failure.
func (f *Fetcher) fetchSource(ctx context.Context, src store.LedgerSource, cs CoreSource, r run, res *Result) {
	start := time.Now()
	log := f.cfg.Logger
	cursor, epoch := src.Cursor, src.Epoch
	resets, pages, audited := 0, 0, false
	defer func() {
		log.InfoContext(ctx, "finanzen: inbox fetched", "source", src.Module, "daily", r.daily, "pages", pages,
			"stored", res.Stored, "ignored", res.Ignored, "superseded", res.Superseded, "conflicts", res.Conflicts,
			"more", res.More, "error", res.Error, "duration_ms", time.Since(start).Milliseconds())
	}()
	for {
		if r.maxPages > 0 && pages >= r.maxPages {
			res.More = true
			return
		}
		if pages > 0 && !sleep(ctx, f.cfg.Pause) || time.Now().After(r.budget) {
			res.More = true
			return
		}
		pages++
		p, err := f.pageRetry(ctx, cs, cursor)
		var fe *fetchError
		switch {
		case errors.As(err, &fe) && (fe.busy || ctx.Err() != nil):
			// A busy core, or the fetch's own time ran out during the page
			// (it gets at most what is left): a slow source is not a
			// disturbed one.
			res.More = true
			return
		case errors.As(err, &fe):
			f.failed(ctx, src.Module, fe.code, res)
			return
		}
		if (epoch != nil && p.Epoch != *epoch) || cursor > p.Head {
			resets++
			if resets > 1 {
				// A feed that resets again within one fetch is not to be
				// trusted with a loop.
				f.failed(ctx, src.Module, store.SourceInvalid, res)
				return
			}
			if err := f.cfg.Store.ResetInboxSource(ctx, src.Module, p.Epoch, p.Head, r.sub); err != nil {
				f.refused(ctx, src.Module, "reset", err, res)
				return
			}
			log.InfoContext(ctx, "finanzen: inbox: source reset", "source", src.Module)
			cursor, epoch = 0, &p.Epoch
			continue
		}
		if len(p.Entries) == 0 && cursor < p.Head {
			// Entries announced but none delivered: it must not pass for
			// a success.
			f.failed(ctx, src.Module, store.SourceInvalid, res)
			return
		}
		page := store.InboxPage{Module: src.Module, Epoch: p.Epoch, Head: p.Head, After: cursor, Cursor: cursor,
			Entries: make([]store.LedgerEntry, len(p.Entries))}
		for i, e := range p.Entries {
			page.Entries[i] = e.LedgerEntry
			page.Cursor = e.Seq
		}
		pr, err := f.cfg.Store.StoreInboxPage(ctx, page, r.sub, audited)
		if err != nil {
			f.refused(ctx, src.Module, "storing a page", err, res)
			return
		}
		audited = audited || pr.Audited
		res.Stored += pr.Stored
		res.Ignored += pr.Ignored
		res.Superseded += pr.Superseded
		res.Conflicts += pr.Conflicts
		cursor, epoch = page.Cursor, &page.Epoch
		if cursor >= p.Head {
			return
		}
	}
}

// refused handles err of the store on a page of module: a moved cursor,
// a restore waiting for its confirmation or the end of the fetch leave
// the rest for the next fetch; a source disconnected meanwhile ends the
// fetch quietly, storing and counting nothing. Anything else is a failure, so a page the
// store refuses never blocks the source unseen: invalid when the store
// refused the content (store.ErrInvalid), storage when the treasury's own
// database failed.
func (f *Fetcher) refused(ctx context.Context, module, what string, err error, res *Result) {
	if errors.Is(err, store.ErrSourceDisconnected) {
		f.cfg.Logger.InfoContext(ctx, "finanzen: inbox: source disconnected during the fetch", "source", module)
		return
	}
	if errors.Is(err, store.ErrInboxMoved) || errors.Is(err, store.ErrRestoreUnconfirmed) || ctx.Err() != nil {
		res.More = true
		return
	}
	code := store.SourceStorage
	if errors.Is(err, store.ErrInvalid) {
		code = store.SourceInvalid
	}
	f.cfg.Logger.ErrorContext(ctx, "finanzen: inbox: "+what+" failed", "source", module, "error", code, "err", err)
	f.failed(ctx, module, code, res)
}

// pageRetry is page, once more after BusyWait when the core is busy.
func (f *Fetcher) pageRetry(ctx context.Context, cs CoreSource, after int64) (feedPage, error) {
	p, err := f.page(ctx, cs, after)
	var fe *fetchError
	if errors.As(err, &fe) && fe.busy && sleep(ctx, f.cfg.BusyWait) {
		p, err = f.page(ctx, cs, after)
	}
	return p, err
}

// sleep waits d and reports false if ctx ended first.
func sleep(ctx context.Context, d time.Duration) bool {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-t.C:
		return true
	case <-ctx.Done():
		return false
	}
}

// failed counts a failure of module and, from the Failures-th in a row,
// notifies notify_role once per disturbance. A source disconnected
// meanwhile has no failure.
func (f *Fetcher) failed(ctx context.Context, module, code string, res *Result) {
	log := f.cfg.Logger
	// The count must not be lost when the fetch's own time is up; the
	// notification waits for the next failure then.
	src, err := f.cfg.Store.InboxSourceFailed(context.WithoutCancel(ctx), module, code)
	if errors.Is(err, store.ErrSourceDisconnected) {
		log.InfoContext(ctx, "finanzen: inbox: source disconnected during the fetch", "source", module)
		return
	}
	res.Error = code
	if err != nil {
		log.ErrorContext(ctx, "finanzen: inbox: counting a failure failed", "source", module, "err", err)
		return
	}
	log.WarnContext(ctx, "finanzen: inbox: source failed", "source", module, "error", code, "failures", src.Failures)
	if f.cfg.Notifier == nil || src.Failures < Failures || src.NotifiedAt != nil || src.FailingSince == nil || ctx.Err() != nil {
		return
	}
	settings, err := f.cfg.Store.Settings(ctx)
	if err != nil {
		log.ErrorContext(ctx, "finanzen: inbox: settings", "err", err)
		return
	}
	status, err := f.cfg.Notifier.Send(ctx, Notification(module, code, *src.FailingSince, settings.NotifyRole))
	switch {
	case err != nil:
		log.WarnContext(ctx, "finanzen: inbox: notification not sent", "source", module, "err", "network")
		return
	case status != http.StatusAccepted:
		log.WarnContext(ctx, "finanzen: inbox: notification not sent", "source", module, "status", status)
		return
	}
	if err := f.cfg.Store.MarkInboxNotified(ctx, module, *src.FailingSince); err != nil {
		log.ErrorContext(ctx, "finanzen: inbox: remembering the notification failed", "source", module, "err", err)
	}
}

// NotifyKey is the key of the notification of the disturbance of module
// since failingSince: no person, and the same disturbance the same key.
func NotifyKey(module, failingSince string) string {
	return "finanzen-inbox-" + module + "-" + failingSince
}

// Notification is the notice that module failed Failures times in a row
// since failingSince (RFC 3339), last with code, for role. No amounts.
func Notification(module, code, failingSince, role string) notify.Notification {
	sinceDe, sinceEn := failingSince, failingSince
	if t, err := time.Parse(time.RFC3339, failingSince); err == nil {
		sinceDe = retention.Local(t).Format("02.01.2006 15:04")
		sinceEn = t.UTC().Format("2006-01-02 15:04") + " UTC"
	}
	var de, en string
	switch code {
	case store.SourceStorage:
		return notify.Notification{Role: role, Kind: NotifyKind, Importance: "normal", Key: NotifyKey(module, failingSince),
			Title: notify.Text{"de": "Eingangskorb: Vorschläge von " + module + " nicht gespeichert",
				"en": "Ledger inbox: suggestions of " + module + " not stored"},
			Text: notify.Text{
				"de": "Die Vereinskasse konnte seit " + sinceDe + " mehrmals in Folge die Buchungsvorschläge von " + module +
					" nicht speichern. Das liegt am Speicher dieses Servers, nicht an der Quelle; bitte die Betreuung des Servers informieren.",
				"en": "Since " + sinceEn + " the club treasury failed several times in a row to store the booking suggestions of " + module +
					". The cause is the storage of this server, not the source; please tell whoever runs the server.",
			},
		}
	case store.SourceInvalid:
		de, en = "liefert ungültige Daten", "delivers invalid data"
	case store.SourceMissing:
		de, en = "ist nicht mehr installiert oder liefert keine Vorschläge", "is no longer installed or delivers no suggestions"
	default:
		de, en = "ist nicht erreichbar", "cannot be reached"
	}
	return notify.Notification{Role: role, Kind: NotifyKind, Importance: "normal", Key: NotifyKey(module, failingSince),
		Title: notify.Text{"de": "Eingangskorb: Quelle " + module + " " + de, "en": "Ledger inbox: source " + module + " " + en},
		Text: notify.Text{
			"de": "Die Vereinskasse konnte seit " + sinceDe + " mehrmals in Folge keine Buchungsvorschläge von " + module +
				" abholen. Der Tageslauf versucht es einmal täglich weiter; „Jetzt abholen“ im Eingangskorb geht jederzeit.",
			"en": "Since " + sinceEn + " the club treasury failed several times in a row to fetch booking suggestions from " + module +
				". The daily run keeps trying once a day; \"Fetch now\" in the ledger inbox works at any time.",
		},
	}
}
