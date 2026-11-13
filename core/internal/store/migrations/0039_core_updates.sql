-- Updates of the core (package core/internal/coreupdate, docs/installation.md
-- "Update"): one row per request of a person, which vos-upgrade carries
-- out as root; the core takes its result.json over. No personal data: who
-- asked is in the audit log (core_update.request). Rows stay as the
-- history of the updates; they are small and few.

CREATE TABLE core_updates (
	id              TEXT PRIMARY KEY CHECK (length(id) = 16 AND id NOT GLOB '*[^0-9a-f]*'),
	-- '' only for a request vos-upgrade could not read.
	from_version    TEXT NOT NULL CHECK (from_version = '' OR length(from_version) BETWEEN 5 AND 16),
	to_version      TEXT NOT NULL CHECK (to_version = '' OR length(to_version) BETWEEN 5 AND 16),
	-- '' while the update runs.
	outcome         TEXT NOT NULL DEFAULT '' CHECK (outcome IN ('', 'updated', 'refused', 'rolled_back', 'rollback_failed')),
	code            TEXT NOT NULL DEFAULT '' CHECK (length(code) <= 32 AND code NOT GLOB '*[^a-z_]*'),
	step            TEXT NOT NULL DEFAULT '' CHECK (length(step) <= 32 AND step NOT GLOB '*[^a-z_]*'),
	-- Erasures a rollback queued again; -1 without rollback.
	replays         INTEGER NOT NULL DEFAULT -1 CHECK (replays >= -1),
	requested_at    TEXT NOT NULL CHECK (requested_at GLOB '[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]T*Z'),
	finished_at     TEXT NOT NULL DEFAULT '' CHECK (finished_at = '' OR finished_at GLOB '[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]T*Z'),
	-- When a person confirmed the result ("Verstanden").
	acknowledged_at TEXT NOT NULL DEFAULT '' CHECK (acknowledged_at = '' OR acknowledged_at GLOB '[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]T*Z')
) STRICT;
