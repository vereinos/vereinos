package audit

import (
	"context"
	"crypto/hkdf"
	"crypto/hmac"
	"crypto/sha256"
	"database/sql"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"hash"
	"regexp"
	"strconv"
	"strings"
)

// KeySize is the length of the core key that Options.Key and Verify take.
const KeySize = 32

const (
	chainKeyInfo = "vereinos audit v1"
	macLen       = 2 * sha256.Size

	purgeDetailFirstSeq = "first_seq"
	purgeDetailPrev     = "prev"
)

// genesis is the predecessor MAC of the first entry of a chain.
var genesis = strings.Repeat("0", macLen)

var macPattern = regexp.MustCompile(`^[0-9a-f]{64}$`)

// Reasons for a broken chain in Break.Reason.
const (
	// ReasonMACMismatch: the entry's MAC does not match its content and
	// predecessor (changed, inserted, or its predecessor is missing).
	ReasonMACMismatch = "mac_mismatch"
	// ReasonHeadNotAnchored: the oldest entry is neither the start of the
	// chain nor the first entry left by the newest purge; older entries
	// are missing.
	ReasonHeadNotAnchored = "head_not_anchored"
	// ReasonLegacyAfterChain: an entry without MAC follows one with MAC.
	ReasonLegacyAfterChain = "legacy_after_chain"
)

// Report is the result of Verify. Checked counts the entries with MAC,
// FirstSeq and LastSeq are the first and last of them (0 if none), Legacy
// counts the older entries without MAC before them. Break is nil if the
// chain is intact.
type Report struct {
	Checked  int64
	Legacy   int64
	FirstSeq int64
	LastSeq  int64
	Break    *Break
}

// Break is where and why the chain is broken.
type Break struct {
	Seq    int64
	Reason string
}

// chainKey derives the MAC key from the core key, as auth does for TOTP.
func chainKey(coreKey []byte) ([]byte, error) {
	if len(coreKey) != KeySize {
		return nil, fmt.Errorf("audit: key must be %d bytes", KeySize)
	}
	k, err := hkdf.Key(sha256.New, coreKey, nil, chainKeyInfo, 32)
	if err != nil {
		return nil, fmt.Errorf("audit: derive key: %w", err)
	}
	return k, nil
}

// row is an entry as stored, in the columns the MAC covers.
type row struct {
	seq                                                           int64
	at, actorType, actorID, action, targetType, targetID, details string
}

// computeMAC returns hex(HMAC-SHA256(k, prev ‖ seq ‖ at ‖ actor_type ‖
// actor_id ‖ action ‖ target_type ‖ target_id ‖ details)). Each field is
// prefixed with its length as 8 bytes big endian, so no two different
// entries give the same input. seq is in decimal, details the stored JSON.
func computeMAC(mac hash.Hash, prev string, r row) string {
	mac.Reset()
	var n [8]byte
	for _, f := range []string{prev, strconv.FormatInt(r.seq, 10), r.at, r.actorType, r.actorID, r.action, r.targetType, r.targetID, r.details} {
		binary.BigEndian.PutUint64(n[:], uint64(len(f)))
		mac.Write(n[:])
		mac.Write([]byte(f))
	}
	return hex.EncodeToString(mac.Sum(nil))
}

type execQueryer interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

// nextSeq returns the number the trigger audit_log_seq_in_order accepts
// next and the MAC of the newest entry (genesis if there is none or it has
// no MAC). Inside a write transaction (BEGIN IMMEDIATE) nobody else can
// append in between.
func nextSeq(ctx context.Context, q execQueryer) (int64, string, error) {
	var seq int64
	var prev string
	err := q.QueryRowContext(ctx, `SELECT 1 + max(
		coalesce((SELECT seq FROM sqlite_sequence WHERE name = 'audit_log'), 0),
		coalesce((SELECT max(seq) FROM audit_log), 0)),
		coalesce((SELECT mac FROM audit_log ORDER BY seq DESC LIMIT 1), '')`).Scan(&seq, &prev)
	if err != nil {
		return 0, "", err
	}
	if prev == "" {
		prev = genesis
	}
	return seq, prev, nil
}

// insert stores e as the next link of the chain. q must be a write
// transaction.
func (l *Log) insert(ctx context.Context, q execQueryer, e Entry) (int64, error) {
	details, err := validate(e)
	if err != nil {
		return 0, err
	}
	seq, prev, err := nextSeq(ctx, q)
	if err != nil {
		return 0, fmt.Errorf("audit: append: %w", err)
	}
	return l.write(ctx, q, e, details, seq, prev)
}

