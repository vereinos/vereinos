package inbox

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/vereinos/vereinos/core/internal/audit"
	"github.com/vereinos/vereinos/core/internal/desk"
	"github.com/vereinos/vereinos/core/internal/manifest"
)

// Input is a document to deliver.
type Input struct {
	// Source is the module ID or "core.<name>".
	Source string
	// Kind matches manifest.KindPattern, e.g. "invitation".
	Kind string
	// Title by language, at most MaxTitleLen characters each.
	Title map[string]string
	// Filename is the proposed file name, at most MaxFilenameLen characters.
	Filename string
	// Key makes delivering idempotent (1–MaxKeyLen printable ASCII
	// characters, no personal data); it counts until retain_until.
	Key string
	// RetainYears is MinRetainYears–MaxRetainYears; 0 means the default.
	RetainYears int
	// PrintAfterDays is 0–MaxPrintAfterDays; nil means the default.
	PrintAfterDays *int
	// AllActive delivers to every active member; else to Members, those of
	// them that are active. Neither: the document reaches nobody.
	AllActive bool
	Members   []string
	// Actor, if set, is the person of the board who delivers; the audit
	// log gets ActionBoardDelivered in the same transaction.
	Actor *audit.Actor
}

var sourcePattern = regexp.MustCompile(`^(core\.[a-z][a-z0-9-]{0,31}|[a-z][a-z0-9-]{1,31})$`)

// check validates in and fills in the defaults; it returns the invalid
// fields.
func check(in *Input) map[string]string {
	fields := map[string]string{}
	if !sourcePattern.MatchString(in.Source) {
		fields["source"] = "invalid"
	}
	switch {
	case in.Kind == "":
		fields["kind"] = "required"
	case !manifest.KindPattern.MatchString(in.Kind):
		fields["kind"] = "invalid"
	}
	switch {
	case len(in.Title) == 0:
		fields["title"] = "required"
	case !desk.ValidText(desk.Text{ByLang: in.Title}, MaxTitleLen):
		fields["title"] = "invalid"
	}
	switch {
	case in.Filename == "":
		fields["filename"] = "required"
	case !validFilename(in.Filename):
		fields["filename"] = "invalid"
	}
	switch {
	case in.Key == "":
		fields["key"] = "required"
	case !validKey(in.Key):
		fields["key"] = "invalid"
	}
	if in.RetainYears == 0 {
		in.RetainYears = DefaultRetainYears
	}
	if in.RetainYears < MinRetainYears || in.RetainYears > MaxRetainYears {
		fields["retain_years"] = "invalid"
	}
	if in.PrintAfterDays == nil {
		d := DefaultPrintAfterDays
		in.PrintAfterDays = &d
	}
	if *in.PrintAfterDays < 0 || *in.PrintAfterDays > MaxPrintAfterDays {
		fields["print_after_days"] = "invalid"
	}
	return fields
}

func validKey(k string) bool {
	if len(k) > MaxKeyLen {
		return false
	}
	for i := 0; i < len(k); i++ {
		if k[i] < 0x20 || k[i] > 0x7e {
			return false
		}
	}
	return true
}

// validFilename: valid UTF-8 without control characters or path
// separators, at most MaxFilenameLen characters.
func validFilename(name string) bool {
	if !utf8.ValidString(name) || utf8.RuneCountInString(name) > MaxFilenameLen || strings.TrimSpace(name) == "" {
		return false
	}
	for _, r := range name {
		if unicode.IsControl(r) || r == '/' || r == '\\' || unicode.Is(unicode.Cf, r) {
			return false
		}
	}
	return true
}

// recipient is a member as delivering sees it.
type recipient struct {
	memberID string
	account  bool // an account that is not locked
	consent  bool
}

func (r recipient) way() (string, string) {
	switch {
	case !r.account:
		return WayPrint, ReasonNoAccount
	case !r.consent:
		return WayPrint, ReasonNoConsent
	}
	return WayDigital, ""
}

