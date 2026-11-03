-- A tombstone per inspection deleted with a command id of the client, so
-- that the repeat of a delete sent from the offline queue is told apart
-- from a delete by someone else. Only identifiers and a time: no subject,
-- no content. Purged after 30 days (queue entries live at most 14) and
-- with the apiary.
CREATE TABLE inspection_deletions (
    inspection_id TEXT PRIMARY KEY,
    command_id TEXT NOT NULL,
    apiary_id TEXT NOT NULL REFERENCES apiaries(id) ON DELETE CASCADE,
    deleted_at TEXT NOT NULL
);

-- The purge selects by age.
CREATE INDEX inspection_deletions_deleted_at ON inspection_deletions (deleted_at);
