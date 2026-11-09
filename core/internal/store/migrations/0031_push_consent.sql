-- Which version of the push dialog a device consented to, and when
-- (package core/internal/push, docs/datenschutz/push.md): the proof of
-- consent of Art. 7(1) GDPR. The core pushes only to devices with the
-- current version (push.ConsentVersion); the app asks the others again.

-- Version of the dialog text the device consented to; 0 is every device
-- switched on before the explicit consent, which gets no push any more.
ALTER TABLE push_subscriptions ADD COLUMN consent_version INTEGER NOT NULL DEFAULT 0 CHECK (consent_version >= 0);

-- Time of that consent (RFC 3339, UTC). ADD COLUMN needs a default for NOT
-- NULL and checks it against the existing rows, so the default is a valid
-- time; the core always sets the column, and a row that kept the default
-- would still have version 0 and get nothing. Rebuilding the table instead
-- would cascade the drop to push_queue.
ALTER TABLE push_subscriptions ADD COLUMN consent_at TEXT NOT NULL DEFAULT '1970-01-01T00:00:00Z'
	CHECK (consent_at GLOB '[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]T*Z');

-- Before this migration a device counted as consenting when it was
-- switched on.
UPDATE push_subscriptions SET consent_at = created_at;
