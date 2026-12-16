// Package calendar keeps the events modules report (docs/kalender.md):
// modules put and cancel them through /api/v1/module/calendar/events/{key}
// (NewModuleHandler), every account reads those it may see through the
// session API (NewHandler), on the desk (DeskSource) and, with a secret
// link, in its own calendar app (iCal, ics.go). Accounts with
// access.CalendarManage keep the events of the club itself, the source
// CoreSource, through the session API (manage.go).
//
// Who sees an event is decided when reading: the account is active, may
// see the module (sdk/topbar.md) or, for CoreSource, is no guest, and is
// the audience of the event (itself, a role it holds now, or all). Logs
// name source, reason and counts only, never tokens, texts, subjects or
// account IDs.
package calendar

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/vereinos/vereinos/core/internal/access"
	"github.com/vereinos/vereinos/core/internal/audit"
	"github.com/vereinos/vereinos/core/internal/desk"
	"github.com/vereinos/vereinos/core/internal/manifest"
	"github.com/vereinos/vereinos/core/internal/oidc"
	"github.com/vereinos/vereinos/core/internal/store"
)

// Limits and retention (docs/datenschutz/kalender.md).
const (
	// MaxPerSource is how many events one module, or the club as
	// CoreSource, may keep.
	MaxPerSource = 5000
	// MaxDuration is the longest event.
	MaxDuration = 31 * 24 * time.Hour
	// MaxAheadYears is how far in the future an event may start.
	MaxAheadYears = 2
	// MaxLocationLen is the length limit of the location, in characters.
	MaxLocationLen = 200
	// MaxRangeDays is the longest window of GET /api/v1/calendar.
	MaxRangeDays = 92
	// MaxEvents is how many events one answer carries at most.
	MaxEvents = 1000
	// Retention is how long an event is kept after its end.
	Retention = 90 * 24 * time.Hour
	// FeedBehind and FeedAhead are the window of the iCal feed.
	FeedBehind = 30 * 24 * time.Hour
	FeedAhead  = 365 * 24 * time.Hour
	// DefaultZone is the time zone when a request names none or an
	// unknown one: the club's.
	DefaultZone = "Europe/Berlin"
)

const dateLayout = "2006-01-02"

// CoreSource is the source of the events the club keeps itself. "core" is
// no valid module ID (manifest.ReservedIDs), so no module can write or
// claim it.
const CoreSource = "core"

// coreName is the name of the filter of CoreSource.
var coreName = map[string]string{"de": "Verein", "en": "Club"}

