-- The last account holding admin whose member was erased. Erasing the
-- member sets accounts.member_id to NULL, so without a mark such an account
-- looks like the account from the first setup, which has no member either.
-- Purpose and retention are described in docs/datenschutz/anmeldung.md.

-- Time the member of an active account was erased (RFC 3339, UTC), NULL
-- otherwise. Holds nothing about the member. Kept until the account is
-- locked (then NULL again) or deleted; a locked account never has it.
ALTER TABLE accounts ADD COLUMN member_erased_at TEXT
	CHECK (member_erased_at IS NULL
		OR (disabled_at IS NULL AND member_erased_at GLOB '[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]T*Z'));
