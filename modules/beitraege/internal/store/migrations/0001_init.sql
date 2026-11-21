-- B1a: settings, fee rates, reductions, reductions per member and payers
-- (docs/konzept-beitraege.md, section 4). Members are pseudonyms of the
-- core, fee types IDs of the core; neither has a foreign key, the module
-- checks them against the back channel when writing.

CREATE TABLE settings (
	id INTEGER PRIMARY KEY CHECK (id = 1),
	proration TEXT NOT NULL CHECK (proration IN ('FULL', 'MONTHS', 'NEXT')),
	lead_days INTEGER NOT NULL CHECK (lead_days BETWEEN 1 AND 10),
	prenotice_days INTEGER NOT NULL CHECK (prenotice_days BETWEEN 1 AND 60),
	mandate_prefix TEXT CHECK (mandate_prefix IS NULL OR (length(mandate_prefix) BETWEEN 1 AND 10 AND mandate_prefix NOT GLOB '*[^A-Z0-9]*'))
) STRICT;

CREATE TABLE fee_rates (
	id TEXT PRIMARY KEY,
	fee_type_id TEXT NOT NULL CHECK (length(fee_type_id) BETWEEN 1 AND 64),
	valid_from TEXT NOT NULL CHECK (valid_from GLOB '[0-9][0-9][0-9][0-9]-[01][0-9]-01'),
	amount_cents INTEGER NOT NULL CHECK (amount_cents BETWEEN 0 AND 10000000),
	period_kind TEXT NOT NULL CHECK (period_kind IN ('YEAR', 'HALF', 'QUARTER', 'MONTH')),
	due_offset_days INTEGER NOT NULL CHECK (due_offset_days >= 0 AND due_offset_days <= CASE period_kind
		WHEN 'MONTH' THEN 27 WHEN 'QUARTER' THEN 89 WHEN 'HALF' THEN 180 ELSE 364 END),
	UNIQUE (fee_type_id, valid_from)
) STRICT;

CREATE TABLE reductions (
	id TEXT PRIMARY KEY,
	name TEXT NOT NULL CHECK (length(name) BETWEEN 1 AND 64),
	kind TEXT NOT NULL CHECK (kind IN ('PERCENT', 'FIXED')),
	value INTEGER NOT NULL CHECK ((kind = 'PERCENT' AND value BETWEEN 1 AND 100) OR (kind = 'FIXED' AND value BETWEEN 1 AND 10000000)),
	needs_proof INTEGER NOT NULL CHECK (needs_proof IN (0, 1))
) STRICT;

CREATE TABLE member_reductions (
	id TEXT PRIMARY KEY,
	member TEXT NOT NULL CHECK (length(member) BETWEEN 1 AND 64),
	reduction_id TEXT NOT NULL REFERENCES reductions (id) ON DELETE RESTRICT,
	valid_from TEXT NOT NULL,
	valid_to TEXT CHECK (valid_to IS NULL OR valid_to >= valid_from),
	-- Only the day the proof was checked, never the proof itself.
	proof_checked_on TEXT
) STRICT;
CREATE INDEX member_reductions_member ON member_reductions (member, valid_from);
CREATE INDEX member_reductions_reduction ON member_reductions (reduction_id);

-- payers.mandate_id comes with B2a.
CREATE TABLE payers (
	member TEXT PRIMARY KEY CHECK (length(member) BETWEEN 1 AND 64),
	payer_member TEXT CHECK (payer_member IS NULL OR (length(payer_member) BETWEEN 1 AND 64 AND payer_member <> member)),
	method TEXT NOT NULL CHECK (method IN ('DEBIT', 'TRANSFER')),
	updated_by_sub TEXT
) STRICT;
CREATE INDEX payers_payer_member ON payers (payer_member) WHERE payer_member IS NOT NULL;
CREATE INDEX payers_updated_by_sub ON payers (updated_by_sub) WHERE updated_by_sub IS NOT NULL;
