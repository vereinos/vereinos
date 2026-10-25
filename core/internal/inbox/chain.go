package inbox

import (
	"context"
	"crypto/hkdf"
	"crypto/hmac"
	"crypto/sha256"
	"database/sql"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"hash"
	"io"
	"os"
	"slices"
	"strconv"
	"strings"
)

// KeySize is the length of the core key (core.key) New and Verify take.
const KeySize = 32

const (
	chainKeyInfo = "vereinos inbox v1"
	macLen       = 2 * sha256.Size
	// neverPurged is the retain_until of purge events: they stay, so the
	// gaps they explain can always be checked. They hold counts only.
	neverPurged = "9999-12-31"
)

// genesis is the predecessor MAC of the first event.
var genesis = strings.Repeat("0", macLen)

// Event types of the chain.
const (
	EventDelivered        = "delivered"
	EventHintSent         = "hint_sent"
	EventOpened           = "opened"
	EventPrintListed      = "print_listed"
	EventPostalSent       = "postal_sent"
	EventConsentGiven     = "consent_given"
	EventConsentWithdrawn = "consent_withdrawn"
	EventPurge            = "purge"
)

// Reasons for a broken chain in Break.Reason.
const (
	// ReasonMACMismatch: the event's MAC does not match its content, its
	// predecessor or the hash of its document.
	ReasonMACMismatch = "mac_mismatch"
	// ReasonPrevMismatch: the event does not continue the event before it
	// (an event was inserted or replaced).
	ReasonPrevMismatch = "prev_mismatch"
	// ReasonGap: events are missing that no purge deleted.
	ReasonGap = "missing_events"
	// ReasonDocumentMAC: a document row was changed.
	ReasonDocumentMAC = "document_changed"
	// ReasonDocumentMissing: an event or delivery names a document that is
	// not there.
	ReasonDocumentMissing = "document_missing"
	// ReasonFileMissing and ReasonFileMismatch: the PDF of a document is
	// gone or its content differs from the stored hash.
	ReasonFileMissing  = "file_missing"
	ReasonFileMismatch = "file_changed"
	// ReasonDelivery: a delivery row does not match its events (member,
	// way or a time changed, or an event or the row is missing).
	ReasonDelivery = "delivery_mismatch"
)

// Report is the result of Verify: how much it checked and, if the chain
// is broken, the first break it found.
type Report struct {
	Events     int64
	Documents  int64
	Files      int64
	Deliveries int64
	Break      *Break
}

// Break is where and why the proof is broken. Where is "event <seq>",
// "document <id>", "file <sha256>" or "delivery <id>": numbers and
// pseudonymous IDs, never content.
type Break struct {
	Where  string
	Reason string
}

// chainKey derives the MAC key from the core key, as audit does with its
// own info string.
func chainKey(coreKey []byte) ([]byte, error) {
	if len(coreKey) != KeySize {
		return nil, fmt.Errorf("inbox: key must be %d bytes", KeySize)
	}
	k, err := hkdf.Key(sha256.New, coreKey, nil, chainKeyInfo, 32)
	if err != nil {
		return nil, fmt.Errorf("inbox: derive key: %w", err)
	}
	return k, nil
}

// macOf returns hex(HMAC-SHA256) over the fields, each prefixed with its
// length as 8 bytes big endian, so no two different inputs collide.
func macOf(mac hash.Hash, fields ...string) string {
	mac.Reset()
	var n [8]byte
	for _, f := range fields {
		binary.BigEndian.PutUint64(n[:], uint64(len(f)))
		mac.Write(n[:])
		mac.Write([]byte(f))
	}
	return hex.EncodeToString(mac.Sum(nil))
}

// docRow is a document as stored, in the columns its MAC covers.
type docRow struct {
	id, sha256, source, kind, title, filename, createdAt, retainUntil string
	size                                                              int64
	printAfterDays                                                    int
}

func docMAC(mac hash.Hash, d docRow) string {
	return macOf(mac, "document", d.id, d.sha256, strconv.FormatInt(d.size, 10), d.source, d.kind, d.title, d.filename,
		strconv.Itoa(d.printAfterDays), d.createdAt, d.retainUntil)
}

// eventRow is an event as stored.
type eventRow struct {
	seq                                                                     int64
	prev, at, event, documentID, deliveryID, memberID, details, retain, mac string
}

// eventMAC covers the event, its predecessor and docSHA, the hash of its
// document ("" for events without one).
func eventMAC(mac hash.Hash, e eventRow, docSHA string) string {
	return macOf(mac, "event", e.prev, strconv.FormatInt(e.seq, 10), e.at, e.event, e.documentID, e.deliveryID,
		e.memberID, e.details, e.retain, docSHA)
}