// write stores e with seq after the entry whose MAC is prev.
func (l *Log) write(ctx context.Context, q execQueryer, e Entry, details string, seq int64, prev string) (int64, error) {
	r := row{seq: seq, at: formatTime(l.now()), actorType: e.Actor.Type, actorID: e.Actor.ID, action: e.Action,
		targetType: e.Target.Type, targetID: e.Target.ID, details: details}
	mac := computeMAC(hmac.New(sha256.New, l.key), prev, r)
	_, err := q.ExecContext(ctx,
		`INSERT INTO audit_log (seq, at, actor_type, actor_id, action, target_type, target_id, details, mac)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		r.seq, r.at, r.actorType, r.actorID, r.action, r.targetType, r.targetID, r.details, mac)
	if err != nil {
		return 0, fmt.Errorf("audit: append: %w", err)
	}
	return seq, nil
}

// anchor is the head of the chain recorded by a purge.
type anchor struct {
	firstSeq int64
	prev     string
}

// newestAnchor returns the anchor of the newest audit.purge entry that has
// one. Its details are only trusted because Verify checks that entry's MAC
// as well. details are parsed here and not with SQLite's JSON functions,
// which fail on malformed JSON: a tampered entry must end as a break, not
// as an error.
func newestAnchor(ctx context.Context, tx *sql.Tx) (*anchor, error) {
	rows, err := tx.QueryContext(ctx, `SELECT details FROM audit_log
		WHERE action = ? AND actor_type = ? AND actor_id = ? AND mac <> ''
		ORDER BY seq DESC`, actionPurge, ActorSystem, purgeActorID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var details string
		if err := rows.Scan(&details); err != nil {
			return nil, err
		}
		var d map[string]json.RawMessage
		if json.Unmarshal([]byte(details), &d) != nil {
			continue // not written by Purge; its MAC decides
		}
		if _, ok := d[purgeDetailFirstSeq]; !ok {
			continue // a purge that deleted nothing has no anchor
		}
		var firstSeq, prev string
		if json.Unmarshal(d[purgeDetailFirstSeq], &firstSeq) != nil || json.Unmarshal(d[purgeDetailPrev], &prev) != nil {
			return nil, nil
		}
		first, err := strconv.ParseInt(firstSeq, 10, 64)
		if err != nil || first < 1 || !macPattern.MatchString(prev) {
			return nil, nil
		}
		return &anchor{firstSeq: first, prev: prev}, nil
	}
	return nil, rows.Err()
}

// Verify checks the chain of the audit log in db with the core key. It
// reads in one read transaction, so the core may keep writing, strictly by
// ascending seq and in constant memory. It reports the first break it
// finds; an error means the check could not be done.
//
// Entries without MAC (from before the chain) may only come first. The
// first entry with MAC continues from the genesis value, or from the
// anchor of the newest purge if it is the first entry that purge left.
func Verify(ctx context.Context, db *sql.DB, coreKey []byte) (Report, error) {
	key, err := chainKey(coreKey)
	if err != nil {
		return Report{}, err
	}
	tx, err := db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return Report{}, fmt.Errorf("audit: verify: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	anc, err := newestAnchor(ctx, tx)
	if err != nil {
		return Report{}, fmt.Errorf("audit: verify: %w", err)
	}
	rows, err := tx.QueryContext(ctx, `SELECT seq, at, actor_type, actor_id, action, target_type, target_id, details, mac
		FROM audit_log ORDER BY seq`)
	if err != nil {
		return Report{}, fmt.Errorf("audit: verify: %w", err)
	}
	defer rows.Close()

	var rep Report
	h := hmac.New(sha256.New, key)
	var prev string // MAC of the previous entry; "" before the chain
	for rows.Next() {
		var r row
		var mac string
		if err := rows.Scan(&r.seq, &r.at, &r.actorType, &r.actorID, &r.action, &r.targetType, &r.targetID, &r.details, &mac); err != nil {
			return Report{}, fmt.Errorf("audit: verify: %w", err)
		}
		if mac == "" {
			if prev != "" {
				rep.Break = &Break{Seq: r.seq, Reason: ReasonLegacyAfterChain}
				return rep, nil
			}
			rep.Legacy++
			continue
		}
		reason := ReasonMACMismatch
		if prev == "" {
			prev = genesis
			switch {
			case rep.Legacy > 0:
				// Appended after entries without MAC: starts from genesis.
			case anc != nil && r.seq == anc.firstSeq:
				prev = anc.prev
			case anc != nil || r.seq > 1:
				reason = ReasonHeadNotAnchored
			}
			rep.FirstSeq = r.seq
		}
		got := computeMAC(h, prev, r)
		if !hmac.Equal([]byte(got), []byte(mac)) {
			rep.Break = &Break{Seq: r.seq, Reason: reason}
			return rep, nil
		}
		rep.Checked++
		rep.LastSeq = r.seq
		prev = mac
	}
	if err := rows.Err(); err != nil {
		return Report{}, fmt.Errorf("audit: verify: %w", err)
	}
	if rep.Checked == 0 {
		rep.FirstSeq = 0
	}
	return rep, nil
}
