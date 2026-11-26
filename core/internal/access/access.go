// Package access decides whether an HTTP request may use a core right.
//
// Handlers depend only on Authorizer. auth.Service is the Identifier: it
// says who made a request from the session cookie. Package roles wraps it
// into the Authorizer that checks the principal's roles.
package access

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"
)

// Right names a permission, spelled like the "permissions" in module manifests.
type Right string

const (
	MembersRead  Right = "core.members.read"
	MembersWrite Right = "core.members.write"
	RolesRead    Right = "core.roles.read"
	RolesWrite   Right = "core.roles.write"
	// AccountsRead lists accounts and open invitations.
	AccountsRead Right = "core.accounts.read"
	// AccountsInvite creates and revokes invitations, so it decides which
	// member an account belongs to. It grants no role.
	AccountsInvite Right = "core.accounts.invite"
	// AccountsManage locks, unlocks and deletes accounts. It takes the
	// account's roles away, so the escalation rules of
	// roles.Service.RemovePrincipal apply as well.
	AccountsManage Right = "core.accounts.manage"
	// ClubWrite changes name and colour of the club and reads and sets the
	// state of the setup wizard. Reading name and colour needs no right.
	ClubWrite Right = "core.club.write"
	// SystemRead shows domain, server addresses and certificate state and
	// runs the rate-limited DNS self-test of the setup step "Domain"
	// (docs/tls.md). It changes nothing. Only together with RolesRead it
	// shows the stand of the installation (docs/stand.md).
	SystemRead Right = "core.system.read"
	// InboxManage shows the print list and the delivery protocols, reads
	// the PDFs of the inbox (recorded in the audit log), records postal
	// delivery and consents from paper forms (docs/postfach.md).
	InboxManage Right = "core.inbox.manage"
	// ModulesManage installs modules from the catalog and removes them,
	// with their data if asked, through vos-supervisor (docs/supervisor.md).
	// Every change also needs a freshly confirmed session.
	ModulesManage Right = "core.modules.manage"
	// PrivacyManage handles data protection requests: it starts the access
	// report (Art. 15 GDPR) of a member or of any account (guests, locked
	// accounts, accounts without a member) and downloads it
	// (docs/datenschutz/auskunft.md), and it views and downloads the record
	// of processing activities (docs/datenschutz/verzeichnis.md).
	// members.read is not enough.
	PrivacyManage Right = "core.privacy.manage"
	// AIManage sets up the AI provider, tests it and removes it
	// (docs/datenschutz/ki.md). The setup decides where club data goes,
	// so ClubWrite is not enough; every change and every test also needs
	// a freshly confirmed session.
	AIManage Right = "core.ai.manage"
	// TerminalUse opens the web terminal: a shell with vos and the API
	// rights of the account, never fresh (docs/supervisor.md, "Terminal").
	// Starting it needs a freshly confirmed session.
	TerminalUse Right = "core.terminal.use"
	// MCPUse lets an AI application the account connects over MCP call
	// the core tools with the account's rights (docs/mcp.md). Approving a
	// connection needs a freshly confirmed session. It is explicit: the
	// role admin does not hold it implicitly, so nobody has it until it is
	// given through a role.
	MCPUse Right = "core.mcp.use"
	// TransportApply applies the module updates of a transport plan
	// through vos-supervisor, after a backup of every module (docs/stand.md,
	// "Transport anwenden"). It needs a freshly confirmed session; from
	// the web terminal it only asks for a confirmation in the browser.
	TransportApply Right = "core.transport.apply"
	// DepartmentsWrite creates, renames, moves and deletes departments and
	// their fee types and sets the state of the assistant "Set up
	// departments" (docs/abteilungen.md). Reading the departments needs it
	// or MembersRead; the memberships of a member go with MembersRead and
	// MembersWrite.
	DepartmentsWrite Right = "core.departments.write"
	// GuestsInvite lets a member invite helpers who need not be members
	// (guests) and send a guest a new sign-in link (docs/rollen.md,
	// docs/datenschutz/gaeste.md). The account must also belong to an
	// active member, and creating a link needs a freshly confirmed
	// session. It acts club-wide only (scopable=false in
	// docs/konzept-vereinsstruktur.md, T4 c).
	GuestsInvite Right = "core.guests.invite"
	// GroupsRead lists the groups of the club and their members, on any
	// day, and the groups of a member (docs/rollen.md, "Gruppen"). It
	// requires MembersRead: the members appear with their names.
	GroupsRead Right = "core.groups.read"
	// GroupsWrite creates, renames and deletes groups, changes the rule of
	// a rule group and adds members to and removes them from a manual group.
	// It requires GroupsRead.
	GroupsWrite Right = "core.groups.write"
	// CalendarManage creates, changes and deletes the events of the club
	// itself in the calendar, for one account, the holders of a role or
	// everybody (docs/kalender.md). Choosing an account as audience also
	// needs AccountsRead. Every change is recorded in the audit log.
	CalendarManage Right = "core.calendar.manage"
	// MembersBirthdate reads and writes the date of birth of members, when
	// the club has turned the field on (docs/mitglieder.md, "Angaben zu
	// Mitgliedern"). Without it the date is left out of every answer.
	// Name, address and date of birth together are what identity theft
	// needs, and the age tells more than most tasks need. It requires
	// MembersRead.
	MembersBirthdate Right = "core.members.birthdate"
	// MailBroadcast sends a club mail through the mailbox of the club to a
	// department with its sub-departments or to a group, and shows the
	// own runs (docs/e-mail.md, "Rundmail"). It may be given with a scope;
	// groups as target and the runs of others need it club-wide. Sending
	// needs a freshly confirmed session.
	MailBroadcast Right = "core.mail.broadcast"
	// MailMandatory sends a mandatory notice under the statutes or the
	// rules of a department, which reaches members who objected to club
	// mail (Art. 21 GDPR), to a department within its scope
	// (docs/e-mail.md, "Pflichtmitteilung"). It only counts together with
	// MailBroadcast covering the same department; the broadcast service
	// checks both, so there is no prerequisite (requires must hold
	// club-wide). MailBroadcast club-wide sends a mandatory notice without
	// it.
	MailMandatory Right = "core.mail.mandatory"
)

