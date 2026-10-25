-- Inbox with proof of delivery (package core/internal/inbox,
-- docs/postfach.md): PDFs modules deliver to members, the way each member
-- got them, the chain of proof, the idempotency keys of the senders, the
-- outbox of the hints and the consents to digital delivery. Purpose and
-- retention are described in docs/datenschutz/postfach.md.
--
-- The PDFs themselves lie under <data_dir>/inbox/<sha256>.pdf; the rows
-- hold hash and size. Documents, deliveries and events stay until
-- retain_until (31 December of the year of delivery plus 3–10 years), even
-- if the member is erased before; the daily purge deletes them after that.

CREATE TABLE inbox_documents (
	-- Random UUIDv4, the ID the module gets back.
	id               TEXT PRIMARY KEY CHECK (length(id) = 36),
	-- SHA-256 of the PDF (hex), also its file name.
	sha256           TEXT NOT NULL CHECK (length(sha256) = 64 AND sha256 NOT GLOB '*[^0-9a-f]*'),
	-- Size in bytes, at most 10 MiB.
	size             INTEGER NOT NULL CHECK (size BETWEEN 5 AND 10485760),
	-- ID of the module that delivered it, or "core.<name>".
	source           TEXT NOT NULL CHECK (length(source) BETWEEN 2 AND 37),
	-- Kind of document, chosen by the sender (e.g. "invitation").
	kind             TEXT NOT NULL CHECK (length(kind) BETWEEN 1 AND 64
		AND kind NOT GLOB '*[^a-z0-9.-]*'
		AND substr(kind, 1, 1) GLOB '[a-z0-9]'),
	-- Title by language (JSON object, e.g. {"de": "…", "en": "…"}).
	title            TEXT NOT NULL CHECK (json_valid(title) AND json_type(title) = 'object'),
	-- File name the sender proposed; cleaned again when the file goes out.
	filename         TEXT NOT NULL CHECK (length(filename) BETWEEN 1 AND 100),
	-- Days after which an unopened digital delivery goes on the print list.
	print_after_days INTEGER NOT NULL CHECK (print_after_days BETWEEN 0 AND 30),
	-- Delivery (RFC 3339, UTC).
	created_at       TEXT NOT NULL CHECK (created_at GLOB '[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]T*Z'),
	-- Last day the document is kept (YYYY-12-31).
	retain_until     TEXT NOT NULL CHECK (retain_until GLOB '[0-9][0-9][0-9][0-9]-12-31'),
	-- HMAC over all columns above (key from core.key), so a changed row is
	-- found by `vos-core inbox verify`.
	mac              TEXT NOT NULL CHECK (length(mac) = 64 AND mac NOT GLOB '*[^0-9a-f]*')
) STRICT;

-- Quota, deduplication and the purge of files without a document.
CREATE INDEX inbox_documents_sha256 ON inbox_documents (sha256);
CREATE INDEX inbox_documents_retain_until ON inbox_documents (retain_until);

CREATE TABLE inbox_deliveries (
	-- Random UUIDv4, the ID in the member API and in the link /postfach/<id>.
	id              TEXT PRIMARY KEY CHECK (length(id) = 36),
	document_id     TEXT NOT NULL REFERENCES inbox_documents (id),
	-- The member it was delivered to. No foreign key: the proof outlives
	-- the member.
	member_id       TEXT NOT NULL CHECK (length(member_id) BETWEEN 1 AND 64),
	-- digital: in the inbox of the member's account; print: on the print list.
	way             TEXT NOT NULL CHECK (way IN ('digital', 'print')),
	-- Why print: no_account (none or locked) or no_consent; '' for digital.
	reason          TEXT NOT NULL CHECK ((way = 'digital' AND reason = '')
		OR (way = 'print' AND reason IN ('no_account', 'no_consent'))),
	-- Times (RFC 3339, UTC), each set at most once (trigger below):
	-- delivered, hint sent, first complete download by the member's own
	-- account, put on the print list, sent by post.
	delivered_at    TEXT NOT NULL CHECK (delivered_at GLOB '[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]T*Z'),
	hint_at         TEXT CHECK (hint_at IS NULL OR hint_at GLOB '[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]T*Z'),
	opened_at       TEXT CHECK (opened_at IS NULL OR opened_at GLOB '[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]T*Z'),
	print_listed_at TEXT CHECK (print_listed_at IS NULL OR print_listed_at GLOB '[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]T*Z'),
	postal_at       TEXT CHECK (postal_at IS NULL OR postal_at GLOB '[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]T*Z'),
	UNIQUE (document_id, member_id)
) STRICT;

