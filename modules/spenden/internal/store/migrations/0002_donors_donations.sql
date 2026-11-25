-- S1b: donors and money donations (docs/konzept-spenden.md, section 6).
-- IDs are UUIDv4, days ISO dates, times RFC 3339 in UTC. Columns for gifts
-- in kind and waivers come with S3 and S6 (ALTER TABLE ADD COLUMN).

-- A donor is a member (pseudonym only) or external (name, sealed address,
-- match_hmac for the duplicate hint). retain_until is the last day kept:
-- a year from entry without donations, else the latest retain_until of
-- its donations (internal/retention). blocked_at is the restriction of
-- Art. 18 GDPR after an erasure of the member while donations are kept.
CREATE TABLE donors (
	id TEXT PRIMARY KEY CHECK (length(id) = 36),
	member TEXT CHECK (member IS NULL OR (length(member) = 43 AND member NOT GLOB '*[^A-Za-z0-9_-]*')),
	ext_name TEXT CHECK (ext_name IS NULL OR length(ext_name) BETWEEN 1 AND 100),
	-- AES-256-GCM of the address as JSON, additional data
	-- "donors.ext_address:" || id.
	ext_address_enc BLOB CHECK (ext_address_enc IS NULL OR length(ext_address_enc) BETWEEN 29 AND 2048),
	match_hmac TEXT CHECK (match_hmac IS NULL OR (length(match_hmac) = 64 AND match_hmac NOT GLOB '*[^0-9a-f]*')),
	blocked_at TEXT,
	created_by_sub TEXT,
	created_at TEXT NOT NULL,
	retain_until TEXT NOT NULL CHECK (retain_until GLOB '[0-9][0-9][0-9][0-9]-[01][0-9]-[0-3][0-9]' AND date(retain_until) = retain_until),
	CHECK ((member IS NULL) <> (ext_name IS NULL)),
	CHECK (member IS NULL OR (ext_address_enc IS NULL AND match_hmac IS NULL)),
	CHECK (ext_name IS NULL OR match_hmac IS NOT NULL)
) STRICT;
CREATE UNIQUE INDEX donors_member ON donors (member) WHERE member IS NOT NULL;
CREATE INDEX donors_match_hmac ON donors (match_hmac) WHERE match_hmac IS NOT NULL;
CREATE INDEX donors_retain_until ON donors (retain_until);
CREATE INDEX donors_created_by_sub ON donors (created_by_sub) WHERE created_by_sub IS NOT NULL;

-- A donation is never changed: a correction is a cancellation (a row with
-- cancels_id and the negated amount) and a new entry. consideration and
-- member_obligation are the answers of Prüfpunkt R11; member_obligation is
-- NULL for external donors.
CREATE TABLE donations (
	id TEXT PRIMARY KEY CHECK (length(id) = 36),
	donor_id TEXT NOT NULL REFERENCES donors (id),
	kind TEXT NOT NULL CHECK (kind IN ('MONEY', 'IN_KIND', 'WAIVER')),
	received_on TEXT NOT NULL CHECK (received_on GLOB '[0-9][0-9][0-9][0-9]-[01][0-9]-[0-3][0-9]' AND date(received_on) = received_on),
	amount_cents INTEGER NOT NULL,
	method TEXT NOT NULL CHECK (method IN ('TRANSFER', 'DEBIT', 'CASH', 'OTHER', 'BANK_DEPOSIT')),
	earmark TEXT CHECK (earmark IS NULL OR length(earmark) BETWEEN 1 AND 100),
	consideration INTEGER NOT NULL CHECK (consideration IN (0, 1)),
	member_obligation INTEGER CHECK (member_obligation IS NULL OR member_obligation IN (0, 1)),
	cancels_id TEXT REFERENCES donations (id),
	cancel_reason TEXT CHECK (cancel_reason IS NULL OR cancel_reason IN ('ENTRY_ERROR', 'RETURNED', 'OTHER')),
	source TEXT NOT NULL CHECK (source IN ('MANUAL', 'IMPORT')),
	import_id TEXT CHECK (import_id IS NULL OR length(import_id) = 36),
	created_by_sub TEXT,
	created_at TEXT NOT NULL,
	retain_until TEXT NOT NULL CHECK (retain_until GLOB '[0-9][0-9][0-9][0-9]-[01][0-9]-[0-3][0-9]' AND date(retain_until) = retain_until),
	CHECK ((cancels_id IS NULL) = (cancel_reason IS NULL)),
	CHECK ((source = 'IMPORT') = (import_id IS NOT NULL)),
	CHECK (CASE WHEN cancels_id IS NULL THEN amount_cents BETWEEN 1 AND 999999999 ELSE amount_cents BETWEEN -999999999 AND -1 END)
) STRICT;
CREATE UNIQUE INDEX donations_cancels_id ON donations (cancels_id) WHERE cancels_id IS NOT NULL;
CREATE INDEX donations_donor_id ON donations (donor_id);
CREATE INDEX donations_received_on ON donations (received_on);
CREATE INDEX donations_retain_until ON donations (retain_until);
CREATE INDEX donations_created_by_sub ON donations (created_by_sub) WHERE created_by_sub IS NOT NULL;

