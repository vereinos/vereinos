-- Notifications to accounts (package core/internal/notify,
-- docs/benachrichtigungen.md): what the core or a module tells an account,
-- the idempotency keys of the senders and what an account does not want to
-- get. Purpose and retention are described in
-- docs/datenschutz/benachrichtigungen.md.

CREATE TABLE notifications (
	-- Order of arrival, for the list and for paging; never shown.
	seq        INTEGER PRIMARY KEY,
	-- Random UUIDv4, the ID in the API. Holds nothing about the account and
	-- says nothing about how many notifications others get.
	id         TEXT NOT NULL UNIQUE CHECK (length(id) = 36),
	-- The account the notification is for; gone with the account.
	account_id TEXT NOT NULL REFERENCES accounts (id) ON DELETE CASCADE,
	-- "core.<name>" or the ID of the sending module.
	source     TEXT NOT NULL CHECK (length(source) BETWEEN 2 AND 37),
	-- Kind of notification, declared by the module (provides.notifications).
	kind       TEXT NOT NULL CHECK (length(kind) BETWEEN 1 AND 64
		AND kind NOT GLOB '*[^a-z0-9.-]*'
		AND substr(kind, 1, 1) GLOB '[a-z0-9]'),
	importance TEXT NOT NULL CHECK (importance IN ('low', 'normal', 'high')),
	-- Texts by language (JSON object, e.g. {"de": "…", "en": "…"}).
	title      TEXT NOT NULL CHECK (json_valid(title) AND json_type(title) = 'object'),
	-- Like title; NULL without a text.
	text       TEXT CHECK (text IS NULL OR (json_valid(text) AND json_type(text) = 'object')),
	-- Where tapping leads: a core path or the address of the module; '' for none.
	url        TEXT NOT NULL CHECK (length(url) <= 2048),
	-- Arrival (RFC 3339, UTC); the daily purge deletes rows older than 90 days.
	created_at TEXT NOT NULL CHECK (created_at GLOB '[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]T*Z'),
	-- When the account read it (RFC 3339, UTC), NULL while unread.
	read_at    TEXT CHECK (read_at IS NULL OR read_at GLOB '[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]T*Z')
) STRICT;

-- The list of an account, newest first, and the limit of 500 per account.
CREATE INDEX notifications_account ON notifications (account_id, seq);
-- Unread count of the bell and the desk.
CREATE INDEX notifications_unread ON notifications (account_id, seq) WHERE read_at IS NULL;
-- The purge deletes by age.
CREATE INDEX notifications_created_at ON notifications (created_at);

CREATE TABLE notification_keys (
	-- Sender of the notification, as in notifications.source.
	source     TEXT NOT NULL CHECK (length(source) BETWEEN 2 AND 37),
	-- Idempotency key of the sender (1–128 printable ASCII characters). It
	-- must hold no personal data (sdk/notifications.md).
	key        TEXT NOT NULL CHECK (length(key) BETWEEN 1 AND 128),
	-- First use (RFC 3339, UTC); a key counts for 7 days, the purge deletes
	-- older ones.
	created_at TEXT NOT NULL CHECK (created_at GLOB '[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]T*Z'),
	PRIMARY KEY (source, key)
) STRICT;

CREATE INDEX notification_keys_created_at ON notification_keys (created_at);

CREATE TABLE notification_mutes (
	-- The account that does not want these notifications; gone with it.
	account_id TEXT NOT NULL REFERENCES accounts (id) ON DELETE CASCADE,
	-- Sender, as in notifications.source.
	source     TEXT NOT NULL CHECK (length(source) BETWEEN 2 AND 37),
	-- A kind of the sender, or '*' for all of its notifications.
	kind       TEXT NOT NULL CHECK (kind = '*' OR (length(kind) BETWEEN 1 AND 64
		AND kind NOT GLOB '*[^a-z0-9.-]*'
		AND substr(kind, 1, 1) GLOB '[a-z0-9]')),
	PRIMARY KEY (account_id, source, kind)
) STRICT;
