-- F4b: the audit of a closed fiscal year by its auditors
-- (docs/finanzen-verfahren.md, section 13). An auditor opens a draft with
-- the facts of the audit page (snapshot) and a random sample; every
-- auditor signs it in person; the last signature writes the audit note
-- (audits). Kept like the entries of the year, until retain_until.
CREATE TABLE audit_drafts (
	id TEXT PRIMARY KEY CHECK (length(id) = 36),
	year INTEGER NOT NULL REFERENCES fiscal_years (year),
	-- The last closing of the year when the draft was opened.
	closing_id TEXT NOT NULL REFERENCES year_closings (id),
	created_by_sub TEXT,
	created_at TEXT NOT NULL,
	audited_on TEXT NOT NULL CHECK (date(audited_on) IS audited_on),
	result TEXT NOT NULL CHECK (result IN ('CLEAN', 'FINDINGS')),
	findings TEXT CHECK (findings IS NULL OR length(findings) BETWEEN 1 AND 2000),
	discharge TEXT NOT NULL CHECK (discharge IN ('YES', 'NO', 'NONE')),
	auditors_expected INTEGER NOT NULL CHECK (auditors_expected BETWEEN 1 AND 3),
	-- The facts of the audit page (store.AuditFacts) as JSON and its hash.
	snapshot TEXT NOT NULL CHECK (length(CAST(snapshot AS BLOB)) BETWEEN 2 AND 4194304 AND json_valid(snapshot)),
	snapshot_sha256 TEXT NOT NULL CHECK (length(snapshot_sha256) = 64 AND snapshot_sha256 NOT GLOB '*[^0-9a-f]*'),
	-- [{"account_id", "number"}, ...]
	sample TEXT NOT NULL CHECK (length(sample) BETWEEN 2 AND 16384 AND json_valid(sample) AND json_type(sample) = 'array'),
	state TEXT NOT NULL CHECK (state IN ('OPEN', 'SIGNED', 'DISCARDED')),
	retain_until TEXT NOT NULL CHECK (date(retain_until) IS retain_until),
	CHECK ((result = 'FINDINGS') = (findings IS NOT NULL))
) STRICT;
CREATE UNIQUE INDEX audit_drafts_open ON audit_drafts (year) WHERE state = 'OPEN';
CREATE INDEX audit_drafts_year ON audit_drafts (year);
CREATE INDEX audit_drafts_created_by_sub ON audit_drafts (created_by_sub) WHERE created_by_sub IS NOT NULL;

-- display_name is typed by the auditor when signing; held_rights are the
-- rights of finanzen.buchen, finanzen.abschliessen, finanzen.bestaetigen
-- and finanzen.einrichten the session held.
CREATE TABLE audit_signatures (
	audit_draft_id TEXT NOT NULL REFERENCES audit_drafts (id),
	sub TEXT NOT NULL CHECK (length(sub) BETWEEN 1 AND 256),
	display_name TEXT NOT NULL CHECK (length(display_name) BETWEEN 1 AND 80),
	held_rights TEXT NOT NULL CHECK (length(held_rights) BETWEEN 2 AND 1024 AND json_valid(held_rights) AND json_type(held_rights) = 'array'),
	signed_at TEXT NOT NULL,
	PRIMARY KEY (audit_draft_id, sub)
) STRICT, WITHOUT ROWID;
CREATE INDEX audit_signatures_sub ON audit_signatures (sub);

