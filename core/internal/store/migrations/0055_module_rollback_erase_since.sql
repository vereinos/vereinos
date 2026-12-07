-- A rollback of a module update started in the core (package
-- core/internal/modules, docs/supervisor.md "Rückbau") waits in
-- module_update_consents like an update, with the manifest of the old
-- version. If the module gets back its data from before the update,
-- erase_since is when that update began (RFC 3339, UTC): once the job
-- succeeded, the core queues the erasures of members and accounts it
-- recorded since then again (erasure_replays) and carries them out. NULL
-- for an update, a rollback without data, and once they are queued.

ALTER TABLE module_update_consents ADD COLUMN erase_since TEXT
	CHECK (erase_since IS NULL OR erase_since GLOB '[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]T*Z');
