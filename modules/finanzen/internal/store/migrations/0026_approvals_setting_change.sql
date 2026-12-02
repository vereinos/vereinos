-- F4d-ix: four eyes for the role for notifications (docs/finanzen-
-- verfahren.md section 16). SQLite cannot change the CHECK of
-- approvals.action, so the table is rebuilt with every row as it is (the
-- pattern of 0018, 0021, 0023 and 0025). New: the action SETTING_CHANGE
-- (object_id the name of the setting, as $.field of the payload; for now
-- only notify_role, $.before and $.after a role or null). Every other
-- column, CHECK, index and trigger stays word for word as in 0025.
DROP TRIGGER approvals_insert;
DROP TRIGGER approvals_immutable;
DROP TRIGGER approvals_retained;

CREATE TABLE approvals_new (
	id TEXT PRIMARY KEY CHECK (length(id) = 36),
	action TEXT NOT NULL CHECK (action IN ('REVERSE', 'FOUR_EYES_OFF', 'CLOSE_YEAR', 'OPEN_CASH_BOX', 'CLOSE_CASH_BOX', 'ACCOUNT_CHANGE', 'COUNT_DIFFERENCE', 'SETTING_CHANGE')),
	-- The object the action works on: for REVERSE the entry (of a
	-- transfer its TRANSFER_OUT half), as entry_id in the payload; for
	-- FOUR_EYES_OFF the settings; for CLOSE_YEAR the year, as year in the
	-- payload; for OPEN_CASH_BOX the code of the new account (the pattern
	-- of accounts.code), as code; for CLOSE_CASH_BOX the account, as
	-- account_id; for ACCOUNT_CHANGE the code of the account, as code; for
	-- COUNT_DIFFERENCE the cash box counted, as account_id; for
	-- SETTING_CHANGE the name of the setting, as field.
	object_id TEXT NOT NULL CHECK (CASE action
		WHEN 'REVERSE' THEN length(object_id) = 36
		WHEN 'FOUR_EYES_OFF' THEN object_id = 'settings'
		WHEN 'CLOSE_YEAR' THEN length(object_id) = 4 AND object_id NOT GLOB '*[^0-9]*'
		WHEN 'OPEN_CASH_BOX' THEN length(object_id) BETWEEN 1 AND 5 AND object_id GLOB '[A-Z]*' AND object_id NOT GLOB '*[^A-Z0-9]*'
		WHEN 'ACCOUNT_CHANGE' THEN length(object_id) BETWEEN 1 AND 5 AND object_id GLOB '[A-Z]*' AND object_id NOT GLOB '*[^A-Z0-9]*'
		WHEN 'COUNT_DIFFERENCE' THEN length(object_id) = 36
		WHEN 'SETTING_CHANGE' THEN object_id IN ('notify_role')
		ELSE length(object_id) = 36 END),
	-- The content to confirm, canonical JSON; the effect uses nothing
	-- else.
	payload TEXT NOT NULL CHECK (json_valid(payload) AND length(payload) <= 16384
		AND json_extract(payload, '$.action') IS action
		AND CASE action
			WHEN 'REVERSE' THEN json_extract(payload, '$.entry_id') IS object_id
			WHEN 'FOUR_EYES_OFF' THEN payload = '{"action":"FOUR_EYES_OFF"}'
			WHEN 'CLOSE_YEAR' THEN json_type(payload, '$.year') = 'integer' AND CAST(json_extract(payload, '$.year') AS TEXT) IS object_id
			WHEN 'OPEN_CASH_BOX' THEN json_type(payload, '$.code') = 'text' AND json_extract(payload, '$.code') IS object_id
			WHEN 'ACCOUNT_CHANGE' THEN json_type(payload, '$.code') = 'text' AND json_extract(payload, '$.code') IS object_id
				AND json_type(payload, '$.field') IS 'text'
				AND json_extract(payload, '$.field') IN ('CREATE', 'ACTIVE', 'CASH_MODE', 'SUB_CASH', 'OPENING')
			WHEN 'COUNT_DIFFERENCE' THEN json_type(payload, '$.account_id') = 'text' AND json_extract(payload, '$.account_id') IS object_id
				AND json_type(payload, '$.counted_on') IS 'text' AND date(json_extract(payload, '$.counted_on')) IS json_extract(payload, '$.counted_on')
			WHEN 'SETTING_CHANGE' THEN json_type(payload, '$.field') IS 'text' AND json_extract(payload, '$.field') IS object_id
				AND coalesce(json_type(payload, '$.before'), '') IN ('null', 'text') AND coalesce(json_type(payload, '$.after'), '') IN ('null', 'text')
			ELSE json_type(payload, '$.account_id') = 'text' AND json_extract(payload, '$.account_id') IS object_id END),
	payload_sha256 TEXT NOT NULL CHECK (length(payload_sha256) = 64 AND payload_sha256 NOT GLOB '*[^0-9a-f]*'),
	requested_by_sub TEXT,
	requested_at TEXT NOT NULL,
	expires_at TEXT NOT NULL,
	state TEXT NOT NULL CHECK (state IN ('PENDING', 'CONFIRMED', 'DECLINED', 'WITHDRAWN', 'EXPIRED')),
	decided_by_sub TEXT,
	decided_at TEXT,
	-- One year after the request, whatever the decision.
	retain_until TEXT NOT NULL CHECK (date(retain_until) IS retain_until),
	CHECK ((state = 'PENDING') = (decided_at IS NULL)),
	-- The second person, behind 403 same_person in Go.
	CHECK (state <> 'CONFIRMED' OR decided_by_sub <> requested_by_sub)
) STRICT;

