-- TLS certificates the core orders itself with tls "acme" (docs/tls.md).
-- Host names and certificates are public (DNS, Certificate Transparency);
-- no personal data. Private keys are stored encrypted only: AES-256-GCM
-- with a key derived from core.key (HKDF), the directory URL or the host
-- as additional data.

-- One ACME account per directory (production and staging), without
-- contact address.
CREATE TABLE acme_accounts (
	directory_url TEXT NOT NULL PRIMARY KEY CHECK (length(directory_url) BETWEEN 9 AND 512),
	-- Account URL the CA returned (the "kid" of later requests).
	account_uri   TEXT NOT NULL CHECK (length(account_uri) BETWEEN 1 AND 512),
	-- Nonce ‖ AES-GCM sealed raw P-256 private key.
	key_enc       BLOB NOT NULL,
	-- Time the account was made (RFC 3339, UTC).
	created_at    TEXT NOT NULL
) STRICT;

-- New orders, certificates and account registrations per directory, for
-- the budget below the limits of Let's Encrypt. Kept for 7 days, so the
-- budget survives a restart.
CREATE TABLE acme_orders (
	directory_url TEXT NOT NULL,
	kind          TEXT NOT NULL CHECK (kind IN ('order', 'cert', 'account')),
	-- Time the request was sent (RFC 3339, UTC, whole seconds).
	at            TEXT NOT NULL
) STRICT;

CREATE INDEX acme_orders_by_time ON acme_orders (directory_url, kind, at);

-- Hosts the core serves (from ingress.Hosts) and how ordering goes.
CREATE TABLE tls_hosts (
	-- Lowercased host name without trailing dot.
	host           TEXT NOT NULL PRIMARY KEY CHECK (length(host) BETWEEN 1 AND 253),
	state          TEXT NOT NULL CHECK (state IN ('pending', 'valid', 'paused')),
	-- Reason code of the last attempt (docs/tls.md), '' before the first.
	reason         TEXT NOT NULL DEFAULT '' CHECK (length(reason) <= 32),
	-- Failed self-tests and failed attempts at the CA in a row.
	check_failures INTEGER NOT NULL DEFAULT 0 CHECK (check_failures >= 0),
	acme_failures  INTEGER NOT NULL DEFAULT 0 CHECK (acme_failures >= 0),
	-- Next automatic attempt; NULL: none (valid or paused).
	next_attempt   TEXT,
	last_attempt   TEXT
) STRICT;

-- The current certificate of a host; it goes with the host.
CREATE TABLE tls_certs (
	host      TEXT NOT NULL PRIMARY KEY REFERENCES tls_hosts (host) ON DELETE CASCADE,
	-- Leaf and intermediates as PEM (public).
	chain_pem TEXT NOT NULL,
	-- Nonce ‖ AES-GCM sealed raw P-256 private key.
	key_enc   BLOB NOT NULL,
	-- Validity of the leaf (RFC 3339, UTC); issued_at is its NotBefore, so
	-- not_after - issued_at is the lifetime the renewal rule uses.
	not_after TEXT NOT NULL,
	issued_at TEXT NOT NULL
) STRICT;
