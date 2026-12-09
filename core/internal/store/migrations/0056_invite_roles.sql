-- Roles an invitation gives the new account when it is redeemed (Personen
-- W2a, docs/rollen.md "Einladung mit Funktionen"): roles are given to
-- accounts only, so the wizard "Person einrichten" notes them with the
-- invitation. Creating needs core.roles.write, a fresh confirmation and the
-- right to assign each role (package roles, escalation rules); redeeming
-- checks again against the inviting account (invitations.invited_by) and
-- assigns them in the transaction that creates the account.
--
-- Only ids, no personal data besides the link through the invitation. The
-- rows live as long as their invitation (at most 7 days): redeeming,
-- revoking, replacing, the daily purge of expired invitations and erasing
-- the member delete the invitation and with it these rows. Not part of an
-- export or a subject access request.
CREATE TABLE invite_roles (
	invite_id     TEXT NOT NULL REFERENCES invitations (id) ON DELETE CASCADE,
	-- The role; no foreign key, so a role deleted before redemption is
	-- left out and recorded in the audit log instead of vanishing silently.
	role_id       TEXT NOT NULL CHECK (length(role_id) BETWEEN 1 AND 64),
	-- The department at the top of the scope, '' for club-wide. No foreign
	-- key, for the same reason as role_id.
	department_id TEXT NOT NULL DEFAULT '' CHECK (length(department_id) <= 64),
	PRIMARY KEY (invite_id, role_id, department_id)
) STRICT, WITHOUT ROWID;