// newEvent is what appendEvent stores.
type newEvent struct {
	// at is the time (formatTime); "" means now. Delivery events pass the
	// time they also write into the delivery row.
	at         string
	event      string
	documentID string
	deliveryID string
	memberID   string
	details    map[string]string
	retain     string
	docSHA     string
}

// appendEvent stores e as the next link of the chain. tx must be a write
// transaction (BEGIN IMMEDIATE), so nobody appends in between.
func (s *Service) appendEvent(ctx context.Context, tx *sql.Tx, e newEvent) error {
	details := "{}"
	if len(e.details) > 0 {
		b, err := json.Marshal(e.details)
		if err != nil {
			return fmt.Errorf("inbox: event details: %w", err)
		}
		details = string(b)
	}
	var seq int64
	var prev string
	if err := tx.QueryRowContext(ctx, `SELECT 1 + max(
		coalesce((SELECT seq FROM sqlite_sequence WHERE name = 'inbox_events'), 0),
		coalesce((SELECT max(seq) FROM inbox_events), 0)),
		coalesce((SELECT mac FROM inbox_events ORDER BY seq DESC LIMIT 1), '')`).Scan(&seq, &prev); err != nil {
		return fmt.Errorf("inbox: append event: %w", err)
	}
	if prev == "" {
		prev = genesis
	}
	at := e.at
	if at == "" {
		at = formatTime(s.now())
	}
	r := eventRow{seq: seq, prev: prev, at: at, event: e.event, documentID: e.documentID,
		deliveryID: e.deliveryID, memberID: e.memberID, details: details, retain: e.retain}
	r.mac = eventMAC(hmac.New(sha256.New, s.key), r, e.docSHA)
	if _, err := tx.ExecContext(ctx, `INSERT INTO inbox_events
		(seq, prev, at, event, document_id, delivery_id, member_id, details, retain_until, mac)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		r.seq, r.prev, r.at, r.event, r.documentID, r.deliveryID, r.memberID, r.details, r.retain, r.mac); err != nil {
		return fmt.Errorf("inbox: append event: %w", err)
	}
	return nil
}

// interval is a range of event numbers a purge deleted, both ends included.
type interval struct{ lo, hi int64 }

// formatRanges writes sorted, distinct numbers as "1-5,8".
func formatRanges(seqs []int64) string {
	var b strings.Builder
	for i := 0; i < len(seqs); {
		j := i
		for j+1 < len(seqs) && seqs[j+1] == seqs[j]+1 {
			j++
		}
		if b.Len() > 0 {
			b.WriteByte(',')
		}
		b.WriteString(strconv.FormatInt(seqs[i], 10))
		if j > i {
			b.WriteByte('-')
			b.WriteString(strconv.FormatInt(seqs[j], 10))
		}
		i = j + 1
	}
	return b.String()
}

// parseRanges reads formatRanges; ranges at or above below are refused (a
// purge deletes only events before its own).
func parseRanges(s string, below int64) ([]interval, bool) {
	if s == "" {
		return nil, true
	}
	var out []interval
	for _, part := range strings.Split(s, ",") {
		a, b, isRange := strings.Cut(part, "-")
		lo, err := strconv.ParseInt(a, 10, 64)
		if err != nil || lo < 1 {
			return nil, false
		}
		hi := lo
		if isRange {
			if hi, err = strconv.ParseInt(b, 10, 64); err != nil || hi < lo {
				return nil, false
			}
		}
		if hi >= below {
			return nil, false
		}
		out = append(out, interval{lo, hi})
	}
	return out, true
}

// covered reports whether [lo, hi] lies within the merged intervals.
func covered(merged []interval, lo, hi int64) bool {
	i, _ := slices.BinarySearchFunc(merged, lo, func(iv interval, t int64) int {
		switch {
		case iv.hi < t:
			return -1
		case iv.lo > t:
			return 1
		}
		return 0
	})
	return i < len(merged) && merged[i].lo <= lo && merged[i].hi >= hi
}

func merge(ivs []interval) []interval {
	slices.SortFunc(ivs, func(a, b interval) int { return int(a.lo - b.lo) })
	var out []interval
	for _, iv := range ivs {
		if n := len(out); n > 0 && iv.lo <= out[n-1].hi+1 {
			out[n-1].hi = max(out[n-1].hi, iv.hi)
			continue
		}
		out = append(out, iv)
	}
	return out
}

// Verify checks the proof of the inbox in db with the core key: the MAC of
// every document row, the PDF of every document under dir, the chain of
// events and that every delivery matches its events. It reads in one read
// transaction, so the core may keep writing. It reports the first break
// it finds; an error means the check could not be done.
//
// Gaps in the chain are fine where a purge event (whose MAC is checked
// as well) says it deleted those events. The newest events can go
// unnoticed, as in the audit log.
func Verify(ctx context.Context, db *sql.DB, coreKey []byte, dir string) (Report, error) {
	key, err := chainKey(coreKey)
	if err != nil {
		return Report{}, err
	}
	tx, err := db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return Report{}, fmt.Errorf("inbox: verify: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	v := &verifier{tx: tx, mac: hmac.New(sha256.New, key), dir: dir, docs: map[string]string{}}
	for _, step := range []func(context.Context) error{v.documents, v.events, v.deliveries} {
		if err := step(ctx); err != nil {
			return Report{}, fmt.Errorf("inbox: verify: %w", err)
		}
		if v.rep.Break != nil {
			break
		}
	}
	return v.rep, nil
}

type verifier struct {
	tx  *sql.Tx
	mac hash.Hash
	dir string
	// docs maps document IDs to their SHA-256, after their MAC was checked.
	docs map[string]string
	rep  Report
}

func (v *verifier) fail(where, reason string) { v.rep.Break = &Break{Where: where, Reason: reason} }

func (v *verifier) documents(ctx context.Context) error {
	rows, err := v.tx.QueryContext(ctx, `SELECT id, sha256, size, source, kind, title, filename, print_after_days,
		created_at, retain_until, mac FROM inbox_documents ORDER BY id`)
	if err != nil {
		return err
	}
	defer rows.Close()
	files := map[string]bool{}
	for rows.Next() {
		var d docRow
		var mac string
		if err := rows.Scan(&d.id, &d.sha256, &d.size, &d.source, &d.kind, &d.title, &d.filename, &d.printAfterDays,
			&d.createdAt, &d.retainUntil, &mac); err != nil {
			return err
		}
		if !hmac.Equal([]byte(docMAC(v.mac, d)), []byte(mac)) {
			v.fail("document "+d.id, ReasonDocumentMAC)
			return nil
		}
		v.docs[d.id] = d.sha256
		v.rep.Documents++
		if files[d.sha256] {
			continue
		}
		files[d.sha256] = true
		ok, err := checkFile(filePath(v.dir, d.sha256), d.sha256, d.size)
		if errors.Is(err, os.ErrNotExist) {
			v.fail("file "+d.sha256, ReasonFileMissing)
			return nil
		}
		if err != nil {
			return err
		}
		if !ok {
			v.fail("file "+d.sha256, ReasonFileMismatch)
			return nil
		}
		v.rep.Files++
	}
	return rows.Err()
}

// checkFile reports whether the file at path has the hash and size.
func checkFile(path, sha string, size int64) (bool, error) {
	f, err := os.Open(path)
	if err != nil {
		return false, err
	}
	defer f.Close()
	h := sha256.New()
	n, err := io.Copy(h, f)
	if err != nil {
		return false, err
	}
	return n == size && hex.EncodeToString(h.Sum(nil)) == sha, nil
}

// purged returns the merged ranges the purge events declare. A purge
// event with unreadable details declares nothing; its MAC decides.
func (v *verifier) purged(ctx context.Context) ([]interval, error) {
	rows, err := v.tx.QueryContext(ctx, `SELECT seq, details FROM inbox_events WHERE event = ?`, EventPurge)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var all []interval
	for rows.Next() {
		var seq int64
		var details string
		if err := rows.Scan(&seq, &details); err != nil {
			return nil, err
		}
		var d map[string]string
		if json.Unmarshal([]byte(details), &d) != nil {
			continue
		}
		if ivs, ok := parseRanges(d[purgeDeleted], seq); ok {
			all = append(all, ivs...)
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return merge(all), nil
}

func (v *verifier) events(ctx context.Context) error {
	gaps, err := v.purged(ctx)
	if err != nil {
		return err
	}
	rows, err := v.tx.QueryContext(ctx, `SELECT seq, prev, at, event, document_id, delivery_id, member_id, details,
		retain_until, mac FROM inbox_events ORDER BY seq`)
	if err != nil {
		return err
	}
	defer rows.Close()
	next, last := int64(1), genesis
	for rows.Next() {
		var e eventRow
		if err := rows.Scan(&e.seq, &e.prev, &e.at, &e.event, &e.documentID, &e.deliveryID, &e.memberID, &e.details,
			&e.retain, &e.mac); err != nil {
			return err
		}
		where := "event " + strconv.FormatInt(e.seq, 10)
		switch {
		case e.seq > next && !covered(gaps, next, e.seq-1):
			v.fail(where, ReasonGap)
			return nil
		case e.seq == next && e.prev != last:
			v.fail(where, ReasonPrevMismatch)
			return nil
		}
		sha := ""
		if e.documentID != "" {
			var ok bool
			if sha, ok = v.docs[e.documentID]; !ok {
				v.fail(where, ReasonDocumentMissing)
				return nil
			}
		}
		if !hmac.Equal([]byte(eventMAC(v.mac, e, sha)), []byte(e.mac)) {
			v.fail(where, ReasonMACMismatch)
			return nil
		}
		v.rep.Events++
		next, last = e.seq+1, e.mac
	}
	return rows.Err()
}

// deliveryRow is a delivery as stored.
type deliveryRow struct {
	id, documentID, memberID, way, reason, deliveredAt string
	times                                              map[string]sql.NullString // by event type
}

var timedEvents = []string{EventHintSent, EventOpened, EventPrintListed, EventPostalSent}

// deliveries compares every delivery with its events, walking both
// ordered by delivery ID.
func (v *verifier) deliveries(ctx context.Context) error {
	ds, err := v.tx.QueryContext(ctx, `SELECT id, document_id, member_id, way, reason, delivered_at,
		hint_at, opened_at, print_listed_at, postal_at FROM inbox_deliveries ORDER BY id`)
	if err != nil {
		return err
	}
	defer ds.Close()
	es, err := v.tx.QueryContext(ctx, `SELECT delivery_id, event, at, document_id, member_id, details
		FROM inbox_events WHERE delivery_id <> '' ORDER BY delivery_id, seq`)
	if err != nil {
		return err
	}
	defer es.Close()

	type ev struct{ deliveryID, event, at, documentID, memberID, details string }
	var pending *ev
	nextEvent := func() (*ev, error) {
		if pending != nil {
			e := pending
			pending = nil
			return e, nil
		}
		if !es.Next() {
			return nil, es.Err()
		}
		var e ev
		if err := es.Scan(&e.deliveryID, &e.event, &e.at, &e.documentID, &e.memberID, &e.details); err != nil {
			return nil, err
		}
		return &e, nil
	}
	for ds.Next() {
		d := deliveryRow{times: map[string]sql.NullString{}}
		var hint, opened, listed, postal sql.NullString
		if err := ds.Scan(&d.id, &d.documentID, &d.memberID, &d.way, &d.reason, &d.deliveredAt, &hint, &opened, &listed, &postal); err != nil {
			return err
		}
		d.times[EventHintSent], d.times[EventOpened], d.times[EventPrintListed], d.times[EventPostalSent] = hint, opened, listed, postal
		where := "delivery " + d.id
		if _, ok := v.docs[d.documentID]; !ok {
			v.fail(where, ReasonDocumentMissing)
			return nil
		}
		var mine []*ev
		for {
			e, err := nextEvent()
			if err != nil {
				return err
			}
			if e == nil {
				break
			}
			if e.deliveryID < d.id {
				// Events of a delivery that is gone.
				v.fail("delivery "+e.deliveryID, ReasonDelivery)
				return nil
			}
			if e.deliveryID > d.id {
				pending = e
				break
			}
			mine = append(mine, e)
		}
		seen := map[string]string{}
		delivered := 0
		for _, e := range mine {
			if e.documentID != d.documentID || e.memberID != d.memberID {
				v.fail(where, ReasonDelivery)
				return nil
			}
			if e.event == EventDelivered {
				delivered++
				var det map[string]string
				if json.Unmarshal([]byte(e.details), &det) != nil || det["way"] != d.way || det["reason"] != d.reason || e.at != d.deliveredAt {
					v.fail(where, ReasonDelivery)
					return nil
				}
				continue
			}
			if _, dup := seen[e.event]; dup {
				v.fail(where, ReasonDelivery)
				return nil
			}
			seen[e.event] = e.at
		}
		if delivered != 1 {
			v.fail(where, ReasonDelivery)
			return nil
		}
		for _, t := range timedEvents {
			at, has := seen[t]
			col := d.times[t]
			if has != col.Valid || (has && at != col.String) {
				v.fail(where, ReasonDelivery)
				return nil
			}
		}
		v.rep.Deliveries++
	}
	if err := ds.Err(); err != nil {
		return err
	}
	if e, err := nextEvent(); err != nil {
		return err
	} else if e != nil {
		v.fail("delivery "+e.deliveryID, ReasonDelivery)
	}
	return nil
}
