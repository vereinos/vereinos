-- Roles only for existing accounts (issue #40). Before, any well-formed
-- principal could get a role: an admin who gave "admin" to a mistyped ID
-- and then withdrew it from themselves locked everyone out. Triggers
-- instead of a foreign key, because migrations only add (store/doc.go).
--
-- Assignments from before this migration whose principal has no account
-- stay: SQL cannot write the audit log entries their deletion needs. They
-- grant nothing (sign-in only yields accounts), never count as the last
-- administrator and can be withdrawn through roles.Service.

-- Backs roles.Service: every new assignment names an account. Also covers
-- REPLACE, INSERT OR REPLACE and upserts, which all run the insert;
-- role_assignments_no_update already rules out UPDATE.
CREATE TRIGGER role_assignments_need_account
BEFORE INSERT ON role_assignments
WHEN NOT EXISTS (SELECT 1 FROM accounts WHERE id = NEW.principal_id)
BEGIN
	SELECT RAISE(ABORT, 'roles can only be assigned to accounts');
END;

-- Backs roles.Service: the last account holding "admin" keeps it, even if
-- principals without an account still hold "admin" (which lets nobody in).
-- role_assignments_keep_admin stays and still counts every holder. REPLACE
-- skips this trigger but re-inserts the same principal and role, so it
-- removes nobody.
CREATE TRIGGER role_assignments_keep_account_admin
BEFORE DELETE ON role_assignments
WHEN OLD.role_id = 'admin'
	AND EXISTS (SELECT 1 FROM accounts WHERE id = OLD.principal_id)
	AND (SELECT COUNT(*) FROM role_assignments a JOIN accounts c ON c.id = a.principal_id
		WHERE a.role_id = 'admin') < 2
BEGIN
	SELECT RAISE(ABORT, 'the last administrator account cannot be removed');
END;

-- An account with roles is not deleted: roles.Service.RemovePrincipal must
-- withdraw them first, so every end of an assignment is in the audit log.
-- A cascade would delete them without an entry.
CREATE TRIGGER accounts_no_delete_with_roles
BEFORE DELETE ON accounts
WHEN EXISTS (SELECT 1 FROM role_assignments WHERE principal_id = OLD.id)
BEGIN
	SELECT RAISE(ABORT, 'withdraw the roles of an account before deleting it');
END;

-- The id is fixed: a changed id would orphan the account's assignments.
-- REPLACE INTO accounts fires no delete trigger (recursive_triggers is
-- off) but re-inserts the same id, so the assignments still match.
CREATE TRIGGER accounts_id_fixed
BEFORE UPDATE OF id ON accounts
WHEN NEW.id IS NOT OLD.id
BEGIN
	SELECT RAISE(ABORT, 'account ids cannot be changed');
END;