var (
	// keyPattern is the pattern of an event key of a module.
	keyPattern = regexp.MustCompile(`^[A-Za-z0-9._-]{1,128}$`)
	// subjectPattern: base64url of an HMAC-SHA256 (oidc pairwise).
	subjectPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{43}$`)
	// rolePattern: a role ID (roles.checkRoleID).
	rolePattern = regexp.MustCompile(`^[a-z][a-z0-9-]{1,31}$`)
)

var (
	// ErrTooMany means the module keeps MaxPerSource events already.
	ErrTooMany = errors.New("calendar: too many events")
	// ErrNotFound means there is no feed for that token, or no event of
	// CoreSource with that ID.
	ErrNotFound = errors.New("calendar: not found")
)

// ValidationError lists the invalid fields with a reason each.
type ValidationError struct {
	Fields map[string]string
}

func (e *ValidationError) Error() string {
	keys := make([]string, 0, len(e.Fields))
	for k := range e.Fields {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return "calendar: invalid " + strings.Join(keys, ", ")
}

// Rights tells whether an account holds a right and whether it is a
// guest (roles.Service).
type Rights interface {
	access.ModuleViewer
}

// Options configures New.
type Options struct {
	Store  *store.Store
	Rights Rights
	// Clients returns the registered OIDC clients, the modules: only their
	// events are shown, and the purge deletes those of removed ones.
	Clients func(ctx context.Context) ([]oidc.Client, error)
	// ModuleURLs returns the addresses of the module surfaces by module
	// ID (ingress.ModuleURL), read at every call; a module may link only
	// there or to the core. A value that is no absolute http(s) URL is
	// left out; nil means none.
	ModuleURLs func() map[string]string
	// PublicURL is public_url: the host of the UIDs and the start of the
	// feed links.
	PublicURL string
	// Audit records every change of an event of CoreSource. Without it
	// those changes fail; modules and readers do not need it.
	Audit *audit.Log
	// Now replaces time.Now; tests move the clock.
	Now    func() time.Time
	Logger *slog.Logger
}

// Service stores, lists and purges events and keeps the feed tokens. It is
// safe for concurrent use.
type Service struct {
	st         *store.Store
	db         *sql.DB
	rights     Rights
	clients    func(ctx context.Context) ([]oidc.Client, error)
	moduleURLs func() map[string]string
	publicURL  string
	audit      *audit.Log
	host       string
	berlin     *time.Location
	now        func() time.Time
	log        *slog.Logger
}

// New builds the service.
func New(opts Options) (*Service, error) {
	if opts.Store == nil || opts.Rights == nil || opts.Clients == nil {
		return nil, errors.New("calendar: store, rights and clients are required")
	}
	pub, err := url.Parse(opts.PublicURL)
	if err != nil || (pub.Scheme != "http" && pub.Scheme != "https") || pub.Hostname() == "" {
		return nil, fmt.Errorf("calendar: public URL %q is not an absolute http(s) URL", opts.PublicURL)
	}
	berlin, err := time.LoadLocation(DefaultZone)
	if err != nil {
		return nil, fmt.Errorf("calendar: time zone %s: %w", DefaultZone, err)
	}
	s := &Service{st: opts.Store, db: opts.Store.DB(), rights: opts.Rights, clients: opts.Clients,
		moduleURLs: opts.ModuleURLs, publicURL: strings.TrimSuffix(opts.PublicURL, "/"), audit: opts.Audit, host: strings.ToLower(pub.Hostname()),
		berlin: berlin, now: opts.Now, log: opts.Logger}
	if s.moduleURLs == nil {
		s.moduleURLs = func() map[string]string { return nil }
	}
	if s.now == nil {
		s.now = time.Now
	}
	if s.log == nil {
		s.log = slog.Default()
	}
	return s, nil
}

// Recipient is the audience of an event: exactly one of an account, a
// role or all.
type Recipient struct {
	AccountID string
	Role      string
	All       bool
}

// Input is an event as a module puts it, or the club as CoreSource.
type Input struct {
	// Source is the module ID or CoreSource, Key its key for the event.
	Source, Key string
	To          Recipient
	// Title by language, required, at most 120 characters each.
	Title map[string]string
	// Text by language, optional, at most 300 characters each.
	Text map[string]string
	// Location is optional, at most MaxLocationLen characters.
	Location string
	// URL is optional: a core path or the module's own address; always
	// empty for CoreSource.
	URL    string
	AllDay bool
	// Start and End of a timed event; End is after Start.
	Start, End time.Time
	// StartDate and EndDate (YYYY-MM-DD, exclusive) of an all-day event.
	StartDate, EndDate string
}

// Event is a stored event as readers get it.
type Event struct {
	ID       string
	Source   string
	Title    map[string]string
	Text     map[string]string // nil without a text
	Location string
	URL      string
	AllDay   bool
	// Start and End of a timed event, in UTC.
	Start, End time.Time
	// StartDate and EndDate (exclusive) of an all-day event.
	StartDate, EndDate string
	UpdatedAt          time.Time
	// To is the audience. It stays in the core: eventJSON, the iCal feed
	// and the exports never carry it.
	To Recipient
}

// check validates in and returns the invalid fields.
func (s *Service) check(in *Input) map[string]string {
	fields := map[string]string{}
	if in.Source != CoreSource && !manifest.ValidID(in.Source) {
		fields["source"] = "invalid"
	}
	if !keyPattern.MatchString(in.Key) {
		fields["key"] = "invalid"
	}
	set := 0
	if in.To.AccountID != "" {
		set++
	}
	if in.To.Role != "" {
		set++
		if !rolePattern.MatchString(in.To.Role) {
			fields["to.role"] = "invalid"
		}
	}
	if in.To.All {
		set++
	}
	if set != 1 {
		fields["to"] = "invalid"
	}
	switch {
	case len(in.Title) == 0:
		fields["title"] = "required"
	case !desk.ValidText(desk.Text{ByLang: in.Title}, desk.MaxTitleLen):
		fields["title"] = "invalid"
	}
	if len(in.Text) == 0 {
		in.Text = nil
	} else if !desk.ValidText(desk.Text{ByLang: in.Text}, desk.MaxTextLen) {
		fields["text"] = "invalid"
	}
	if in.Location != "" && (!utf8.ValidString(in.Location) || utf8.RuneCountInString(in.Location) > MaxLocationLen ||
		strings.ContainsFunc(in.Location, unicode.IsControl)) {
		fields["location"] = "invalid"
	}
	if in.URL != "" && (in.Source == CoreSource || !s.validURL(in.Source, in.URL)) {
		fields["url"] = "invalid"
	}
	now := s.now()
	if in.AllDay {
		start, err1 := time.Parse(dateLayout, in.StartDate)
		end, err2 := time.Parse(dateLayout, in.EndDate)
		switch {
		case err1 != nil:
			fields["startDate"] = "invalid"
		case start.After(now.AddDate(MaxAheadYears, 0, 0)):
			fields["startDate"] = "too_late"
		}
		switch {
		case err2 != nil:
			fields["endDate"] = "invalid"
		case err1 == nil && !end.After(start):
			fields["endDate"] = "before_start"
		case err1 == nil && end.Sub(start) > MaxDuration:
			fields["endDate"] = "too_long"
		}
		return fields
	}
	in.Start, in.End = in.Start.UTC().Truncate(time.Second), in.End.UTC().Truncate(time.Second)
	if in.Start.After(now.AddDate(MaxAheadYears, 0, 0)) {
		fields["start"] = "too_late"
	}
	switch {
	case !in.End.After(in.Start):
		fields["end"] = "before_start"
	case in.End.Sub(in.Start) > MaxDuration:
		fields["end"] = "too_long"
	}
	return fields
}

// validURL applies the rules of desk.Item; a module may in addition link
// only to a core path or to its own address (as notifications).
func (s *Service) validURL(source, raw string) bool {
	if !desk.ValidURL(raw) {
		return false
	}
	if strings.HasPrefix(raw, "/") {
		return true
	}
	own, ok := origin(s.moduleURLs()[source])
	if !ok {
		return false
	}
	o, ok := origin(raw)
	return ok && o == own
}

// origin returns scheme://host[:port] of an absolute http(s) URL,
// lowercased, without a trailing dot and without the default port.
func origin(raw string) (string, bool) {
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" || u.User != nil || u.Opaque != "" {
		return "", false
	}
	scheme := strings.ToLower(u.Scheme)
	host := strings.TrimSuffix(strings.ToLower(u.Hostname()), ".")
	port := u.Port()
	if (scheme == "http" && port == "80") || (scheme == "https" && port == "443") {
		port = ""
	}
	if strings.Contains(host, ":") {
		host = "[" + host + "]"
	}
	if port != "" {
		host += ":" + port
	}
	return scheme + "://" + host, true
}

// Put stores in, or replaces the event of the module with the same key;
// the ID stays. It returns a *ValidationError for an invalid in and
// ErrTooMany if a new event would exceed MaxPerSource.
func (s *Service) Put(ctx context.Context, in Input) error {
	if fields := s.check(&in); len(fields) > 0 {
		return &ValidationError{Fields: fields}
	}
	err := s.st.Tx(ctx, func(tx *sql.Tx) error { return s.write(ctx, tx, in) })
	if errors.Is(err, ErrTooMany) {
		s.log.WarnContext(ctx, "calendar: event refused", "source", in.Source, "reason", "too_many")
		return ErrTooMany
	}
	if err != nil {
		return fmt.Errorf("calendar: put: %w", err)
	}
	s.log.DebugContext(ctx, "calendar: event stored", "source", in.Source, "audience", audienceOf(in.To))
	return nil
}

// audienceOf is the column audience for to.
func audienceOf(to Recipient) string {
	switch {
	case to.AccountID != "":
		return "account"
	case to.Role != "":
		return "role"
	}
	return "all"
}

// write stores the checked in within tx, or replaces the event of its
// source with the same key, keeping the ID. It returns ErrTooMany if a new
// event would exceed MaxPerSource.
func (s *Service) write(ctx context.Context, tx *sql.Tx, in Input) error {
	title, err := json.Marshal(in.Title)
	if err != nil {
		return fmt.Errorf("calendar: encode title: %w", err)
	}
	var text sql.NullString
	if in.Text != nil {
		b, err := json.Marshal(in.Text)
		if err != nil {
			return fmt.Errorf("calendar: encode text: %w", err)
		}
		text = sql.NullString{String: string(b), Valid: true}
	}
	var startsAt, endsAt, startDate, endDate, accountID, roleID sql.NullString
	allDay := 0
	if in.AllDay {
		allDay = 1
		startDate, endDate = nullString(in.StartDate), nullString(in.EndDate)
	} else {
		startsAt, endsAt = nullString(formatTime(in.Start)), nullString(formatTime(in.End))
	}
	audience := audienceOf(in.To)
	switch audience {
	case "account":
		accountID = nullString(in.To.AccountID)
	case "role":
		roleID = nullString(in.To.Role)
	}
	if err := checkRoom(ctx, tx, in.Source, in.Key); err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO calendar_events (id, source, key, title, text, location, url, all_day,
			starts_at, ends_at, start_date, end_date, audience, account_id, role_id, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (source, key) DO UPDATE SET title = excluded.title, text = excluded.text, location = excluded.location,
			url = excluded.url, all_day = excluded.all_day, starts_at = excluded.starts_at, ends_at = excluded.ends_at,
			start_date = excluded.start_date, end_date = excluded.end_date, audience = excluded.audience,
			account_id = excluded.account_id, role_id = excluded.role_id, updated_at = excluded.updated_at`,
		newID(), in.Source, in.Key, string(title), text, in.Location, in.URL, allDay,
		startsAt, endsAt, startDate, endDate, audience, accountID, roleID, formatTime(s.now()))
	return err
}