// CoreRights returns the rights the core itself defines, in a new slice.
func CoreRights() []Right {
	return []Right{MembersRead, MembersWrite, RolesRead, RolesWrite, AccountsRead, AccountsInvite, AccountsManage, ClubWrite, SystemRead, InboxManage, ModulesManage, PrivacyManage, AIManage, TerminalUse, MCPUse, TransportApply, DepartmentsWrite, GuestsInvite, GroupsRead, GroupsWrite, CalendarManage, MembersBirthdate, MailBroadcast, MailMandatory}
}

// requires are the direct prerequisites of core rights: a role that holds
// the key must hold them too. They are a rule for defining a role, never
// an implicit right (docs/rollen.md, "Voraussetzungen").
var requires = map[Right][]Right{
	MembersWrite:     {MembersRead},
	RolesWrite:       {RolesRead},
	AccountsInvite:   {AccountsRead},
	AccountsManage:   {AccountsRead},
	GroupsRead:       {MembersRead},
	GroupsWrite:      {GroupsRead},
	MembersBirthdate: {MembersRead},
}

// Requires returns the direct prerequisites of the core right r in a new
// slice; nil for a right without any or outside the core.
func Requires(r Right) []Right { return slices.Clone(requires[r]) }

// Explicit reports whether right is held only through a role that lists
// it: the role admin, which holds every other right of the catalog, does
// not hold it implicitly.
func Explicit(right Right) bool { return right == MCPUse }

// AdminRights returns the rights that open the administration area of the
// core UI (/verwaltung), in a new slice. Holding any one of them is enough;
// module rights never count here. The one exception is the export wizard:
// a module right of an export kind opens the overview and the export
// (clubexport, GET /api/v1/club-export/kinds "wizard"), nothing else. The UI
// only follows this list: every API still checks its own right.
func AdminRights() []Right {
	return []Right{MembersRead, MembersWrite, AccountsRead, AccountsInvite, AccountsManage, RolesRead, RolesWrite, ClubWrite, SystemRead, InboxManage, ModulesManage, PrivacyManage, AIManage, TerminalUse, TransportApply, DepartmentsWrite, GroupsRead, GroupsWrite, MailBroadcast, MailMandatory}
}

// ScopedAdminRights returns the administration rights that also open the
// administration area when held only for some departments (Scope), in a
// new slice: the core filters what they show by the scope. Every other
// right of AdminRights counts club-wide only. SCOPED_ADMIN_RIGHTS in the
// web UI lists the same.
func ScopedAdminRights() []Right { return []Right{MembersRead, MailBroadcast} }

// Principal is who made the request. The audit log will need it for "who".
type Principal struct {
	ID string
	// Fresh means the session was confirmed within the confirmation window.
	// The zero value counts as not fresh, so when in doubt a change is refused.
	Fresh bool
	// SignedInAt is when the session began, zero if unknown. The OIDC
	// provider reports it to modules as auth_time.
	SignedInAt time.Time
	// Guest marks a guest account (docs/konzept-gastkonten.md). Only the
	// identifiers of the guest allowlist ever return one.
	Guest bool
}

var (
	// ErrUnauthenticated means the request carries no valid login (HTTP 401).
	ErrUnauthenticated = errors.New("access: not authenticated")
	// ErrForbidden means the principal lacks the right (HTTP 403).
	ErrForbidden = errors.New("access: forbidden")
)

// Identifier says who made a request. It returns ErrUnauthenticated
// (possibly wrapped) when the request carries no valid login.
type Identifier interface {
	Identify(r *http.Request) (Principal, error)
}

// Authorizer checks a request for one right. It returns ErrUnauthenticated,
// ErrForbidden (possibly wrapped; Forbidden(right) names the right for
// WriteForbidden) or another error when the check itself failed.
type Authorizer interface {
	Authorize(r *http.Request, right Right) (Principal, error)
}

// RightChecker tells whether an account holds a right (roles.Service).
type RightChecker interface {
	HasRight(ctx context.Context, principalID string, right Right) (bool, error)
}

