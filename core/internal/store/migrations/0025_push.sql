-- Web push for notifications (package core/internal/push,
-- docs/benachrichtigungen.md#push): the VAPID key of the core, the push
-- subscriptions of the devices and what waits to be pushed. Purpose and
-- retention are described in docs/datenschutz/push.md.

CREATE TABLE push_vapid_keys (
	-- There is one key; a new one replaces it.
	id          INTEGER PRIMARY KEY CHECK (id = 1),
	-- Private P-256 key (32 bytes), encrypted with AES-256-GCM under a key
	-- derived from <data_dir>/core.key: 12-byte nonce, ciphertext, 16-byte
	-- tag. A copy of the database alone signs no VAPID token.
	private_enc BLOB NOT NULL CHECK (length(private_enc) = 60),
	-- Creation time (RFC 3339, UTC).
	created_at  TEXT NOT NULL CHECK (created_at GLOB '[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]T*Z')
) STRICT;

CREATE TABLE push_subscriptions (
	-- Random UUIDv4, the ID of the device in the API.
	id              TEXT NOT NULL PRIMARY KEY CHECK (length(id) = 36),
	-- The account the device pushes for; gone with the account.
	account_id      TEXT NOT NULL REFERENCES accounts (id) ON DELETE CASCADE,
	-- Push endpoint of the browser (https, port 443, a known push service).
	-- It identifies the device, so it is personal data; never logged and
	-- never shown.
	endpoint        TEXT NOT NULL UNIQUE CHECK (length(endpoint) BETWEEN 9 AND 2048),
	-- Public key of the browser (uncompressed P-256 point) and its auth
	-- secret (RFC 8291).
	p256dh          BLOB NOT NULL CHECK (length(p256dh) = 65),
	auth            BLOB NOT NULL CHECK (length(auth) = 16),
	-- Language of the device, for the title (e.g. "de").
	lang            TEXT NOT NULL CHECK (length(lang) BETWEEN 2 AND 35),
	-- Name of the device the browser offers, e.g. "Firefox auf Android".
	label           TEXT NOT NULL CHECK (length(label) <= 64),
	-- Times (RFC 3339, UTC): subscribed, last reported by the app (the
	-- purge deletes devices not seen for 180 days), last push accepted.
	created_at      TEXT NOT NULL CHECK (created_at GLOB '[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]T*Z'),
	last_seen_at    TEXT NOT NULL CHECK (last_seen_at GLOB '[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]T*Z'),
	last_success_at TEXT CHECK (last_success_at IS NULL OR last_success_at GLOB '[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]T*Z')
) STRICT;

-- The devices of an account, oldest first (at most 10).
CREATE INDEX push_subscriptions_account ON push_subscriptions (account_id, created_at);
-- The purge deletes devices by last_seen_at.
CREATE INDEX push_subscriptions_last_seen ON push_subscriptions (last_seen_at);

CREATE TABLE push_queue (
	id               INTEGER PRIMARY KEY,
	-- The notification to push; gone with it.
	notification_seq INTEGER NOT NULL REFERENCES notifications (seq) ON DELETE CASCADE,
	-- The device to push to; gone with it.
	subscription_id  TEXT NOT NULL REFERENCES push_subscriptions (id) ON DELETE CASCADE,
	-- Failed attempts so far and when the next one is due (RFC 3339, UTC).
	attempts         INTEGER NOT NULL DEFAULT 0 CHECK (attempts >= 0),
	next_at          TEXT NOT NULL CHECK (next_at GLOB '[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]T*Z'),
	-- Enqueued (RFC 3339, UTC); after 24 hours the push is dropped.
	created_at       TEXT NOT NULL CHECK (created_at GLOB '[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]T*Z'),
	UNIQUE (notification_seq, subscription_id)
) STRICT;

-- The sender takes the due entries.
CREATE INDEX push_queue_next_at ON push_queue (next_at);
-- Deleting a device deletes its entries.
CREATE INDEX push_queue_subscription ON push_queue (subscription_id);
-- The purge deletes by age.
CREATE INDEX push_queue_created_at ON push_queue (created_at);