// checkRoom returns ErrTooMany if source has no event with key yet and
// keeps MaxPerSource events already; replacing an event is always allowed.
func checkRoom(ctx context.Context, tx *sql.Tx, source, key string) error {
	var exists bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM calendar_events WHERE source = ? AND key = ?)`, source, key).Scan(&exists); err != nil {
		return err
	}
	if exists {
		return nil
	}
	var n int
	if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM calendar_events WHERE source = ?`, source).Scan(&n); err != nil {
		return err
	}
	if n >= MaxPerSource {
		return ErrTooMany
	}
	return nil
}

// Withdraw removes the event of source with key for a PUT whose subject
// names nobody. It checks the limit like Put, so the answer depends only
// on source, key and count, never on the recipient: ErrTooMany if key is
// new and source keeps MaxPerSource events, else the event (if any) is
// gone.
func (s *Service) Withdraw(ctx context.Context, source, key string) error {
	var n int64
	err := s.st.Tx(ctx, func(tx *sql.Tx) error {
		if err := checkRoom(ctx, tx, source, key); err != nil {
			return err
		}
		res, err := tx.ExecContext(ctx, `DELETE FROM calendar_events WHERE source = ? AND key = ?`, source, key)
		if err != nil {
			return err
		}
		n, _ = res.RowsAffected()
		return nil
	})
	if errors.Is(err, ErrTooMany) {
		s.log.WarnContext(ctx, "calendar: event refused", "source", source, "reason", "too_many")
		return ErrTooMany
	}
	if err != nil {
		return fmt.Errorf("calendar: withdraw: %w", err)
	}
	s.log.DebugContext(ctx, "calendar: event deleted", "source", source, "count", n)
	return nil
}