// Deliver stores the PDF read from file and delivers it to the members of
// in, in one transaction: the document, a delivery and its events per
// member and, for digital deliveries, the outbox row of the hint. It
// returns the ID of the document. The same source and key with the same
// file return the first ID and store nothing; with another file
// ErrKeyConflict. ErrTooLarge, ErrNotPDF, ErrQuota and *ValidationError
// leave no file behind.
func (s *Service) Deliver(ctx context.Context, in Input, file io.Reader) (string, error) {
	if fields := check(&in); len(fields) > 0 {
		return "", &ValidationError{Fields: fields}
	}
	u, err := s.receive(file)
	if err != nil {
		return "", err
	}
	defer s.discard(u)
	// Checked before the file moves, so a refused upload leaves nothing;
	// the transaction checks again.
	if id, err := s.keyHit(ctx, s.db, in.Source, in.Key, u.sha); id != "" || err != nil {
		return id, err
	}
	if err := s.checkQuota(ctx, s.db, u); err != nil {
		return "", err
	}
	// The purge removes files without document; it waits until the
	// document naming this file is committed (or has failed).
	s.files.RLock()
	defer s.files.RUnlock()
	if err := s.commit(&u); err != nil {
		return "", err
	}
	if s.afterCommit != nil {
		s.afterCommit()
	}
	id, digital, err := s.store(ctx, in, u)
	if err != nil {
		// A moved file without document goes with the purge (fileGrace).
		return "", err
	}
	if digital > 0 {
		s.Wake()
	}
	return id, nil
}

type queryer interface {
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

// rowsQueryer is a *sql.DB or a *sql.Tx.
type rowsQueryer interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
}

// keyHit returns the document of source and key if it has hash sha,
// ErrKeyConflict if it has another, or "" if the key is unused.
func (s *Service) keyHit(ctx context.Context, q queryer, source, key, sha string) (string, error) {
	var id, stored string
	err := q.QueryRowContext(ctx, `SELECT document_id, sha256 FROM inbox_keys WHERE source = ? AND key = ?`, source, key).Scan(&id, &stored)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return "", nil
	case err != nil:
		return "", fmt.Errorf("inbox: key: %w", err)
	case stored != sha:
		return "", ErrKeyConflict
	}
	return id, nil
}

// checkQuota returns ErrQuota if u is new content and all PDFs together
// would exceed the quota.
func (s *Service) checkQuota(ctx context.Context, q queryer, u upload) error {
	var known int
	var used int64
	if err := q.QueryRowContext(ctx, `SELECT
		(SELECT count(*) FROM inbox_documents WHERE sha256 = ?),
		coalesce((SELECT sum(size) FROM (SELECT DISTINCT sha256, size FROM inbox_documents)), 0)`, u.sha).Scan(&known, &used); err != nil {
		return fmt.Errorf("inbox: quota: %w", err)
	}
	if known == 0 && used+u.size > s.quota {
		return ErrQuota
	}
	return nil
}

