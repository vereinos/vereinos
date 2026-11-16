-- Guests and helpers per member (docs/konzept-gastkonten.md, docs/datenschutz/
-- gaeste.md): a member with core.guests.invite sends a one-time link, and
-- whoever accepts it gets a guest account without member, role or factor,
-- signed in on that device with a device session. Every guest exists only
-- through at least one relation to a member; without one it is locked and
-- deleted 7 days later. Nothing of this is ever transported.

-- "regular" for every account so far; "guest" for an account from a guest
-- link. A guest never belongs to a member, so it gets neither a member
-- nor, by the trigger below, a role. Purpose: tell guests apart wherever
-- an account counts (sessions, directories, module visibility). Kept with
-- the account.
ALTER TABLE accounts ADD COLUMN kind TEXT NOT NULL DEFAULT 'regular'
	CHECK (kind IN ('regular', 'guest') AND (kind <> 'guest' OR member_id IS NULL));

-- When the last relation of a guest ended (RFC 3339, UTC); NULL for every
-- other account and while the guest has a relation. Purpose: start of the
-- 7 days after which the guest is deleted. Such a guest is locked with
-- disabled_reason 'member_left', which therefore means "the member left"
-- for a regular account and "guest without host" for a guest.
ALTER TABLE accounts ADD COLUMN guest_ended_at TEXT
	CHECK (guest_ended_at IS NULL OR (kind = 'guest' AND guest_ended_at GLOB '[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]T*Z'));

CREATE INDEX accounts_guest_ended ON accounts (guest_ended_at) WHERE guest_ended_at IS NOT NULL;

-- The kind never changes: a guest never becomes a member's account and
-- the other way round.
CREATE TRIGGER accounts_kind_fixed
BEFORE UPDATE OF kind ON accounts
WHEN NEW.kind IS NOT OLD.kind
BEGIN
	SELECT RAISE(ABORT, 'the kind of an account never changes');
END;

-- A guest gets no role, not even through the system (roles.Service.Assign).
-- role_assignments_no_update already rules out UPDATE.
CREATE TRIGGER role_assignments_no_guest
BEFORE INSERT ON role_assignments
WHEN EXISTS (SELECT 1 FROM accounts WHERE id = NEW.principal_id AND kind = 'guest')
BEGIN
	SELECT RAISE(ABORT, 'guests get no role');
END;

-- "Member M has helper K": the list "Meine Helfer" of a member and the
-- only ground of a guest. Purpose: collaboration of a member with helpers
-- the member chose. Kept until the host, the helper or the account ends
-- it, the member leaves or is erased, or the account is deleted.
CREATE TABLE helper_relations (
	-- Random UUIDv4, to end the relation without naming the account.
	id                TEXT NOT NULL PRIMARY KEY CHECK (length(id) = 36),
	-- The host. The service ends every relation before the member's row
	-- goes (guests.Service.MemberErasedTx); the cascade is only a net.
	host_member_id    TEXT NOT NULL REFERENCES members (id) ON DELETE CASCADE,
	-- The helper: a guest or the account of a member.
	helper_account_id TEXT NOT NULL REFERENCES accounts (id) ON DELETE CASCADE,
	-- Reminder for the host only ("Schwager Tom"), from the label of the
	-- invitation; never shown to the helper or a module.
	note              TEXT NOT NULL DEFAULT '' CHECK (length(note) <= 64),
	-- Creation time (RFC 3339, UTC). The relation with the smallest
	-- (created_at, id) of a guest is that of its primary host, the only one
	-- who sends sign-in links; it is derived, never stored.
	created_at        TEXT NOT NULL CHECK (created_at GLOB '[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]T*Z'),
	UNIQUE (host_member_id, helper_account_id)
) STRICT;

-- The hosts of a helper in the order that makes the primary host.
CREATE INDEX helper_relations_helper ON helper_relations (helper_account_id, created_at, id);

-- One-time links of a host: an invitation (account_id NULL, creates a
-- guest and a relation, 7 days) or a sign-in link for one guest
-- (24 hours, replaces every session and passkey of the guest). Purpose:
-- hand a guest the way in without a contact address. Deleted when
-- redeemed, revoked or replaced, and by the daily purge once expired.
CREATE TABLE guest_links (
	-- Random UUIDv4, to list and revoke a link without its token.
	id             TEXT NOT NULL PRIMARY KEY CHECK (length(id) = 36),
	-- SHA-256 of the token in the link fragment; the token itself is never
	-- stored.
	token_hash     BLOB NOT NULL UNIQUE CHECK (length(token_hash) = 32),
	-- The host who created the link.
	host_member_id TEXT NOT NULL REFERENCES members (id) ON DELETE CASCADE,
	-- NULL for an invitation, else the guest the sign-in link is for.
	account_id     TEXT REFERENCES accounts (id) ON DELETE CASCADE,
	-- Reminder for the host only, invitations only, no control characters
	-- (checked by the service); becomes the note of the relation.
	label          TEXT NOT NULL DEFAULT '' CHECK (length(label) <= 64 AND (account_id IS NULL OR label = '')),
	-- Creation time (RFC 3339, UTC).
	created_at     TEXT NOT NULL CHECK (created_at GLOB '[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]T*Z'),
	-- End of validity (RFC 3339, UTC): 7 days for an invitation, 24 hours
	-- for a sign-in link.
	expires_at     TEXT NOT NULL CHECK (expires_at GLOB '[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]T*Z')
) STRICT;

-- At most one open sign-in link per guest.
CREATE UNIQUE INDEX guest_links_account ON guest_links (account_id) WHERE account_id IS NOT NULL;
CREATE INDEX guest_links_host ON guest_links (host_member_id, created_at);
CREATE INDEX guest_links_expires_at ON guest_links (expires_at);

-- When a host created a guest link, for the limit of links per host and
-- 24 hours, which counts redeemed and revoked links as well. No token,
-- no guest. Purpose: limit how many accounts or devices removing and
-- inviting again can create. Deleted by the daily purge after 24 hours.
CREATE TABLE guest_link_issues (
	host_member_id TEXT NOT NULL REFERENCES members (id) ON DELETE CASCADE,
	issued_at      TEXT NOT NULL CHECK (issued_at GLOB '[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]T*Z')
) STRICT;

CREATE INDEX guest_link_issues_host ON guest_link_issues (host_member_id, issued_at);
CREATE INDEX guest_link_issues_issued_at ON guest_link_issues (issued_at);

-- Guest links are allowed (club → settings). Off by default until access
-- report and erasure per account are there (docs/datenschutz/gaeste.md);
-- with 0 the core neither creates nor redeems guest links.
ALTER TABLE club ADD COLUMN guests_enabled INTEGER NOT NULL DEFAULT 0 CHECK (guests_enabled IN (0, 1));
