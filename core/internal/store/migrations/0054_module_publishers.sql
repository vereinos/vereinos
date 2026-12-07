-- Publishers of modules the administration subscribed to in the browser
-- (Verwaltung → Module → Anbieter, docs/supervisor-schnittstelle.md,
-- "Kataloge Dritter"). The core fetches the catalog at url once a day and
-- hands it to the supervisor. The key itself only the supervisor keeps
-- (<dir>/publishers/<publisher>.json); here is its fingerprint, to show.
-- No personal data: a row goes with the subscription.

CREATE TABLE module_publishers (
	-- The short name, as validPublisher of the supervisor: never vereinos….
	publisher         TEXT NOT NULL PRIMARY KEY CHECK (length(publisher) BETWEEN 3 AND 32),
	-- https:// only, without user data, query or fragment.
	url               TEXT NOT NULL CHECK (length(url) BETWEEN 9 AND 512),
	-- SHA256:<base64> of the key, as ssh-keygen -l shows it.
	fingerprint       TEXT NOT NULL CHECK (length(fingerprint) BETWEEN 1 AND 100),
	-- RFC 3339, UTC.
	created_at        TEXT NOT NULL CHECK (length(created_at) BETWEEN 20 AND 40),
	-- The last fetch and its result code (ok, unchanged, unreachable,
	-- too_large, invalid_signature, invalid_catalog), NULL before the first.
	last_fetch_at     TEXT CHECK (last_fetch_at IS NULL OR length(last_fetch_at) BETWEEN 20 AND 40),
	last_fetch_result TEXT CHECK (last_fetch_result IS NULL OR last_fetch_result IN
		('ok', 'unchanged', 'unreachable', 'too_large', 'invalid_signature', 'invalid_catalog'))
) STRICT;