// Delete removes the event of source with key; an unknown key changes
// nothing.
func (s *Service) Delete(ctx context.Context, source, key string) error {
	res, err := s.db.ExecContext(ctx, `DELETE FROM calendar_events WHERE source = ? AND key = ?`, source, key)
	if err != nil {
		return fmt.Errorf("calendar: delete: %w", err)
	}
	n, _ := res.RowsAffected()
	s.log.DebugContext(ctx, "calendar: event deleted", "source", source, "count", n)
	return nil
}

// Source is a module whose events an account may see, or CoreSource, with
// the name of its filter.
type Source struct {
	ID   string
	Name map[string]string
}

// visibleSources returns CoreSource unless accountID is a guest, then the
// registered modules with core.calendar.write that accountID may see
// (sdk/topbar.md), ordered by ID.
func (s *Service) visibleSources(ctx context.Context, accountID string) ([]Source, error) {
	clients, err := s.clients(ctx)
	if err != nil {
		return nil, fmt.Errorf("calendar: modules: %w", err)
	}
	guest, err := s.rights.Guest(ctx, accountID)
	if err != nil {
		return nil, fmt.Errorf("calendar: rights: %w", err)
	}
	out := []Source{}
	for _, c := range clients {
		m := c.Manifest
		if m == nil || !slices.Contains(m.Permissions, manifest.CalendarWrite) {
			continue
		}
		ok, err := s.visible(ctx, accountID, m)
		if err != nil {
			return nil, err
		}
		if !ok {
			continue
		}
		name := m.Name
		if m.Provides.Calendar != nil {
			name = m.Provides.Calendar.Name
		}
		out = append(out, Source{ID: m.ID, Name: name})
	}
	slices.SortFunc(out, func(a, b Source) int { return strings.Compare(a.ID, b.ID) })
	if !guest {
		out = slices.Insert(out, 0, Source{ID: CoreSource, Name: coreName})
	}
	return out, nil
}

