-- Chat, part 3b-i: notifications through the core, without text.

-- muted: the member hears nothing of this conversation (the unread count
-- stays). notified_at: when the member was last told of a new message
-- here (RFC 3339 UTC), NULL if never; at most one notice per 10 minutes.
-- Both go with the membership.
ALTER TABLE members ADD COLUMN muted INTEGER NOT NULL DEFAULT 0 CHECK (muted IN (0, 1));
ALTER TABLE members ADD COLUMN notified_at TEXT;
