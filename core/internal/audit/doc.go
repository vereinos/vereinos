// Package audit is the core's append-only audit log: who triggered which
// administrative action, when, and on what (GDPR Art. 5(2) accountability,
// Art. 32 security). Later features (members, roles, exports, modules, the
// web terminal) record their actions here; modules never write directly.
//
// # What goes into an entry
//
// An entry holds the actor (type and opaque ID), a dotted action name such
// as "member.create", an optional target (type and opaque ID) and a few
// short details. The package sets the time itself.
//
// Rule: IDs only, no plain personal data. Details may name fields, counts
// and IDs ("fields": "email,phone", "count": "3"), never field values: no
// names, e-mail or postal addresses, IBANs, and no old or new values of a
// changed field. The package enforces the shape and size of details; their
// content is a rule for authors and reviewers. Put the ID of the person an
// action concerns into the target, not into details, so that ListBySubject
// finds it for access requests (GDPR Art. 15). An access request pages
// through ListBySubject until a page is shorter than its limit.
//
// Use AppendTx to write a change and its entry in one transaction, so that
// there is neither an entry without the change nor a change without entry.
//
// # Retention and deletion
//
// Entries are kept for a fixed retention (DefaultRetention, one year: the
// club's business year, i.e. cash audit and discharge of the board), at
// least MinRetention (90 days, so that misuse can still be examined after
// it is noticed) and at most MaxRetention (3 years, standard limitation
// period). Purge deletes older entries, but only a contiguous start of the
// log (everything before the oldest entry within the retention), records an
// "audit.purge" entry with the count and, if it deleted anything, the
// anchor first_seq and prev (see below), and checkpoints the WAL so the
// deleted rows leave the file.
//
// # Protection
//
// Database triggers reject every UPDATE, every DELETE of an entry younger
// than 90 days, every INSERT with an explicit seq other than the next
// free number (this covers REPLACE, INSERT OR REPLACE, upserts, reuse of a
// purged number and jumps that could exhaust the sequence) and, once the
// chain has begun, every INSERT without MAC. A CHECK rejects a seq below 1.
// They guard against bugs and stray SQL, not against someone with write
// access to the database file, who can drop triggers or edit
// sqlite_sequence.
//
// Against that, the entries form an HMAC chain (chain.go): each entry
// carries hex(HMAC-SHA256) over its predecessor's MAC and all its columns,
// with a key derived from core.key (HKDF-SHA256, info "vereinos audit v1"),
// which lies outside the database. Verify (`vos-core audit verify`) finds
// the first changed, inserted or missing entry. Purge records in its own,
// chained entry the new head of the chain: first_seq, the oldest entry left
// (or the purge entry itself), and prev, the MAC of the last deleted entry.
// Without that anchor, entries missing at the start would go unnoticed.
// Entries from before the chain (migration 0012) have no MAC; they may only
// stand at the start and leave with the retention.
//
// The limits: the chain shows changes to copies of the database and by
// anyone without core.key. Whoever controls the running server with its
// data directory can compute a new chain. Removing only the newest entries
// is not detected. If core.key is lost, the old entries can no longer be
// verified: the core creates a new key, and Verify breaks already at the
// oldest entry still chained with the old key (not where the new key
// begins) until those entries leave with the retention. A forged anchor in
// the newest purge entry is detected, but usually reported at the head of
// the chain rather than at the purge entry itself.
//
// When a member is erased (GDPR Art. 17), their entries stay until the
// retention ends (Art. 17(3)(b) and (e): proof of accountability, legal
// claims). Once the core no longer maps the ID to a person and details hold
// no plain data, the remaining entries are practically anonymous. The
// erasure itself is recorded as proof that it was done.
package audit