// visible reports whether accountID may see module m
// (access.ModuleVisible).
func (s *Service) visible(ctx context.Context, accountID string, m *manifest.Manifest) (bool, error) {
	// No GuestRights on purpose: guests have no desk, calendar or bell
	// (docs/konzept-gastkonten.md, section 5), so a guest sees no module
	// here.
	ok, err := access.ModuleVisible(ctx, s.rights, accountID, access.Module{ID: m.ID, Rights: m.Provides.Rights})
	if err != nil {
		return false, fmt.Errorf("calendar: rights: %w", err)
	}
	return ok, nil
}

// window is a span of time to list: [From, To) for timed events and the
// days [FromDate, ToDate) for all-day events. Loc orders all-day events
// among timed ones.
type window struct {
	From, To         time.Time
	FromDate, ToDate string
	Loc              *time.Location
}

// dayWindow returns the days [from, to) in loc.
func dayWindow(from, to time.Time, loc *time.Location) window {
	f := time.Date(from.Year(), from.Month(), from.Day(), 0, 0, 0, 0, loc)
	t := time.Date(to.Year(), to.Month(), to.Day(), 0, 0, 0, 0, loc)
	return window{From: f, To: t, FromDate: f.Format(dateLayout), ToDate: t.Format(dateLayout), Loc: loc}
}