// ModuleViewer is what ModuleVisible and GuestRights ask (roles.Service).
type ModuleViewer interface {
	RightChecker
	// Guest reports whether the account is a guest; false for an unknown
	// account.
	Guest(ctx context.Context, accountID string) (bool, error)
	// GuestHosts returns the accounts of the active hosts of an active
	// guest: regular, unlocked accounts of the members whose "My helpers"
	// list it. An error is never an empty list.
	GuestHosts(ctx context.Context, guestID string) ([]string, error)
}

// Scoper tells where an account holds a right (roles.Service).
type Scoper interface {
	Scope(ctx context.Context, principalID string, right Right) (Scope, error)
}

// Module is what ModuleVisible and GuestRights need to know of a module.
type Module struct {
	ID string
	// Rights are provides.rights of the manifest.
	Rights []string
	// GuestRights are provides.guest_rights of the stored manifest, the one
	// the administration agreed to. Callers that show nothing to guests
	// leave it empty.
	GuestRights []string
}

// ModuleVisible reports whether the account may see module m: in the top
// bar, the desk, the calendar, its notifications and counters and at its
// sign-in. A guest sees a module only with an effective guest right
// (GuestRights); every other account sees a module without rights, else
// needs one of them. It is the one place of this rule.
func ModuleVisible(ctx context.Context, v ModuleViewer, accountID string, m Module) (bool, error) {
	guest, err := v.Guest(ctx, accountID)
	if err != nil {
		return false, err
	}
	if guest {
		rights, err := guestRights(ctx, v, accountID, m)
		return err == nil && len(rights) > 0, err
	}
	if len(m.Rights) == 0 {
		return true, nil
	}
	for _, r := range m.Rights {
		ok, err := v.HasRight(ctx, accountID, Right(r))
		if err != nil || ok {
			return ok && err == nil, err
		}
	}
	return false, nil
}

// SelfServiceViewer is what SelfServiceVisible asks (roles.Service).
type SelfServiceViewer interface {
	// Guest reports whether the account is a guest; false for an unknown
	// account.
	Guest(ctx context.Context, accountID string) (bool, error)
	// HasMember reports whether the account is bound to a member; false
	// for an unknown account.
	HasMember(ctx context.Context, accountID string) (bool, error)
}

// SelfServiceVisible reports whether the account sees the self-service
// pages of the modules (provides.self_service): an account that is no
// guest and has a member, whatever the status of the member and without
// any right, since the page decides which data there are. It shows a link
// and grants nothing. Any error gives false. It is the one place of this
// rule.
func SelfServiceVisible(ctx context.Context, v SelfServiceViewer, accountID string) (bool, error) {
	guest, err := v.Guest(ctx, accountID)
	if err != nil || guest {
		return false, err
	}
	member, err := v.HasMember(ctx, accountID)
	if err != nil {
		return false, err
	}
	return member, nil
}

// GuestRights returns the effective guest rights of the account in module
// m, sorted and never nil; empty for an account that is no guest. They are
// computed at every call and never stored (docs/konzept-gastkonten.md, E3):
// a right r counts only if
//
//   - the account is an active guest,
//   - r is in m.GuestRights and m.Rights and starts with m.ID + "." (never
//     a core right or one of another module), and
//   - an active host of the guest holds, club-wide, a right of m.Rights
//     outside m.GuestRights.
//
// Any error gives no rights.
func GuestRights(ctx context.Context, v ModuleViewer, accountID string, m Module) ([]string, error) {
	guest, err := v.Guest(ctx, accountID)
	if err != nil || !guest {
		return []string{}, err
	}
	return guestRights(ctx, v, accountID, m)
}

// guestRights is GuestRights for an account known to be a guest.
func guestRights(ctx context.Context, v ModuleViewer, guestID string, m Module) ([]string, error) {
	own := func(r string) bool {
		return m.ID != "" && strings.HasPrefix(r, m.ID+".") && !strings.HasPrefix(r, "core.") && slices.Contains(m.Rights, r)
	}
	out := []string{}
	for _, r := range m.GuestRights {
		if own(r) && !slices.Contains(out, r) {
			out = append(out, r)
		}
	}
	var hostRights []Right
	for _, r := range m.Rights {
		if own(r) && !slices.Contains(m.GuestRights, r) {
			hostRights = append(hostRights, Right(r))
		}
	}
	if len(out) == 0 || len(hostRights) == 0 {
		return []string{}, nil
	}
	hosts, err := v.GuestHosts(ctx, guestID)
	if err != nil {
		return []string{}, err
	}
	for _, h := range hosts {
		for _, r := range hostRights {
			ok, err := v.HasRight(ctx, h, r)
			if err != nil {
				return []string{}, err
			}
			if ok {
				slices.Sort(out)
				return out, nil
			}
		}
	}
	return []string{}, nil
}

// DenyAll is a safe placeholder Authorizer that fails closed: it refuses
// every request as unauthenticated. Useful in tests and in wiring without
// roles.
type DenyAll struct{}

func (DenyAll) Authorize(*http.Request, Right) (Principal, error) {
	return Principal{}, ErrUnauthenticated
}
