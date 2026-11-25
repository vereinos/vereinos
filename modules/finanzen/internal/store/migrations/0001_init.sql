-- F1a: settings, fiscal years, accounts with their opening balances and
-- the audit log (docs/konzept-finanzen.md, section 4). Days are ISO
-- dates, times RFC 3339 in UTC, amounts cents as INTEGER, EUR only.
-- Columns of later jobs come with their migrations.

-- One row, written at the first start. notify_role NULL is the default
-- role vorstand.
CREATE TABLE settings (
	id INTEGER PRIMARY KEY CHECK (id = 1),
	notify_role TEXT CHECK (notify_role IS NULL OR (length(notify_role) BETWEEN 2 AND 32 AND notify_role GLOB '[a-z]*' AND notify_role NOT GLOB '*[^a-z0-9-]*')),
	small_business INTEGER NOT NULL DEFAULT 1 CHECK (small_business IN (0, 1)),
	key_check TEXT CHECK (key_check IS NULL OR length(key_check) = 64),
	-- The restore marker last confirmed (F1b-ii writes it).
	restore_ack TEXT,
	created_at TEXT NOT NULL,
	updated_by_sub TEXT,
	updated_at TEXT
) STRICT;
CREATE INDEX settings_updated_by_sub ON settings (updated_by_sub) WHERE updated_by_sub IS NOT NULL;

-- A fiscal year is the calendar year (E9). Years are never deleted.
CREATE TABLE fiscal_years (
	year INTEGER PRIMARY KEY CHECK (year BETWEEN 2000 AND 9999),
	state TEXT NOT NULL CHECK (state IN ('OPEN', 'CLOSED')),
	opened_at TEXT NOT NULL,
	opened_by_sub TEXT
) STRICT;
CREATE INDEX fiscal_years_opened_by_sub ON fiscal_years (opened_by_sub) WHERE opened_by_sub IS NOT NULL;

CREATE TRIGGER fiscal_years_kept BEFORE DELETE ON fiscal_years
BEGIN
	SELECT RAISE(ABORT, 'fiscal years are never deleted');
END;

-- code is the prefix of the document number: fixed after creation like
-- kind. Accounts are never deleted, only deactivated.
CREATE TABLE accounts (
	id TEXT PRIMARY KEY CHECK (length(id) = 36),
	code TEXT NOT NULL UNIQUE CHECK (length(code) BETWEEN 1 AND 5 AND code GLOB '[A-Z]*' AND code NOT GLOB '*[^A-Z0-9]*'),
	name TEXT NOT NULL CHECK (length(name) BETWEEN 1 AND 60),
	kind TEXT NOT NULL CHECK (kind IN ('BANK', 'CASH')),
	cash_mode TEXT CHECK (cash_mode IN ('LEDGER', 'OPEN_TILL')),
	default_area TEXT CHECK (default_area IN ('IDEELL', 'VV', 'ZB', 'WGB')),
	iban_last4 TEXT CHECK (iban_last4 IS NULL OR (length(iban_last4) = 4 AND iban_last4 NOT GLOB '*[^0-9]*')),
	active INTEGER NOT NULL DEFAULT 1 CHECK (active IN (0, 1)),
	created_by_sub TEXT,
	created_at TEXT NOT NULL,
	CHECK ((kind = 'CASH' AND cash_mode IS NOT NULL) OR (kind = 'BANK' AND cash_mode IS NULL)),
	CHECK (iban_last4 IS NULL OR kind = 'BANK')
) STRICT;
CREATE INDEX accounts_created_by_sub ON accounts (created_by_sub) WHERE created_by_sub IS NOT NULL;

CREATE TRIGGER accounts_fixed BEFORE UPDATE OF id, code, kind ON accounts
WHEN NEW.id IS NOT OLD.id OR NEW.code IS NOT OLD.code OR NEW.kind IS NOT OLD.kind
BEGIN
	SELECT RAISE(ABORT, 'id, code and kind of an account are fixed');
END;

CREATE TRIGGER accounts_kept BEFORE DELETE ON accounts
BEGIN
	SELECT RAISE(ABORT, 'accounts are never deleted');
END;

-- The balance of an account on January 1st of a year.
CREATE TABLE opening_balances (
	account_id TEXT NOT NULL REFERENCES accounts (id),
	year INTEGER NOT NULL REFERENCES fiscal_years (year),
	amount_cents INTEGER NOT NULL CHECK (amount_cents BETWEEN -100000000000 AND 100000000000),
	source TEXT NOT NULL CHECK (source IN ('MANUAL', 'CARRIED', 'IMPORT')),
	set_by_sub TEXT,
	set_at TEXT NOT NULL,
	PRIMARY KEY (account_id, year)
) STRICT;
CREATE INDEX opening_balances_set_by_sub ON opening_balances (set_by_sub) WHERE set_by_sub IS NOT NULL;

-- The audit log: no texts, amounts or names; only who, when, what and
-- which object. Later jobs add actions and details, so the columns take
-- any [A-Z_]{1,32} and Go checks the lists. The trigger against an early
-- DELETE is written at every start from retention.AuditYears
-- (store.ensureAuditTrigger).
CREATE TABLE audit_log (
	id TEXT PRIMARY KEY CHECK (length(id) = 36),
	at TEXT NOT NULL,
	sub TEXT,
	action TEXT NOT NULL CHECK (length(action) BETWEEN 1 AND 32 AND action NOT GLOB '*[^A-Z_]*'),
	object_id TEXT NOT NULL CHECK (length(object_id) BETWEEN 1 AND 64),
	detail TEXT NOT NULL CHECK (length(detail) BETWEEN 1 AND 32 AND detail NOT GLOB '*[^A-Z_]*')
) STRICT;
CREATE INDEX audit_log_at ON audit_log (at);
CREATE INDEX audit_log_sub ON audit_log (sub) WHERE sub IS NOT NULL;

CREATE TRIGGER audit_log_immutable BEFORE UPDATE ON audit_log
BEGIN
	SELECT RAISE(ABORT, 'audit_log is immutable');
END;