const selectEvent = `SELECT e.id, e.source, e.title, e.text, e.location, e.url, e.all_day,
	coalesce(e.starts_at, ''), coalesce(e.ends_at, ''), coalesce(e.start_date, ''), coalesce(e.end_date, ''), e.updated_at,
	e.audience, coalesce(e.account_id, ''), coalesce(e.role_id, '')
	FROM calendar_events e`

// visibleWhere limits a query to what an active account may see: sources
// (JSON array) it may see, and itself, a role it holds or all as audience.
const visibleWhere = ` e.source IN (SELECT value FROM json_each(?))
	AND EXISTS (SELECT 1 FROM accounts a WHERE a.id = ? AND a.disabled_at IS NULL)
	AND (e.audience = 'all'
		OR (e.audience = 'account' AND e.account_id = ?)
		OR (e.audience = 'role' AND e.role_id IN (SELECT r.role_id FROM role_assignments r WHERE r.principal_id = ?)))`

// list returns the events accountID may see in w, from the sources it may
// see (only source if not ""), ordered by start, at most limit, and
// whether more were left out.
func (s *Service) list(ctx context.Context, accountID string, sources []Source, source string, w window, limit int) ([]Event, bool, error) {
	ids := []string{}
	for _, src := range sources {
		if source == "" || src.ID == source {
			ids = append(ids, src.ID)
		}
	}
	if len(ids) == 0 {
		return []Event{}, false, nil
	}
	idsJSON, err := json.Marshal(ids)
	if err != nil {
		return nil, false, fmt.Errorf("calendar: list: %w", err)
	}
	args := []any{string(idsJSON), accountID, accountID, accountID}
	timed, err := s.query(ctx, selectEvent+` WHERE e.all_day = 0 AND e.starts_at < ? AND e.ends_at > ? AND`+visibleWhere+
		` ORDER BY e.starts_at, e.id LIMIT ?`, append([]any{formatTime(w.To), formatTime(w.From)}, append(args, limit+1)...)...)
	if err != nil {
		return nil, false, err
	}
	allDay, err := s.query(ctx, selectEvent+` WHERE e.all_day = 1 AND e.start_date < ? AND e.end_date > ? AND`+visibleWhere+
		` ORDER BY e.start_date, e.id LIMIT ?`, append([]any{w.ToDate, w.FromDate}, append(args, limit+1)...)...)
	if err != nil {
		return nil, false, err
	}
	out := append(timed, allDay...)
	slices.SortStableFunc(out, func(a, b Event) int { return compareEvents(a, b, w.Loc) })
	more := len(out) > limit
	if more {
		out = out[:limit]
	}
	return out, more, nil
}

// compareEvents orders by start, an all-day event before a timed one at
// the same moment, then by ID; loc gives the midnight of all-day events.
func compareEvents(a, b Event, loc *time.Location) int {
	if c := a.startIn(loc).Compare(b.startIn(loc)); c != 0 {
		return c
	}
	if a.AllDay != b.AllDay {
		if a.AllDay {
			return -1
		}
		return 1
	}
	return strings.Compare(a.ID, b.ID)
}

// startIn is the start of e; for an all-day event midnight of its first
// day in loc.
func (e Event) startIn(loc *time.Location) time.Time {
	if !e.AllDay {
		return e.Start
	}
	d, err := time.ParseInLocation(dateLayout, e.StartDate, loc)
	if err != nil {
		return time.Time{}
	}
	return d
}