-- The audit note: one per year, never changed. auditors is
-- [{"display_name", "held_rights", "signed_at"}, ...] without sub.
CREATE TABLE audits (
	id TEXT PRIMARY KEY CHECK (length(id) = 36),
	year INTEGER NOT NULL UNIQUE REFERENCES fiscal_years (year),
	audit_draft_id TEXT NOT NULL UNIQUE REFERENCES audit_drafts (id),
	audited_on TEXT NOT NULL CHECK (date(audited_on) IS audited_on),
	auditors TEXT NOT NULL CHECK (length(auditors) BETWEEN 2 AND 4096 AND json_valid(auditors) AND json_type(auditors) = 'array'),
	result TEXT NOT NULL CHECK (result IN ('CLEAN', 'FINDINGS')),
	findings TEXT CHECK (findings IS NULL OR length(findings) BETWEEN 1 AND 2000),
	discharge TEXT NOT NULL CHECK (discharge IN ('YES', 'NO', 'NONE')),
	snapshot_sha256 TEXT NOT NULL CHECK (length(snapshot_sha256) = 64 AND snapshot_sha256 NOT GLOB '*[^0-9a-f]*'),
	chain_head TEXT NOT NULL CHECK (length(chain_head) = 64 AND chain_head NOT GLOB '*[^0-9a-f]*'),
	closing_id TEXT NOT NULL REFERENCES year_closings (id),
	created_at TEXT NOT NULL,
	retain_until TEXT NOT NULL CHECK (date(retain_until) IS retain_until),
	CHECK ((result = 'FINDINGS') = (findings IS NOT NULL))
) STRICT;

-- A draft changes only its state, away from OPEN, and created_by_sub may
-- be cleared (/vos/erase).
CREATE TRIGGER audit_drafts_immutable BEFORE UPDATE ON audit_drafts
WHEN NEW.id IS NOT OLD.id OR NEW.year IS NOT OLD.year OR NEW.closing_id IS NOT OLD.closing_id OR NEW.created_at IS NOT OLD.created_at
	OR NEW.audited_on IS NOT OLD.audited_on OR NEW.result IS NOT OLD.result OR NEW.findings IS NOT OLD.findings
	OR NEW.discharge IS NOT OLD.discharge OR NEW.auditors_expected IS NOT OLD.auditors_expected OR NEW.snapshot IS NOT OLD.snapshot
	OR NEW.snapshot_sha256 IS NOT OLD.snapshot_sha256 OR NEW.sample IS NOT OLD.sample OR NEW.retain_until IS NOT OLD.retain_until
	OR (NEW.state IS NOT OLD.state AND OLD.state <> 'OPEN')
	OR (NEW.created_by_sub IS NOT OLD.created_by_sub AND NEW.created_by_sub IS NOT NULL)
BEGIN
	SELECT RAISE(ABORT, 'audit drafts are immutable');
END;

-- Second line behind Go: a new draft only OPEN, on a closed year without
-- an audit note.
CREATE TRIGGER audit_drafts_insert BEFORE INSERT ON audit_drafts
WHEN NEW.state <> 'OPEN' OR (SELECT state FROM fiscal_years WHERE year = NEW.year) IS NOT 'CLOSED'
	OR EXISTS (SELECT 1 FROM audits WHERE year = NEW.year)
BEGIN
	SELECT RAISE(ABORT, 'no audit draft for this year');
END;

CREATE TRIGGER audit_drafts_retained BEFORE DELETE ON audit_drafts
WHEN OLD.retain_until >= date('now')
BEGIN
	SELECT RAISE(ABORT, 'audit draft is retained');
END;

CREATE TRIGGER audit_signatures_open BEFORE INSERT ON audit_signatures
WHEN (SELECT state FROM audit_drafts WHERE id = NEW.audit_draft_id) IS NOT 'OPEN'
BEGIN
	SELECT RAISE(ABORT, 'the audit draft is not open');
END;

CREATE TRIGGER audit_signatures_immutable BEFORE UPDATE ON audit_signatures
BEGIN
	SELECT RAISE(ABORT, 'audit signatures are immutable');
END;

CREATE TRIGGER audit_signatures_retained BEFORE DELETE ON audit_signatures
WHEN (SELECT retain_until FROM audit_drafts WHERE id = OLD.audit_draft_id) >= date('now')
BEGIN
	SELECT RAISE(ABORT, 'audit signature is retained');
END;

CREATE TRIGGER audits_immutable BEFORE UPDATE ON audits
BEGIN
	SELECT RAISE(ABORT, 'audits are immutable');
END;

CREATE TRIGGER audits_retained BEFORE DELETE ON audits
WHEN OLD.retain_until >= date('now')
BEGIN
	SELECT RAISE(ABORT, 'audit is retained');
END;
