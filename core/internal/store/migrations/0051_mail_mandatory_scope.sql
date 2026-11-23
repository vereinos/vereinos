-- Mandatory notices within a scope, K5-ii-d (docs/e-mail.md,
-- "Pflichtmitteilung"; docs/rollen.md): core.mail.mandatory may be given
-- with a scope (access.Scopable). The triggers of 0047 again with the new
-- list; their messages stay those of 0046, store/scopedroles_test.go
-- checks them and the list. No data changes, and no role gets the right.
DROP TRIGGER scoped_role_assignments_scopable;
DROP TRIGGER role_rights_scopable_insert;
DROP TRIGGER role_rights_scopable_update;

CREATE TRIGGER scoped_role_assignments_scopable
BEFORE INSERT ON scoped_role_assignments
WHEN EXISTS (SELECT 1 FROM role_rights WHERE role_id = NEW.role_id
	AND "right" NOT IN ('core.mail.broadcast', 'core.mail.mandatory', 'core.members.read', 'core.members.write'))
BEGIN
	SELECT RAISE(ABORT, 'scoped role: the role has a right that acts club-wide only');
END;

CREATE TRIGGER role_rights_scopable_insert
BEFORE INSERT ON role_rights
WHEN NEW."right" NOT IN ('core.mail.broadcast', 'core.mail.mandatory', 'core.members.read', 'core.members.write')
	AND EXISTS (SELECT 1 FROM scoped_role_assignments WHERE role_id = NEW.role_id)
BEGIN
	SELECT RAISE(ABORT, 'scoped role: the role has a right that acts club-wide only');
END;

CREATE TRIGGER role_rights_scopable_update
BEFORE UPDATE ON role_rights
WHEN NEW."right" NOT IN ('core.mail.broadcast', 'core.mail.mandatory', 'core.members.read', 'core.members.write')
	AND EXISTS (SELECT 1 FROM scoped_role_assignments WHERE role_id = NEW.role_id)
BEGIN
	SELECT RAISE(ABORT, 'scoped role: the role has a right that acts club-wide only');
END;
