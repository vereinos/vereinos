-- Details of the controller for the record of processing activities
-- (Art. 30(1)(a) GDPR, docs/datenschutz/verzeichnis.md): address,
-- representation (board under § 26 BGB), contact and data protection
-- officer. Its own table, not columns of club: GET /api/v1/club is public,
-- and these details name persons. Purpose and retention are the record
-- "controller" in core/internal/records; a change overwrites the old values.
-- An empty text means "not given yet".

-- Exactly one row, created here, like club.
CREATE TABLE privacy_controller (
	id             INTEGER PRIMARY KEY CHECK (id = 1),
	address        TEXT NOT NULL DEFAULT '' CHECK (length(address) <= 300),
	representation TEXT NOT NULL DEFAULT '' CHECK (length(representation) <= 300),
	contact        TEXT NOT NULL DEFAULT '' CHECK (length(contact) <= 200),
	-- NULL: not given yet; 0: no officer designated; 1: designated.
	dpo_appointed  INTEGER NULL CHECK (dpo_appointed IS NULL OR dpo_appointed IN (0, 1)),
	-- Only set while an officer is designated.
	dpo_contact    TEXT NOT NULL DEFAULT '' CHECK (length(dpo_contact) <= 300
		AND (coalesce(dpo_appointed, 0) = 1 OR dpo_contact = '')),
	updated_at     TEXT NOT NULL CHECK (updated_at GLOB '[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]T*Z')
) STRICT;

INSERT INTO privacy_controller (id, updated_at) VALUES (1, strftime('%Y-%m-%dT%H:%M:%SZ', 'now'));

-- The row is never removed; the service only updates it.
CREATE TRIGGER privacy_controller_no_delete
BEFORE DELETE ON privacy_controller
BEGIN
	SELECT RAISE(ABORT, 'the privacy_controller row cannot be deleted');
END;
