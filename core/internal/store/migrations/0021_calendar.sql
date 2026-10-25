-- Calendar (package core/internal/calendar, docs/kalender.md): the events
-- modules report and the secret iCal links of the accounts. Purpose and
-- retention are described in docs/datenschutz/kalender.md.

CREATE TABLE calendar_events (
	-- Random UUIDv4, the ID in the API and the UID in iCal. It stays when
	-- the module replaces the event under the same key.
	id         TEXT PRIMARY KEY CHECK (length(id) = 36),
	-- ID of the module that reported the event.
	source     TEXT NOT NULL CHECK (length(source) BETWEEN 2 AND 32),
	-- Key of the module (sdk/calendar.md); holds no personal data.
	key        TEXT NOT NULL CHECK (length(key) BETWEEN 1 AND 128
		AND key NOT GLOB '*[^A-Za-z0-9._-]*'),
	-- Texts by language (JSON object, e.g. {"de": "…", "en": "…"}).
	title      TEXT NOT NULL CHECK (json_valid(title) AND json_type(title) = 'object'),
	-- Like title; NULL without a text.
	text       TEXT CHECK (text IS NULL OR (json_valid(text) AND json_type(text) = 'object')),
	-- Where it takes place, '' for none.
	location   TEXT NOT NULL CHECK (length(location) <= 200),
	-- A core path or the address of the module; '' for none.
	url        TEXT NOT NULL CHECK (length(url) <= 2048),
	all_day    INTEGER NOT NULL CHECK (all_day IN (0, 1)),
	-- Timed events: start and end (RFC 3339, UTC). NULL for all-day events.
	starts_at  TEXT CHECK (starts_at IS NULL OR starts_at GLOB '[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]T*Z'),
	ends_at    TEXT CHECK (ends_at IS NULL OR ends_at GLOB '[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]T*Z'),
	-- All-day events: first day and the day after the last (exclusive, as
	-- in RFC 5545), YYYY-MM-DD. NULL for timed events.
	start_date TEXT CHECK (start_date IS NULL OR start_date GLOB '[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]'),
	end_date   TEXT CHECK (end_date IS NULL OR end_date GLOB '[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]'),
	-- Who sees it, checked when reading: one account, the holders of a
	-- role, or every account that may see the module.
	audience   TEXT NOT NULL CHECK (audience IN ('account', 'role', 'all')),
	-- The account of audience 'account'; the event goes with the account.
	account_id TEXT REFERENCES accounts (id) ON DELETE CASCADE,
	-- The role of audience 'role'; it need not exist (yet).
	role_id    TEXT CHECK (role_id IS NULL OR length(role_id) BETWEEN 2 AND 32),
	-- Last PUT (RFC 3339, UTC); DTSTAMP in iCal.
	updated_at TEXT NOT NULL CHECK (updated_at GLOB '[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]T*Z'),
	UNIQUE (source, key),
	CHECK ((all_day = 0 AND starts_at IS NOT NULL AND ends_at IS NOT NULL AND start_date IS NULL AND end_date IS NULL AND ends_at > starts_at)
		OR (all_day = 1 AND starts_at IS NULL AND ends_at IS NULL AND start_date IS NOT NULL AND end_date IS NOT NULL AND end_date > start_date)),
	CHECK ((audience = 'account' AND account_id IS NOT NULL AND role_id IS NULL)
		OR (audience = 'role' AND role_id IS NOT NULL AND account_id IS NULL)
		OR (audience = 'all' AND account_id IS NULL AND role_id IS NULL))
) STRICT;

-- Reading a window, and the purge by end.
CREATE INDEX calendar_events_timed ON calendar_events (starts_at) WHERE all_day = 0;
CREATE INDEX calendar_events_all_day ON calendar_events (start_date) WHERE all_day = 1;
CREATE INDEX calendar_events_ends_at ON calendar_events (ends_at) WHERE all_day = 0;
CREATE INDEX calendar_events_end_date ON calendar_events (end_date) WHERE all_day = 1;
-- The cascade with the account.
CREATE INDEX calendar_events_account ON calendar_events (account_id) WHERE account_id IS NOT NULL;

CREATE TABLE calendar_feeds (
	-- One secret link per account; gone with the account.
	account_id TEXT PRIMARY KEY REFERENCES accounts (id) ON DELETE CASCADE,
	-- SHA-256 of the token; the token itself is never stored.
	token_hash BLOB NOT NULL UNIQUE CHECK (length(token_hash) = 32),
	-- When the link was made (RFC 3339, UTC).
	created_at TEXT NOT NULL CHECK (created_at GLOB '[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]T*Z')
) STRICT;