-- A cancellation has exactly the negated amount of an original of the same
-- donor and kind, and its period.
CREATE TRIGGER donations_cancellation BEFORE INSERT ON donations
WHEN NEW.cancels_id IS NOT NULL AND NOT EXISTS (
	SELECT 1 FROM donations o WHERE o.id = NEW.cancels_id AND o.cancels_id IS NULL AND o.amount_cents = -NEW.amount_cents
		AND o.donor_id = NEW.donor_id AND o.kind = NEW.kind AND o.retain_until = NEW.retain_until)
BEGIN
	SELECT RAISE(ABORT, 'cancellation does not match its donation');
END;

-- Only created_by_sub may be cleared (/vos/erase of the account) and
-- retain_until extended (S2a: the period of a receipt), never shortened:
-- that and a DELETE would get round § 50 Abs. 7 EStDV.
CREATE TRIGGER donations_immutable BEFORE UPDATE ON donations
WHEN NEW.id IS NOT OLD.id OR NEW.donor_id IS NOT OLD.donor_id OR NEW.kind IS NOT OLD.kind OR NEW.received_on IS NOT OLD.received_on
	OR NEW.amount_cents IS NOT OLD.amount_cents OR NEW.method IS NOT OLD.method OR NEW.earmark IS NOT OLD.earmark
	OR NEW.consideration IS NOT OLD.consideration OR NEW.member_obligation IS NOT OLD.member_obligation
	OR NEW.cancels_id IS NOT OLD.cancels_id OR NEW.cancel_reason IS NOT OLD.cancel_reason OR NEW.source IS NOT OLD.source
	OR NEW.import_id IS NOT OLD.import_id OR NEW.created_at IS NOT OLD.created_at
	OR NEW.retain_until < OLD.retain_until
	OR (NEW.created_by_sub IS NOT OLD.created_by_sub AND NEW.created_by_sub IS NOT NULL)
BEGIN
	SELECT RAISE(ABORT, 'donations are immutable');
END;

-- By the clock of the database (UTC). The daily purge deletes only rows
-- before the earlier of its own day (Europe/Berlin) and this one, so the
-- trigger never stops it (store.PurgeDonations).
CREATE TRIGGER donations_retained BEFORE DELETE ON donations
WHEN OLD.retain_until >= date('now')
BEGIN
	SELECT RAISE(ABORT, 'donation is retained');
END;

CREATE TRIGGER donors_in_use BEFORE DELETE ON donors
WHEN EXISTS (SELECT 1 FROM donations WHERE donor_id = OLD.id)
BEGIN
	SELECT RAISE(ABORT, 'donor has donations');
END;