// store writes document, deliveries, events and outbox in one
// transaction and returns the document ID and the number of digital
// deliveries.
func (s *Service) store(ctx context.Context, in Input, u upload) (string, int, error) {
	now := s.now()
	ts := formatTime(now)
	title, err := json.Marshal(in.Title)
	if err != nil {
		return "", 0, fmt.Errorf("inbox: encode title: %w", err)
	}
	d := docRow{id: newID(), sha256: u.sha, size: u.size, source: in.Source, kind: in.Kind, title: string(title),
		filename: in.Filename, printAfterDays: *in.PrintAfterDays, createdAt: ts, retainUntil: retainUntil(now, in.RetainYears)}
	mac := docMAC(hmac.New(sha256.New, s.key), d)
	id, digital, printed := d.id, 0, 0
	err = s.st.Tx(ctx, func(tx *sql.Tx) error {
		hit, err := s.keyHit(ctx, tx, in.Source, in.Key, u.sha)
		if err != nil {
			return err
		}
		if hit != "" {
			id = hit
			return nil
		}
		if err := s.checkQuota(ctx, tx, u); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO inbox_documents (id, sha256, size, source, kind, title, filename,
			print_after_days, created_at, retain_until, mac) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			d.id, d.sha256, d.size, d.source, d.kind, d.title, d.filename, d.printAfterDays, d.createdAt, d.retainUntil, mac); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO inbox_keys (source, key, document_id, sha256, retain_until) VALUES (?, ?, ?, ?, ?)`,
			in.Source, in.Key, d.id, d.sha256, d.retainUntil); err != nil {
			return err
		}
		recipients, err := s.recipients(ctx, tx, in)
		if err != nil {
			return err
		}
		for _, r := range recipients {
			way, reason := r.way()
			if err := s.deliverTo(ctx, tx, d, r.memberID, way, reason, ts); err != nil {
				return err
			}
			if way == WayDigital {
				digital++
			} else {
				printed++
			}
		}
		if in.Actor == nil {
			return nil
		}
		_, err = s.audit.AppendTx(ctx, tx, audit.Entry{Actor: *in.Actor, Action: ActionBoardDelivered,
			Target:  audit.Target{Type: TargetDocument, ID: d.id},
			Details: map[string]string{"digital": strconv.Itoa(digital), "print": strconv.Itoa(printed)}})
		return err
	})
	if err != nil {
		if errors.Is(err, ErrQuota) || errors.Is(err, ErrKeyConflict) {
			return "", 0, err
		}
		return "", 0, fmt.Errorf("inbox: deliver: %w", err)
	}
	if id == d.id {
		s.log.InfoContext(ctx, "inbox: document delivered", "source", in.Source, "kind", in.Kind, "digital", digital, "print", printed)
	} else {
		s.log.DebugContext(ctx, "inbox: key used already", "source", in.Source, "kind", in.Kind)
	}
	return id, digital, nil
}

// recipients returns the active members of in with whether they have an
// account that is not locked and a consent. Deliver reads them in its
// transaction, Preview outside of one.
func (s *Service) recipients(ctx context.Context, q rowsQueryer, in Input) ([]recipient, error) {
	const query = `SELECT m.id,
		EXISTS (SELECT 1 FROM accounts a WHERE a.member_id = m.id AND a.disabled_at IS NULL),
		EXISTS (SELECT 1 FROM inbox_consents c WHERE c.member_id = m.id)
		FROM members m WHERE (m.left_on IS NULL OR m.left_on > ?)`
	var out []recipient
	scan := func(rows *sql.Rows) error {
		defer rows.Close()
		for rows.Next() {
			var r recipient
			if err := rows.Scan(&r.memberID, &r.account, &r.consent); err != nil {
				return err
			}
			out = append(out, r)
		}
		return rows.Err()
	}
	today := s.today()
	if in.AllActive {
		rows, err := q.QueryContext(ctx, query+` ORDER BY m.id`, today)
		if err != nil {
			return nil, err
		}
		return out, scan(rows)
	}
	seen := map[string]bool{}
	for _, m := range in.Members {
		if seen[m] {
			continue
		}
		seen[m] = true
		rows, err := q.QueryContext(ctx, query+` AND m.id = ?`, today, m)
		if err != nil {
			return nil, err
		}
		if err := scan(rows); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// deliverTo writes one delivery with its events: delivered, and for print
// print_listed at once; a digital one gets its outbox row.
func (s *Service) deliverTo(ctx context.Context, tx *sql.Tx, d docRow, memberID, way, reason, ts string) error {
	id := newID()
	var listed sql.NullString
	if way == WayPrint {
		listed = sql.NullString{String: ts, Valid: true}
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO inbox_deliveries (id, document_id, member_id, way, reason, delivered_at, print_listed_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)`, id, d.id, memberID, way, reason, ts, listed); err != nil {
		return err
	}
	details := map[string]string{"way": way}
	if reason != "" {
		details["reason"] = reason
	}
	ev := newEvent{at: ts, event: EventDelivered, documentID: d.id, deliveryID: id, memberID: memberID, details: details,
		retain: d.retainUntil, docSHA: d.sha256}
	if err := s.appendEvent(ctx, tx, ev); err != nil {
		return err
	}
	if way == WayPrint {
		ev.event, ev.details = EventPrintListed, map[string]string{"reason": reason}
		return s.appendEvent(ctx, tx, ev)
	}
	_, err := tx.ExecContext(ctx, `INSERT INTO inbox_outbox (delivery_id, attempts, next_at) VALUES (?, 0, ?)`, id, ts)
	return err
}
