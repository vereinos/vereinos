-- Chat, part 1. Rules in doc.go: STRICT tables, times as RFC 3339 in UTC
-- (fixed width, so they compare as text), forward only.

-- Accounts that signed in once. subject is the pairwise subject of the
-- core's sign-in; no names, no e-mail.
CREATE TABLE accounts (
	subject    TEXT PRIMARY KEY,
	first_seen TEXT NOT NULL,
	last_seen  TEXT NOT NULL
) STRICT;

CREATE INDEX accounts_last_seen ON accounts (last_seen);

-- AUTOINCREMENT keeps IDs of deleted rows from coming back, so clients
-- and read pointers never mistake a new row for an old one.
CREATE TABLE conversations (
	id          INTEGER PRIMARY KEY AUTOINCREMENT,
	kind        TEXT NOT NULL CHECK (kind IN ('direct', 'group')),
	name        TEXT NOT NULL DEFAULT '',
	description TEXT NOT NULL DEFAULT '',
	-- The two subjects of a direct conversation, sorted, joined by a
	-- line feed: at most one conversation per pair. NULL for groups and
	-- after one of the two was erased.
	direct_key  TEXT UNIQUE CHECK (direct_key IS NULL OR kind = 'direct'),
	created_at  TEXT NOT NULL
) STRICT;

CREATE INDEX conversations_created_at ON conversations (created_at);

CREATE TABLE members (
	conversation_id      INTEGER NOT NULL REFERENCES conversations (id) ON DELETE CASCADE,
	subject              TEXT NOT NULL REFERENCES accounts (subject),
	role                 TEXT NOT NULL CHECK (role IN ('lead', 'member')),
	last_read_message_id INTEGER NOT NULL DEFAULT 0,
	joined_at            TEXT NOT NULL,
	PRIMARY KEY (conversation_id, subject)
) STRICT;

CREATE INDEX members_subject ON members (subject);

CREATE TABLE messages (
	id              INTEGER PRIMARY KEY AUTOINCREMENT,
	conversation_id INTEGER NOT NULL REFERENCES conversations (id) ON DELETE CASCADE,
	-- NULL once the author was erased.
	author_subject  TEXT,
	-- Empty once deleted; the row stays as placeholder.
	body            TEXT NOT NULL,
	-- No foreign key: the message replied to may have expired.
	reply_to        INTEGER,
	edited_at       TEXT,
	deleted_at      TEXT,
	created_at      TEXT NOT NULL
) STRICT;

CREATE INDEX messages_conversation ON messages (conversation_id, id);
CREATE INDEX messages_author ON messages (author_subject) WHERE author_subject IS NOT NULL;
CREATE INDEX messages_created_at ON messages (created_at);

-- Browser sessions. Only the SHA-256 of the cookie value is stored.
CREATE TABLE sessions (
	token_hash TEXT PRIMARY KEY,
	subject    TEXT NOT NULL REFERENCES accounts (subject) ON DELETE CASCADE,
	created_at TEXT NOT NULL,
	expires_at TEXT NOT NULL
) STRICT;

CREATE INDEX sessions_subject ON sessions (subject);
CREATE INDEX sessions_expires_at ON sessions (expires_at);

-- Started sign-ins, usable once. state and the browser binding are stored
-- as SHA-256; nonce and code verifier are needed in clear.
CREATE TABLE login_states (
	state_hash    TEXT PRIMARY KEY,
	binding_hash  TEXT NOT NULL,
	nonce         TEXT NOT NULL,
	code_verifier TEXT NOT NULL,
	silent        INTEGER NOT NULL CHECK (silent IN (0, 1)),
	expires_at    TEXT NOT NULL
) STRICT;

CREATE INDEX login_states_expires_at ON login_states (expires_at);
