-- Chat, part 3a: files. The content lies in the volume under
-- files/<ab>/<sha256> (package files), once per content; the database
-- holds which contents exist (blobs) and who attached what (attachments).

-- One row per stored content. A row without reference in attachments is
-- removed together with its file (under the lock of package files).
CREATE TABLE blobs (
	sha256     TEXT PRIMARY KEY CHECK (length(sha256) = 64),
	size       INTEGER NOT NULL CHECK (size >= 0),
	created_at TEXT NOT NULL
) STRICT;

-- An upload, and once sent an attachment of a message. Until it is
-- complete sha256 is NULL and size the announced size, which the quota
-- reserves; until it is sent message_id is NULL. uploader_subject has no
-- foreign key: accounts may go while their attachments stay with the
-- message; erasing a person deletes the rows.
CREATE TABLE attachments (
	id               INTEGER PRIMARY KEY AUTOINCREMENT,
	conversation_id  INTEGER NOT NULL REFERENCES conversations (id) ON DELETE CASCADE,
	uploader_subject TEXT NOT NULL,
	message_id       INTEGER REFERENCES messages (id) ON DELETE CASCADE,
	name             TEXT NOT NULL,
	size             INTEGER NOT NULL CHECK (size >= 0),
	received         INTEGER NOT NULL DEFAULT 0 CHECK (received >= 0 AND received <= size),
	sha256           TEXT REFERENCES blobs (sha256),
	-- Media type detected from the content, without parameters.
	type             TEXT NOT NULL DEFAULT '',
	image            INTEGER NOT NULL DEFAULT 0 CHECK (image IN (0, 1)),
	thumb_sha256     TEXT REFERENCES blobs (sha256),
	-- Size of the preview image in pixels, read from its header, so the
	-- history can keep its place before it loads; 0 without preview.
	thumb_width      INTEGER NOT NULL DEFAULT 0 CHECK (thumb_width >= 0),
	thumb_height     INTEGER NOT NULL DEFAULT 0 CHECK (thumb_height >= 0),
	created_at       TEXT NOT NULL,
	CHECK (message_id IS NULL OR sha256 IS NOT NULL)
) STRICT;

CREATE INDEX attachments_message ON attachments (message_id) WHERE message_id IS NOT NULL;
CREATE INDEX attachments_conversation ON attachments (conversation_id);
CREATE INDEX attachments_uploader ON attachments (uploader_subject);
CREATE INDEX attachments_sha256 ON attachments (sha256) WHERE sha256 IS NOT NULL;
CREATE INDEX attachments_thumb ON attachments (thumb_sha256) WHERE thumb_sha256 IS NOT NULL;
CREATE INDEX attachments_unsent ON attachments (created_at) WHERE message_id IS NULL;
