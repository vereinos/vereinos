-- Chat, part 3c: search in the own conversations.
--
-- An FTS5 index with external content: the text stays in messages only,
-- messages_fts holds the tokens (a derived copy). The triggers keep it in
-- step with messages in the same transaction, so deleting by the person
-- (body = ''), editing, erasure (UPDATE … body = ''), the retention
-- (DELETE) and cascades from conversations reach the index without any
-- Go code thinking of it. Only rows with a non-empty body are in the
-- index; a delete command must carry exactly the text that was indexed,
-- so both sides check body <> ''. columnsize = 0: the token counts per
-- row serve only bm25, and the search sorts by time; without them the
-- index is a fifth smaller (README, section Suche).
CREATE VIRTUAL TABLE messages_fts USING fts5 (
	body,
	content = 'messages',
	content_rowid = 'id',
	tokenize = 'unicode61 remove_diacritics 2',
	columnsize = 0
);

-- Deleted entries vanish from the index pages at once, not only at the
-- next merge; together with secure_delete(1) of the database.
INSERT INTO messages_fts (messages_fts, rank) VALUES ('secure-delete', 1);

CREATE TRIGGER messages_fts_insert AFTER INSERT ON messages WHEN new.body <> '' BEGIN
	INSERT INTO messages_fts (rowid, body) VALUES (new.id, new.body);
END;

CREATE TRIGGER messages_fts_delete AFTER DELETE ON messages WHEN old.body <> '' BEGIN
	INSERT INTO messages_fts (messages_fts, rowid, body) VALUES ('delete', old.id, old.body);
END;

CREATE TRIGGER messages_fts_update AFTER UPDATE OF body ON messages BEGIN
	INSERT INTO messages_fts (messages_fts, rowid, body) SELECT 'delete', old.id, old.body WHERE old.body <> '';
	INSERT INTO messages_fts (rowid, body) SELECT new.id, new.body WHERE new.body <> '';
END;

-- The messages already there. Not 'rebuild': it would index the empty
-- bodies too, and their later deletion (skipped by the triggers) would
-- leave rows behind.
INSERT INTO messages_fts (rowid, body) SELECT id, body FROM messages WHERE body <> '';
