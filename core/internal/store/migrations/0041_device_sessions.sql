-- Device sessions ("stay signed in on this device", docs/datenschutz/
-- anmeldung.md): a passkey sign-in may ask for a session that lasts 90
-- days from its last use and at most 180 days from the last confirmation.
-- Its token changes once a day; the previous hash stays valid until the
-- new token was used and for a short grace after that, so a stolen old
-- token shows up as reuse. Existing sessions stay normal sessions.

-- 1 for a device session, 0 for a normal one (2 h idle, 12 h at most).
ALTER TABLE sessions ADD COLUMN remember INTEGER NOT NULL DEFAULT 0 CHECK (remember IN (0, 1));
-- Coarse device label derived from the User-Agent by an allowlist (e.g.
-- "Android · Chrome"), '' for an unknown device. The User-Agent itself is
-- never stored.
ALTER TABLE sessions ADD COLUMN device_name TEXT NOT NULL DEFAULT '' CHECK (length(device_name) <= 64);
-- SHA-256 of the token before the last rotation, NULL without one.
ALTER TABLE sessions ADD COLUMN prev_token_hash BLOB CHECK (prev_token_hash IS NULL OR length(prev_token_hash) = 32);
-- End of the grace of prev_token_hash (RFC 3339, UTC); '' while the new
-- token has not been used yet.
ALTER TABLE sessions ADD COLUMN prev_valid_until TEXT NOT NULL DEFAULT '';
-- Last rotation of the token (RFC 3339, UTC); '' for a normal session.
ALTER TABLE sessions ADD COLUMN rotated_at TEXT NOT NULL DEFAULT '';

-- The lookup of a rotated token; few rows carry one.
CREATE INDEX sessions_prev_token_hash ON sessions (prev_token_hash) WHERE prev_token_hash IS NOT NULL;
