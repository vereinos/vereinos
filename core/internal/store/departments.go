package store

import "strings"

// Messages of the triggers of migration 0040. The driver reports a RAISE
// only as text, so the services recognise them by these.
const (
	msgOtherDepartment       = "department membership: fee type of another department"
	msgBeforeJoined          = "department membership: starts before joining"
	msgOverlap               = "department membership: overlapping period"
	msgJoinedAfterDepartment = "member: joined after the start of a department membership"
)

// IsFeeTypeOfOtherDepartment reports whether err comes from the trigger
// that keeps the fee type of a membership in its department.
func IsFeeTypeOfOtherDepartment(err error) bool { return hasMsg(err, msgOtherDepartment) }

// IsMembershipBeforeJoined reports whether err comes from the trigger that
// keeps a membership from starting before the member joined.
func IsMembershipBeforeJoined(err error) bool { return hasMsg(err, msgBeforeJoined) }

// IsMembershipOverlap reports whether err comes from the trigger that keeps
// two memberships of a member in one department from overlapping.
func IsMembershipOverlap(err error) bool { return hasMsg(err, msgOverlap) }

// IsJoinedAfterDepartmentStart reports whether err comes from the trigger
// that keeps the joining date of a member before its department
// memberships.
func IsJoinedAfterDepartmentStart(err error) bool { return hasMsg(err, msgJoinedAfterDepartment) }

func hasMsg(err error, msg string) bool { return err != nil && strings.Contains(err.Error(), msg) }
