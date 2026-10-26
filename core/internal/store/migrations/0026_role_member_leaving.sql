-- No new role for an account whose member has a leaving date (past, today
-- or future). Leaving is checked against the roles the account holds when
-- the date is recorded (the leave guard in vos-core); the sweep on the day
-- (auth.LockLeftMembers) withdraws them as the system without a second
-- check. A role given in between would end without anyone allowed to
-- withdraw it having agreed. roles.Service answers before the trigger with
-- the field code member_leaving. Covers REPLACE and upserts, which run the
-- insert; role_assignments_no_update rules out UPDATE.
CREATE TRIGGER role_assignments_no_leaving_member
BEFORE INSERT ON role_assignments
WHEN EXISTS (
	SELECT 1 FROM accounts a JOIN members m ON m.id = a.member_id
	WHERE a.id = NEW.principal_id AND m.left_on IS NOT NULL
)
BEGIN
	SELECT RAISE(ABORT, 'roles cannot be assigned to an account whose member is leaving');
END;