INSERT INTO approvals_new (id, action, object_id, payload, payload_sha256, requested_by_sub, requested_at, expires_at, state, decided_by_sub,
		decided_at, retain_until)
	SELECT id, action, object_id, payload, payload_sha256, requested_by_sub, requested_at, expires_at, state, decided_by_sub,
		decided_at, retain_until FROM approvals;

DROP TABLE approvals;
ALTER TABLE approvals_new RENAME TO approvals;

CREATE UNIQUE INDEX approvals_pending ON approvals (action, object_id) WHERE state = 'PENDING';
CREATE INDEX approvals_state ON approvals (state, expires_at);
CREATE INDEX approvals_requested_by_sub ON approvals (requested_by_sub) WHERE requested_by_sub IS NOT NULL;
CREATE INDEX approvals_decided_by_sub ON approvals (decided_by_sub) WHERE decided_by_sub IS NOT NULL;

-- An approval starts PENDING, without a decision.
CREATE TRIGGER approvals_insert BEFORE INSERT ON approvals
WHEN NEW.state <> 'PENDING' OR NEW.decided_by_sub IS NOT NULL
BEGIN
	SELECT RAISE(ABORT, 'an approval starts pending');
END;

-- An approval changes once, from PENDING to a decision, together with
-- decided_at (and decided_by_sub); a confirmation needs both subs.
-- Otherwise only a *_sub may be cleared (/vos/erase).
CREATE TRIGGER approvals_immutable BEFORE UPDATE ON approvals
WHEN NEW.id IS NOT OLD.id OR NEW.action IS NOT OLD.action OR NEW.object_id IS NOT OLD.object_id OR NEW.payload IS NOT OLD.payload
	OR NEW.payload_sha256 IS NOT OLD.payload_sha256 OR NEW.requested_at IS NOT OLD.requested_at OR NEW.expires_at IS NOT OLD.expires_at
	OR NEW.retain_until IS NOT OLD.retain_until
	OR (NEW.requested_by_sub IS NOT OLD.requested_by_sub AND NEW.requested_by_sub IS NOT NULL)
	OR (NOT (OLD.state = 'PENDING' AND NEW.state <> 'PENDING' AND NEW.decided_at IS NOT NULL)
		AND (NEW.state IS NOT OLD.state OR NEW.decided_at IS NOT OLD.decided_at
			OR (NEW.decided_by_sub IS NOT OLD.decided_by_sub AND NEW.decided_by_sub IS NOT NULL)))
	OR (OLD.state = 'PENDING' AND NEW.state = 'CONFIRMED' AND (NEW.decided_by_sub IS NULL OR NEW.requested_by_sub IS NULL))
BEGIN
	SELECT RAISE(ABORT, 'approvals are immutable');
END;

CREATE TRIGGER approvals_retained BEFORE DELETE ON approvals
WHEN OLD.retain_until >= date('now')
BEGIN
	SELECT RAISE(ABORT, 'approval is retained');
END;
