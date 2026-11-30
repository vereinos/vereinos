-- F4d-i: four eyes, optional (docs/finanzen-verfahren.md, section 15).
-- With settings.four_eyes = 1 a reversal takes effect only when another
-- account confirms exactly the content it was requested with. The states,
-- checks and triggers are those of year_reopenings; F4d-ii adds further
-- actions.

ALTER TABLE settings ADD COLUMN four_eyes INTEGER NOT NULL DEFAULT 0 CHECK (four_eyes IN (0, 1));

CREATE TABLE approvals (
	id TEXT PRIMARY KEY CHECK (length(id) = 36),
	action TEXT NOT NULL CHECK (action IN ('REVERSE')),
	-- The object the action works on: for REVERSE the entry (of a
	-- transfer its TRANSFER_OUT half), as entry_id in the payload.
	object_id TEXT NOT NULL CHECK (length(object_id) = 36),
	-- The content to confirm, canonical JSON; the effect uses nothing
	-- else.
	payload TEXT NOT NULL CHECK (json_valid(payload) AND length(payload) <= 4096
		AND json_extract(payload, '$.action') IS action AND json_extract(payload, '$.entry_id') IS object_id),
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
