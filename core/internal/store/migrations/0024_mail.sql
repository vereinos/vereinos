-- The mailbox of the club (package core/internal/mail, docs/e-mail.md):
-- the SMTP server the core sends through, the login and the sender. No own
-- mail server. Purpose and retention are described in
-- docs/datenschutz/e-mail.md; DELETE removes the row with the password.

-- At most one row.
CREATE TABLE mail_settings (
	id             INTEGER PRIMARY KEY CHECK (id = 1),
	-- DNS name (lower case) or IP address of the SMTP server.
	host           TEXT NOT NULL CHECK (length(host) BETWEEN 1 AND 253),
	port           INTEGER NOT NULL CHECK (port BETWEEN 1 AND 65535),
	-- starttls: plain connection, STARTTLS required; tls: TLS from the start.
	-- There is no unencrypted mode.
	security       TEXT NOT NULL CHECK (security IN ('starttls', 'tls')),
	-- Login at the server; '' sends without AUTH (relay in the own network).
	username       TEXT NOT NULL DEFAULT '' CHECK (length(username) <= 254),
	sender_address TEXT NOT NULL CHECK (length(sender_address) BETWEEN 3 AND 254),
	sender_name    TEXT NOT NULL DEFAULT '' CHECK (length(sender_name) <= 100),
	-- AES-GCM (nonce || ciphertext) with a key derived from core.key; NULL
	-- if no password is set. Never the plain password.
	password_enc   BLOB NULL CHECK (password_enc IS NULL OR length(password_enc) >= 29),
	updated_at     TEXT NOT NULL CHECK (updated_at GLOB '[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]T*Z')
) STRICT;
