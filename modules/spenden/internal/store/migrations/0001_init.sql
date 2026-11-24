-- S1a: club data, notices of the tax office and the audit log
-- (docs/konzept-spenden.md, section 6). Every text column is checked here
-- as well as in Go; days are ISO dates, times RFC 3339 in UTC.

-- One row for the club. Name, address and tax office stay NULL until the
-- first PUT /api/settings; the row itself is written earlier by the key
-- check. notify_role NULL is the default role vorstand.
CREATE TABLE settings (
	id INTEGER PRIMARY KEY CHECK (id = 1),
	club_name TEXT CHECK (club_name IS NULL OR length(club_name) BETWEEN 1 AND 200),
	club_address TEXT CHECK (club_address IS NULL OR (json_valid(club_address) AND json_type(club_address) = 'object')),
	tax_office TEXT CHECK (tax_office IS NULL OR length(tax_office) BETWEEN 1 AND 100),
	tax_number TEXT CHECK (tax_number IS NULL OR length(tax_number) BETWEEN 1 AND 30),
	signer_name TEXT CHECK (signer_name IS NULL OR length(signer_name) BETWEEN 1 AND 100),
	notify_role TEXT CHECK (notify_role IS NULL OR (length(notify_role) BETWEEN 2 AND 32 AND notify_role GLOB '[a-z]*' AND notify_role NOT GLOB '*[^a-z0-9-]*')),
	-- The key of the last notification sent (spenden-exemption-<state>-<day>).
	notice_key TEXT CHECK (notice_key IS NULL OR length(notice_key) BETWEEN 1 AND 128),
	key_check TEXT CHECK (key_check IS NULL OR length(key_check) = 64),
	-- The restore marker last confirmed (S2a writes it).
	restore_ack TEXT,
	updated_by_sub TEXT,
	updated_at TEXT
) STRICT;
CREATE INDEX settings_updated_by_sub ON settings (updated_by_sub) WHERE updated_by_sub IS NOT NULL;

CREATE TABLE exemptions (
	id TEXT PRIMARY KEY CHECK (length(id) = 36),
	kind TEXT NOT NULL CHECK (kind IN ('FREISTELLUNG', 'ANLAGE_KST', 'FESTSTELLUNG_60A')),
	office TEXT NOT NULL CHECK (length(office) BETWEEN 1 AND 100),
	issued_on TEXT NOT NULL CHECK (issued_on GLOB '[0-9][0-9][0-9][0-9]-[01][0-9]-[0-3][0-9]' AND date(issued_on) = issued_on),
	-- The last year assessed; never after the year of the notice.
	period_to INTEGER CHECK (period_to IS NULL OR period_to BETWEEN 1900 AND CAST(substr(issued_on, 1, 4) AS INTEGER)),
	purposes TEXT NOT NULL CHECK (json_valid(purposes) AND json_type(purposes) = 'array' AND json_array_length(purposes) BETWEEN 1 AND 20),
	created_by_sub TEXT,
	created_at TEXT NOT NULL
) STRICT;
CREATE INDEX exemptions_created_by_sub ON exemptions (created_by_sub) WHERE created_by_sub IS NOT NULL;

-- The audit log: no contents, only who, when, what and which object. The
-- trigger against an early DELETE is written at every start from
-- retention.AuditYears (store.ensureAuditTrigger).
CREATE TABLE audit (
	id TEXT PRIMARY KEY,
	at TEXT NOT NULL,
	sub TEXT,
	action TEXT NOT NULL CHECK (length(action) BETWEEN 1 AND 32 AND action NOT GLOB '*[^A-Z_]*'),
	object_id TEXT NOT NULL CHECK (length(object_id) BETWEEN 1 AND 64),
	detail TEXT CHECK (detail IS NULL OR (length(detail) BETWEEN 1 AND 64 AND detail NOT GLOB '*[^A-Z_]*'))
) STRICT;
CREATE INDEX audit_at ON audit (at);
CREATE INDEX audit_sub ON audit (sub) WHERE sub IS NOT NULL;

CREATE TRIGGER audit_immutable BEFORE UPDATE ON audit
BEGIN
	SELECT RAISE(ABORT, 'audit is immutable');
END;