-- The inbox of a member, the unopened count and the print list.
CREATE INDEX inbox_deliveries_member ON inbox_deliveries (member_id, delivered_at);
CREATE INDEX inbox_deliveries_unopened ON inbox_deliveries (way, print_listed_at) WHERE opened_at IS NULL;
CREATE INDEX inbox_deliveries_print ON inbox_deliveries (print_listed_at) WHERE postal_at IS NULL AND print_listed_at IS NOT NULL;

CREATE TABLE inbox_events (
	-- Order of the chain; AUTOINCREMENT never hands out a number twice.
	seq          INTEGER PRIMARY KEY AUTOINCREMENT CHECK (seq > 0),
	-- MAC of the event before (seq - 1), or 64 zeros for the first. Kept in
	-- the row, so the chain can be checked across events the purge deleted.
	prev         TEXT NOT NULL CHECK (length(prev) = 64 AND prev NOT GLOB '*[^0-9a-f]*'),
	at           TEXT NOT NULL CHECK (at GLOB '[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]T*Z'),
	event        TEXT NOT NULL CHECK (event IN ('delivered', 'hint_sent', 'opened', 'print_listed',
		'postal_sent', 'consent_given', 'consent_withdrawn', 'purge')),
	-- The document and delivery of a delivery event, '' otherwise.
	document_id  TEXT NOT NULL DEFAULT '',
	delivery_id  TEXT NOT NULL DEFAULT '',
	-- The member of a delivery or consent event, '' for purge.
	member_id    TEXT NOT NULL DEFAULT '',
	-- Short details (JSON object): way and reason, who recorded a consent,
	-- what a purge deleted. Never names or titles.
	details      TEXT NOT NULL DEFAULT '{}' CHECK (json_valid(details) AND json_type(details) = 'object'),
	-- Last day the event is kept: that of its document, 10 years for
	-- consents, never for purge events (9999-12-31).
	retain_until TEXT NOT NULL CHECK (retain_until GLOB '[0-9][0-9][0-9][0-9]-12-31'),
	-- HMAC over prev, seq, the columns above and the SHA-256 of the document.
	mac          TEXT NOT NULL CHECK (length(mac) = 64 AND mac NOT GLOB '*[^0-9a-f]*')
) STRICT;

CREATE INDEX inbox_events_delivery ON inbox_events (delivery_id) WHERE delivery_id <> '';
CREATE INDEX inbox_events_retain_until ON inbox_events (retain_until);

CREATE TABLE inbox_keys (
	-- Sender and its idempotency key (1–128 printable ASCII characters, no
	-- personal data). The key counts until the document's retain_until.
	source       TEXT NOT NULL CHECK (length(source) BETWEEN 2 AND 37),
	key          TEXT NOT NULL CHECK (length(key) BETWEEN 1 AND 128),
	document_id  TEXT NOT NULL REFERENCES inbox_documents (id),
	sha256       TEXT NOT NULL CHECK (length(sha256) = 64),
	retain_until TEXT NOT NULL CHECK (retain_until GLOB '[0-9][0-9][0-9][0-9]-12-31'),
	PRIMARY KEY (source, key)
) STRICT;

CREATE INDEX inbox_keys_document ON inbox_keys (document_id);

CREATE TABLE inbox_outbox (
	-- A digital delivery whose hint is not sent yet; written in the same
	-- transaction as the delivery, deleted after hint_sent.
	delivery_id TEXT PRIMARY KEY REFERENCES inbox_deliveries (id),
	-- Failed attempts so far, for the backoff.
	attempts    INTEGER NOT NULL DEFAULT 0 CHECK (attempts >= 0),
	-- Next attempt (RFC 3339, UTC).
	next_at     TEXT NOT NULL CHECK (next_at GLOB '[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]T*Z')
) STRICT;

