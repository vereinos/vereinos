-- S2a: donation receipts with a number per year, a sealed copy (Doppel)
-- and a hash chain per year (§ 50 Abs. 7 EStDV; docs/konzept-spenden.md,
-- section 6). Nothing of a receipt is ever changed but its state on a
-- revocation, the account that issued it on an erasure and its period
-- (extended only); a DELETE waits for retain_until.

-- backup_confirmed_at: the setup confirmed a backup of the core with
-- core.key (E13). fee_clause: the receipts carry the sentence on
-- membership fees (NULL: not answered yet).
ALTER TABLE settings ADD COLUMN backup_confirmed_at TEXT;
ALTER TABLE settings ADD COLUMN fee_clause INTEGER CHECK (fee_clause IS NULL OR fee_clause IN (0, 1));

-- html_enc is AES-256-GCM of the page without footer (additional data
-- "receipts.html:" || id), html_sha256 the SHA-256 of that plain page,
-- prev_sha256 the html_sha256 of the receipt with the next smaller seq of
-- the year (the first: SHA-256 of "vereinos spenden receipt chain v1
-- <year>"). recipient_enc is name and address at the time of issue
-- ("receipts.recipient:" || id). replaces_id has no foreign key: the old
-- receipt may go before its replacement.
CREATE TABLE receipts (
	id TEXT PRIMARY KEY CHECK (length(id) = 36),
	year INTEGER NOT NULL CHECK (year BETWEEN 1900 AND 9999),
	seq INTEGER NOT NULL CHECK (seq BETWEEN 1 AND 999999),
	number TEXT NOT NULL UNIQUE CHECK (number = printf('%04d-%04d', year, seq)),
	kind TEXT NOT NULL CHECK (kind IN ('SINGLE_MONEY', 'COLLECTIVE', 'SINGLE_IN_KIND')),
	donor_id TEXT NOT NULL REFERENCES donors (id),
	total_cents INTEGER NOT NULL CHECK (total_cents BETWEEN 1 AND 999999999999),
	issued_on TEXT NOT NULL CHECK (issued_on GLOB '[0-9][0-9][0-9][0-9]-[01][0-9]-[0-3][0-9]' AND date(issued_on) = issued_on
		AND CAST(substr(issued_on, 1, 4) AS INTEGER) = year),
	exemption_id TEXT NOT NULL REFERENCES exemptions (id),
	html_enc BLOB NOT NULL CHECK (length(html_enc) BETWEEN 29 AND 65564),
	html_sha256 TEXT NOT NULL CHECK (length(html_sha256) = 64 AND html_sha256 NOT GLOB '*[^0-9a-f]*'),
	prev_sha256 TEXT NOT NULL CHECK (length(prev_sha256) = 64 AND prev_sha256 NOT GLOB '*[^0-9a-f]*'),
	recipient_enc BLOB NOT NULL CHECK (length(recipient_enc) BETWEEN 29 AND 4096),
	address_source TEXT NOT NULL CHECK (address_source IN ('MANUAL', 'DONOR', 'CORE')),
	state TEXT NOT NULL CHECK (state IN ('ISSUED', 'REVOKED')),
	revoked_reason TEXT CHECK (revoked_reason IS NULL OR length(revoked_reason) BETWEEN 1 AND 200),
	replaces_id TEXT CHECK (replaces_id IS NULL OR length(replaces_id) = 36),
	issued_by_sub TEXT,
	created_at TEXT NOT NULL,
	retain_until TEXT NOT NULL CHECK (retain_until GLOB '[0-9][0-9][0-9][0-9]-[01][0-9]-[0-3][0-9]' AND date(retain_until) = retain_until),
	UNIQUE (year, seq),
	CHECK ((state = 'REVOKED') = (revoked_reason IS NOT NULL))
) STRICT;
CREATE INDEX receipts_donor_id ON receipts (donor_id);
CREATE INDEX receipts_exemption_id ON receipts (exemption_id);
CREATE INDEX receipts_retain_until ON receipts (retain_until);
CREATE INDEX receipts_issued_by_sub ON receipts (issued_by_sub) WHERE issued_by_sub IS NOT NULL;

-- A donation is in at most one valid receipt; a revocation sets active 0
-- and keeps the row.
CREATE TABLE receipt_items (
	receipt_id TEXT NOT NULL REFERENCES receipts (id),
	donation_id TEXT NOT NULL REFERENCES donations (id),
	active INTEGER NOT NULL CHECK (active IN (0, 1)),
	PRIMARY KEY (receipt_id, donation_id)
) STRICT;
CREATE UNIQUE INDEX receipt_items_active ON receipt_items (donation_id) WHERE active = 1;
CREATE INDEX receipt_items_donation_id ON receipt_items (donation_id);

-- The lower bounds of the numbers after a restore: per year MAX(floor)
-- counts. prev_next is the next number before the row; the rows explain
-- the gaps in the list of numbers (S2b). Kept as long as receipts of their
-- year.
CREATE TABLE number_floors (
	id TEXT PRIMARY KEY CHECK (length(id) = 36),
	year INTEGER NOT NULL CHECK (year BETWEEN 1900 AND 9999),
	floor INTEGER NOT NULL CHECK (floor BETWEEN 1 AND 999999),
	prev_next INTEGER NOT NULL CHECK (prev_next BETWEEN 1 AND 1000000),
	restored_at TEXT NOT NULL,
	set_by_sub TEXT,
	set_at TEXT NOT NULL,
	retain_until TEXT NOT NULL CHECK (retain_until GLOB '[0-9][0-9][0-9][0-9]-[01][0-9]-[0-3][0-9]' AND date(retain_until) = retain_until)
) STRICT;
CREATE INDEX number_floors_year ON number_floors (year);
CREATE INDEX number_floors_set_by_sub ON number_floors (set_by_sub) WHERE set_by_sub IS NOT NULL;

CREATE TRIGGER receipts_immutable BEFORE UPDATE ON receipts
WHEN NEW.id IS NOT OLD.id OR NEW.year IS NOT OLD.year OR NEW.seq IS NOT OLD.seq OR NEW.number IS NOT OLD.number
	OR NEW.kind IS NOT OLD.kind OR NEW.donor_id IS NOT OLD.donor_id OR NEW.total_cents IS NOT OLD.total_cents
	OR NEW.issued_on IS NOT OLD.issued_on OR NEW.exemption_id IS NOT OLD.exemption_id OR NEW.html_enc IS NOT OLD.html_enc
	OR NEW.html_sha256 IS NOT OLD.html_sha256 OR NEW.prev_sha256 IS NOT OLD.prev_sha256 OR NEW.recipient_enc IS NOT OLD.recipient_enc
	OR NEW.address_source IS NOT OLD.address_source OR NEW.replaces_id IS NOT OLD.replaces_id OR NEW.created_at IS NOT OLD.created_at
	OR ((NEW.state IS NOT OLD.state OR NEW.revoked_reason IS NOT OLD.revoked_reason)
		AND NOT (OLD.state = 'ISSUED' AND NEW.state = 'REVOKED' AND NEW.revoked_reason IS NOT NULL))
	OR NEW.retain_until < OLD.retain_until
	OR (NEW.issued_by_sub IS NOT OLD.issued_by_sub AND NEW.issued_by_sub IS NOT NULL)
BEGIN
	SELECT RAISE(ABORT, 'receipts are immutable');
END;

CREATE TRIGGER receipts_retained BEFORE DELETE ON receipts
WHEN OLD.retain_until >= date('now')
BEGIN
	SELECT RAISE(ABORT, 'receipt is retained');
END;

CREATE TRIGGER receipt_items_immutable BEFORE UPDATE ON receipt_items
WHEN NEW.receipt_id IS NOT OLD.receipt_id OR NEW.donation_id IS NOT OLD.donation_id
	OR (NEW.active IS NOT OLD.active AND NOT (OLD.active = 1 AND NEW.active = 0))
BEGIN
	SELECT RAISE(ABORT, 'receipt items are immutable');
END;

CREATE TRIGGER receipt_items_retained BEFORE DELETE ON receipt_items
WHEN EXISTS (SELECT 1 FROM receipts WHERE id = OLD.receipt_id AND retain_until >= date('now'))
BEGIN
	SELECT RAISE(ABORT, 'receipt item is retained');
END;

-- Only set_by_sub may be cleared (/vos/erase of the account).
CREATE TRIGGER number_floors_immutable BEFORE UPDATE ON number_floors
WHEN NEW.id IS NOT OLD.id OR NEW.year IS NOT OLD.year OR NEW.floor IS NOT OLD.floor OR NEW.prev_next IS NOT OLD.prev_next
	OR NEW.restored_at IS NOT OLD.restored_at OR NEW.set_at IS NOT OLD.set_at OR NEW.retain_until IS NOT OLD.retain_until
	OR (NEW.set_by_sub IS NOT OLD.set_by_sub AND NEW.set_by_sub IS NOT NULL)
BEGIN
	SELECT RAISE(ABORT, 'number floors are immutable');
END;

CREATE TRIGGER number_floors_retained BEFORE DELETE ON number_floors
WHEN OLD.retain_until >= date('now')
BEGIN
	SELECT RAISE(ABORT, 'number floor is retained');
END;
