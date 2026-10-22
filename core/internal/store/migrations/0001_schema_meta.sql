-- Version bookkeeping for all later migrations. The runner creates this
-- table itself before reading the version; this file documents it and
-- reserves version 1.
CREATE TABLE IF NOT EXISTS schema_migrations (
	version    INTEGER PRIMARY KEY,
	name       TEXT NOT NULL,
	checksum   TEXT NOT NULL,
	applied_at TEXT NOT NULL
) STRICT;
