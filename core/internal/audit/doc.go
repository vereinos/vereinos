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
// period). Purge deletes older entries, records an "audit.purge" entry with
// the count and checkpoints the WAL so the deleted rows leave the file.
//
// Database triggers reject every UPDATE, every DELETE of an entry younger
// than 90 days and every INSERT with an explicit seq other than the next
// free number (this covers REPLACE, INSERT OR REPLACE, upserts, reuse of a
// purged number and jumps that could exhaust the sequence). A CHECK rejects
// a seq below 1.
// They guard against bugs and stray SQL, not against someone with write
// access to the database file, who can drop triggers or edit
// sqlite_sequence.
//
// When a member is erased (GDPR Art. 17), their entries stay until the
// retention ends (Art. 17(3)(b) and (e): proof of accountability, legal
// claims). Once the core no longer maps the ID to a person and details hold
// no plain data, the remaining entries are practically anonymous. The
// erasure itself is recorded as proof that it was done.
package audit
