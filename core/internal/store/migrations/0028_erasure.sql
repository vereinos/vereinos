-- Queue of erasures (package core/internal/erasure,
-- docs/datenschutz/loeschung.md): when an account or a member is deleted
-- for good, the deleting transaction adds one erasure with its parts. The
-- part "core" checkpoints the WAL; every other part is a module whose
-- /vos/erase the worker calls with the pairwise subject. A part is deleted
-- as soon as it is done, the erasure with its last part. Purpose: proof
-- and enforcement of the erasure; kept until it is done.

CREATE TABLE erasures (
	-- Random id of the erasure.
	id          TEXT NOT NULL PRIMARY KEY CHECK (length(id) BETWEEN 1 AND 64),
	target_type TEXT NOT NULL CHECK (target_type IN ('account', 'member')),
	-- The id of the deleted account or member, for the audit entries.
	target_id   TEXT NOT NULL CHECK (length(target_id) BETWEEN 1 AND 64),
	-- Why it was deleted, e.g. admin or member_erased.
	reason      TEXT NOT NULL CHECK (reason GLOB '[a-z]*' AND length(reason) <= 32),
	-- RFC 3339, UTC.
	created_at  TEXT NOT NULL CHECK (created_at GLOB '[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]T*Z')
) STRICT;

CREATE TABLE erasure_parts (
	erasure_id      TEXT NOT NULL REFERENCES erasures (id) ON DELETE CASCADE,
	-- "core" or the id of a module.
	part            TEXT NOT NULL CHECK (part = 'core' OR part GLOB '[a-z][a-z0-9-]*'),
	-- Pairwise subject of the account at the module; NULL for core.
	subject         TEXT CHECK ((part = 'core') = (subject IS NULL)),
	attempts        INTEGER NOT NULL DEFAULT 0 CHECK (attempts >= 0),
	-- RFC 3339, UTC: when the worker tries (again).
	next_attempt_at TEXT NOT NULL CHECK (next_attempt_at GLOB '[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]T*Z'),
	-- Class of the last failure, never a message of the module.
	last_error      TEXT CHECK (last_error IN ('unreachable', 'timeout', 'status_4xx', 'status_5xx', 'invalid_response', 'checkpoint_busy')),
	-- RFC 3339, UTC: the first failure.
	first_failed_at TEXT CHECK (first_failed_at GLOB '[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]T*Z'),
	PRIMARY KEY (erasure_id, part)
) STRICT;

-- The worker takes the due parts.
CREATE INDEX erasure_parts_next_attempt_at ON erasure_parts (next_attempt_at);

-- Modules whose route went away while their data may be kept: removed
-- without purge, a failed install, or a route removed by hand. An erasure
-- of an account gets a part for each of them; the part waits, without
-- attempts, until the module has a route again or the core learns that
-- its data was deleted (remove with purge, erasure.Service.ModulePurged).
CREATE TABLE erasure_kept_modules (
	module_id TEXT NOT NULL PRIMARY KEY CHECK (module_id GLOB '[a-z][a-z0-9-]*'),
	-- RFC 3339, UTC: when the route went away the last time.
	since     TEXT NOT NULL CHECK (since GLOB '[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]T*Z')
) STRICT;

-- Every way a route goes (remove of the module, cascade from its sign-in
-- client, vos-core ingress remove) leaves the module here.
CREATE TRIGGER erasure_kept_modules_route_deleted
AFTER DELETE ON module_ingress
BEGIN
	INSERT INTO erasure_kept_modules (module_id, since) VALUES (OLD.module_id, strftime('%Y-%m-%dT%H:%M:%SZ', 'now'))
	ON CONFLICT (module_id) DO UPDATE SET since = excluded.since;
END;

-- Modules removed before this migration: the last remove request of a
-- module without a client now, unless a remove with purge succeeded after
-- it. A purge that failed or never reported its end may have left the
-- data, so the module counts as kept. Older ones are gone with the
-- retention of the audit log (docs/datenschutz/loeschung.md, Grenzen).
INSERT INTO erasure_kept_modules (module_id, since)
SELECT a.target_id, coalesce(strftime('%Y-%m-%dT%H:%M:%SZ', a.at), strftime('%Y-%m-%dT%H:%M:%SZ', 'now'))
FROM audit_log a
WHERE a.action = 'module.remove_requested' AND a.target_type = 'module'
	AND a.target_id GLOB '[a-z][a-z0-9-]*'
	AND a.target_id NOT IN (SELECT id FROM oidc_clients)
	AND a.seq = (SELECT max(b.seq) FROM audit_log b
		WHERE b.action = 'module.remove_requested' AND b.target_type = 'module' AND b.target_id = a.target_id)
	AND NOT EXISTS (SELECT 1 FROM audit_log f
		WHERE f.action = 'module.job_finished' AND f.target_type = 'module' AND f.target_id = a.target_id
			AND f.seq > a.seq
			AND json_extract(f.details, '$.action') = 'remove'
			AND json_extract(f.details, '$.result') = 'succeeded'
			AND json_extract(f.details, '$.purge') = 'true');