func (s *Service) query(ctx context.Context, q string, args ...any) ([]Event, error) {
	rows, err := s.db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, fmt.Errorf("calendar: list: %w", err)
	}
	defer rows.Close()
	out := []Event{}
	for rows.Next() {
		var e Event
		var title, startsAt, endsAt, updated, audience string
		var text sql.NullString
		var allDay int
		if err := rows.Scan(&e.ID, &e.Source, &title, &text, &e.Location, &e.URL, &allDay, &startsAt, &endsAt, &e.StartDate, &e.EndDate, &updated,
			&audience, &e.To.AccountID, &e.To.Role); err != nil {
			return nil, fmt.Errorf("calendar: list: %w", err)
		}
		e.AllDay = allDay == 1
		e.To.All = audience == "all"
		if err := json.Unmarshal([]byte(title), &e.Title); err != nil {
			return nil, fmt.Errorf("calendar: event %s: title: %w", e.ID, err)
		}
		if text.Valid {
			if err := json.Unmarshal([]byte(text.String), &e.Text); err != nil {
				return nil, fmt.Errorf("calendar: event %s: text: %w", e.ID, err)
			}
		}
		var err error
		if !e.AllDay {
			if e.Start, err = parseTime(startsAt); err == nil {
				e.End, err = parseTime(endsAt)
			}
			if err != nil {
				return nil, fmt.Errorf("calendar: event %s: time: %w", e.ID, err)
			}
		}
		if e.UpdatedAt, err = parseTime(updated); err != nil {
			return nil, fmt.Errorf("calendar: event %s: updated_at: %w", e.ID, err)
		}
		out = append(out, e)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("calendar: list: %w", err)
	}
	return out, nil
}

// Location returns the IANA zone tz, or Europe/Berlin if it is missing or
// unknown.
func (s *Service) Location(tz string) *time.Location {
	if len(tz) > 64 || !tzPattern.MatchString(tz) || tz == "Local" {
		return s.berlin
	}
	loc, err := time.LoadLocation(tz)
	if err != nil {
		return s.berlin
	}
	return loc
}

// tzPattern keeps file paths and other odd values away from
// time.LoadLocation (as the desk).
var tzPattern = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_+-]*(/[A-Za-z0-9_+-]+){0,2}$`)

// Purge deletes events that ended more than Retention ago and events of
// modules that are no longer registered; CoreSource has no OIDC client and
// keeps its events until their end is Retention ago. It returns how many
// went.
func (s *Service) Purge(ctx context.Context) (int, error) {
	clients, err := s.clients(ctx)
	if err != nil {
		return 0, fmt.Errorf("calendar: purge: modules: %w", err)
	}
	ids := make([]string, 0, len(clients))
	for _, c := range clients {
		ids = append(ids, c.ID)
	}
	idsJSON, err := json.Marshal(ids)
	if err != nil {
		return 0, fmt.Errorf("calendar: purge: %w", err)
	}
	cutoff := s.now().Add(-Retention)
	res, err := s.db.ExecContext(ctx, `DELETE FROM calendar_events WHERE (all_day = 0 AND ends_at < ?) OR (all_day = 1 AND end_date < ?)
		OR (source <> ? AND source NOT IN (SELECT value FROM json_each(?)))`, formatTime(cutoff), cutoff.UTC().Format(dateLayout), CoreSource, string(idsJSON))
	if err != nil {
		return 0, fmt.Errorf("calendar: purge: %w", err)
	}
	n, _ := res.RowsAffected()
	if n > 0 {
		s.log.InfoContext(ctx, "calendar: events purged", "count", n)
	}
	return int(n), nil
}

func nullString(v string) sql.NullString { return sql.NullString{String: v, Valid: true} }

// newID returns a random UUIDv4.
func newID() string {
	var b [16]byte
	_, _ = rand.Read(b[:]) // never fails; crashes the program if the OS has no randomness
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	h := hex.EncodeToString(b[:])
	return h[0:8] + "-" + h[8:12] + "-" + h[12:16] + "-" + h[16:20] + "-" + h[20:]
}

func formatTime(t time.Time) string { return t.UTC().Format(time.RFC3339) }

func parseTime(s string) (time.Time, error) { return time.Parse(time.RFC3339, s) }
