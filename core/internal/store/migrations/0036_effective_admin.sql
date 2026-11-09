-- There is always an effective administrator: an active account (not
-- locked, member not erased) holding "admin" whose member, if any, has no
-- leaving date, past, today or future. An account without a member, such
-- as the setup account, counts. This view is the only place the term is
-- written in SQL; roles.Service, the leave guard in vos-core, auth.Notices
-- and the start-up warning read it.
CREATE VIEW effective_admins (account_id) AS
SELECT a.id FROM accounts a
JOIN role_assignments r ON r.principal_id = a.id AND r.role_id = 'admin'
WHERE a.disabled_at IS NULL
	AND a.member_erased_at IS NULL
	AND (a.member_id IS NULL
		OR EXISTS (SELECT 1 FROM members m WHERE m.id = a.member_id AND m.left_on IS NULL));

-- Backs roles.Service (keepAnAdmin): the last effective administrator
-- keeps "admin". Locking and deleting accounts and the erasure of a member
-- withdraw every role first (roles.Service.RemovePrincipal, trigger
-- accounts_no_delete_with_roles), so this trigger covers them too. REPLACE
-- skips it but re-inserts the same principal and role. The triggers of
-- 0004 and 0007 stay and still apply.
CREATE TRIGGER role_assignments_keep_effective_admin
BEFORE DELETE ON role_assignments
WHEN OLD.role_id = 'admin'
	AND EXISTS (SELECT 1 FROM effective_admins WHERE account_id = OLD.principal_id)
	AND NOT EXISTS (SELECT 1 FROM effective_admins WHERE account_id IS NOT OLD.principal_id)
BEGIN
	SELECT RAISE(ABORT, 'the last effective administrator cannot be removed');
END;

-- Backs members.Service.Leave: the member of the last effective
-- administrator gets no leaving date. Runs in the writing transaction, and
-- SQLite serialises writers, so of two leavings recorded at the same time
-- only one passes. Replacing or removing a date is not affected.
CREATE TRIGGER members_leave_keeps_admin
BEFORE UPDATE OF left_on ON members
WHEN OLD.left_on IS NULL AND NEW.left_on IS NOT NULL
	AND EXISTS (SELECT 1 FROM accounts a JOIN effective_admins e ON e.account_id = a.id WHERE a.member_id = OLD.id)
	AND NOT EXISTS (SELECT 1 FROM accounts a JOIN effective_admins e ON e.account_id = a.id
		WHERE a.member_id IS NOT OLD.id)
BEGIN
	SELECT RAISE(ABORT, 'the last effective administrator cannot be removed');
END;