CREATE INDEX inbox_outbox_next_at ON inbox_outbox (next_at);

CREATE TABLE inbox_consents (
	-- The member who agreed to digital delivery. The foreign key without
	-- cascade makes the erasure of the member delete the consent first
	-- (members.SetBeforeErase), or fail.
	member_id   TEXT PRIMARY KEY REFERENCES members (id),
	-- Since when (RFC 3339, UTC).
	since       TEXT NOT NULL CHECK (since GLOB '[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]T*Z'),
	-- Recorded by the member in the portal (self) or by the board from a
	-- paper form (admin).
	recorded_by TEXT NOT NULL CHECK (recorded_by IN ('self', 'admin'))
) STRICT;

CREATE TABLE inbox_prompts (
	-- What the account chose in the consent wizard: remind on the desk
	-- (later) or no more hints (dismissed). No row: the wizard shows.
	account_id TEXT PRIMARY KEY REFERENCES accounts (id) ON DELETE CASCADE,
	state      TEXT NOT NULL CHECK (state IN ('later', 'dismissed')),
	updated_at TEXT NOT NULL CHECK (updated_at GLOB '[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]T*Z')
) STRICT;

-- Guards against bugs and stray SQL, not against someone who can write the
-- file (that is what the MACs are for). Documents and events never change;
-- deliveries only get their times, each once. Nothing goes before its
-- retain_until.
CREATE TRIGGER inbox_documents_no_update
BEFORE UPDATE ON inbox_documents
BEGIN
	SELECT RAISE(ABORT, 'inbox_documents are immutable');
END;

CREATE TRIGGER inbox_documents_no_early_delete
BEFORE DELETE ON inbox_documents
WHEN OLD.retain_until >= date('now')
BEGIN
	SELECT RAISE(ABORT, 'inbox_documents cannot be deleted before retain_until');
END;

CREATE TRIGGER inbox_events_no_update
BEFORE UPDATE ON inbox_events
BEGIN
	SELECT RAISE(ABORT, 'inbox_events are append-only');
END;

CREATE TRIGGER inbox_events_no_early_delete
BEFORE DELETE ON inbox_events
WHEN OLD.retain_until >= date('now')
BEGIN
	SELECT RAISE(ABORT, 'inbox_events cannot be deleted before retain_until');
END;

-- As audit_log_seq_in_order: an explicit seq may only be the next number,
-- so REPLACE and upserts cannot remove an event without the delete trigger.
CREATE TRIGGER inbox_events_seq_in_order
BEFORE INSERT ON inbox_events
WHEN NEW.seq > 0 AND NEW.seq <> 1 + max(
	coalesce((SELECT seq FROM sqlite_sequence WHERE name = 'inbox_events'), 0),
	coalesce((SELECT max(seq) FROM inbox_events), 0))
BEGIN
	SELECT RAISE(ABORT, 'inbox_events are append-only');
END;

CREATE TRIGGER inbox_deliveries_set_once
BEFORE UPDATE ON inbox_deliveries
WHEN NEW.id IS NOT OLD.id OR NEW.document_id IS NOT OLD.document_id OR NEW.member_id IS NOT OLD.member_id
	OR NEW.way IS NOT OLD.way OR NEW.reason IS NOT OLD.reason OR NEW.delivered_at IS NOT OLD.delivered_at
	OR (OLD.hint_at IS NOT NULL AND NEW.hint_at IS NOT OLD.hint_at)
	OR (OLD.opened_at IS NOT NULL AND NEW.opened_at IS NOT OLD.opened_at)
	OR (OLD.print_listed_at IS NOT NULL AND NEW.print_listed_at IS NOT OLD.print_listed_at)
	OR (OLD.postal_at IS NOT NULL AND NEW.postal_at IS NOT OLD.postal_at)
BEGIN
	SELECT RAISE(ABORT, 'inbox_deliveries: times are set once, nothing else changes');
END;

CREATE TRIGGER inbox_deliveries_no_early_delete
BEFORE DELETE ON inbox_deliveries
WHEN (SELECT retain_until FROM inbox_documents WHERE id = OLD.document_id) >= date('now')
BEGIN
	SELECT RAISE(ABORT, 'inbox_deliveries cannot be deleted before retain_until');
END;
