-- Unread counters of the top bar from modules (package
-- core/internal/counters, sdk/counters.md): per account and module the
-- sum of unread items a module reports for a counter of the bar. Only a
-- number greater than 0 is stored; a report of 0 deletes the row. Purpose
-- and retention are described in docs/datenschutz/zaehler.md.

CREATE TABLE module_counters (
	-- The account the number is for; gone with the account. The pairwise
	-- subject the module sent is not stored.
	account_id TEXT NOT NULL REFERENCES accounts (id) ON DELETE CASCADE,
	-- The reporting module, from its sign-in; gone with its client.
	module_id  TEXT NOT NULL REFERENCES oidc_clients (id) ON DELETE CASCADE,
	-- The counter of the bar (manifest.CounterKeys).
	counter    TEXT NOT NULL CHECK (counter IN ('chat')),
	unread     INTEGER NOT NULL CHECK (unread BETWEEN 1 AND 1000000),
	-- Last report (RFC 3339, UTC).
	updated_at TEXT NOT NULL CHECK (updated_at GLOB '[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]T*Z'),
	-- End of the number (RFC 3339, UTC), 7 days after updated_at. Expired
	-- rows read as 0; the daily purge deletes them.
	expires_at TEXT NOT NULL CHECK (expires_at GLOB '[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]T*Z'),
	PRIMARY KEY (account_id, module_id, counter)
) STRICT;

-- The purge deletes by end.
CREATE INDEX module_counters_expires_at ON module_counters (expires_at);
