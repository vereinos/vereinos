-- Sign-in through an external OpenID provider (issue #38) and the count of
-- sign-ins without an own factor for the duty of a second factor (issue
-- #37). Purpose and retention are described in docs/datenschutz/anmeldung.md
-- ("Externe Anbieter").

CREATE TABLE external_providers (
	-- Short ID the administration chose (e.g. "google"), in the API and the
	-- audit log.
	id                TEXT NOT NULL PRIMARY KEY
		CHECK (length(id) BETWEEN 2 AND 32 AND id NOT GLOB '*[^a-z0-9-]*'),
	-- Name on the sign-in button.
	name              TEXT NOT NULL CHECK (length(name) BETWEEN 1 AND 64),
	-- Issuer URL, compared exactly with discovery and ID tokens. Never
	-- changed: subjects belong to one issuer.
	issuer            TEXT NOT NULL CHECK (length(issuer) BETWEEN 9 AND 512 AND issuer GLOB 'https://*'),
	-- OAuth client ID at the provider.
	client_id         TEXT NOT NULL CHECK (length(client_id) BETWEEN 1 AND 512),
	-- Client secret, encrypted with AES-256-GCM under a key derived from
	-- <data_dir>/core.key: 12-byte nonce, ciphertext, 16-byte tag. A copy of
	-- the database alone yields no usable secret.
	client_secret_enc BLOB NOT NULL CHECK (length(client_secret_enc) BETWEEN 29 AND 1052),
	-- 1 once `vos-core external-login enable` checked the provider; new
	-- providers start switched off.
	enabled           INTEGER NOT NULL DEFAULT 0 CHECK (enabled IN (0, 1)),
	-- Times of registration and last change (RFC 3339, UTC).
	created_at        TEXT NOT NULL,
	updated_at        TEXT NOT NULL
) STRICT;

CREATE TRIGGER external_providers_max
BEFORE INSERT ON external_providers
WHEN (SELECT COUNT(*) FROM external_providers) >= 5
BEGIN
	SELECT RAISE(ABORT, 'at most 5 external providers');
END;

CREATE TRIGGER external_providers_issuer_fixed
BEFORE UPDATE OF issuer ON external_providers
WHEN NEW.issuer IS NOT OLD.issuer
BEGIN
	SELECT RAISE(ABORT, 'the issuer of an external provider cannot change');
END;

CREATE TABLE external_identities (
	-- Provider the identity belongs to; removing it removes its identities.
	provider_id  TEXT NOT NULL REFERENCES external_providers (id) ON DELETE CASCADE,
	-- Claim sub of the provider's ID token: pseudonymous, but personal data.
	-- Nothing else of the provider (no e-mail, no name) is stored.
	subject      TEXT NOT NULL CHECK (length(subject) BETWEEN 1 AND 255),
	-- Account the identity signs in to.
	account_id   TEXT NOT NULL REFERENCES accounts (id) ON DELETE CASCADE,
	-- Time of linking and of the last sign-in with it (RFC 3339, UTC).
	created_at   TEXT NOT NULL,
	last_used_at TEXT,
	PRIMARY KEY (provider_id, subject),
	-- At most one identity per account and provider.
	UNIQUE (account_id, provider_id)
) STRICT;

-- Sign-ins with an external provider while the account had neither passkey
-- nor authenticator app. After 10 the account is restricted to setting up
-- a factor. Only ever grows.
ALTER TABLE accounts ADD COLUMN factorless_logins INTEGER NOT NULL DEFAULT 0 CHECK (factorless_logins >= 0);
