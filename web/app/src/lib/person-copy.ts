// "Wie bei einer anderen Person einrichten" (components/person-wizard/
// copy-from-person.tsx) without React: which roles and groups of another
// person the assistant takes over, and why the rest stays out. It only
// prepares the choice of step 3 and the groups of step 2; the core checks
// every role again when the invitation is created.
import { MAX_INVITE_ROLES } from './accounts';
import type { MemberGroup } from './groups';
import type { CardReason, RoleCard, RoleChoice } from './person-wizard';
import { ADMIN_ROLE, type HeldRole, type ScopedAssignment } from './roles';

/** Why a role of the other person is not taken over. */
export type RoleSkipReason =
  /** Administration is only given one by one, on the page of the person. */
  | 'admin'
  /** The card cannot be chosen by the account (protection against escalation); see cardReason. */
  | 'notGrantable'
  /** Held only through a group with a rule: it applies anyway once the person fits the rule. */
  | 'ruleGroup'
  /** Held only through a group kept by hand: it comes with that group, not as a role of its own. */
  | 'viaGroup'
  /** The assistant does not offer this role. */
  | 'notOffered'
  /** Club-wide at the other person, but the card asks for one department, or the other way round. */
  | 'scopeMismatch'
  /** The role is taken over already; the assistant gives each role once. */
  | 'duplicate'
  /** More than MAX_INVITE_ROLES. */
  | 'limit';

/** Why a group of the other person is not taken over. */
export type GroupSkipReason =
  /** A group with a rule: membership follows the rule, nobody is added by hand. */
  | 'rule'
  /** The assistant offers no such group (no core.groups.write, or the group is gone). */
  | 'notOffered';

export interface SkippedRole {
  role: string;
  /** For a role held for one department. */
  department?: string;
  reason: RoleSkipReason;
  /** With notGrantable: why the card cannot be chosen. */
  cardReason?: CardReason;
}

export interface SkippedGroup {
  id: string;
  name: string;
  reason: GroupSkipReason;
}

export interface CopyPlan {
  /** Replaces the choice of step 3. */
  roles: RoleChoice[];
  /** Added to the groups of step 2. */
  groups: string[];
  skippedRoles: SkippedRole[];
  skippedGroups: SkippedGroup[];
}

interface Entry {
  role: string;
  department?: string;
  direct: boolean;
  groupIds: string[];
}

/**
 * What the assistant takes over from another person: roles given directly
 * or for one department, as far as the account may give them (the cards of
 * step 3, which follow the rules of the core), at most MAX_INVITE_ROLES,
 * and the groups kept by hand that step 2 offers (offered; null when it
 * offers none). Never administration, never a role that only comes
 * through a group. Each left-out item keeps its reason. The result holds
 * ids only, nothing that names the other person.
 */
export function copyPlan(
  sourceRoles: readonly HeldRole[],
  sourceScoped: readonly ScopedAssignment[],
  sourceGroups: readonly MemberGroup[] | null,
  cards: readonly RoleCard[],
  offered: ReadonlySet<string> | null = null,
): CopyPlan {
  const cardIndex = new Map(cards.map((c, i) => [c.id, i]));
  const rank = (e: Entry) => cardIndex.get(e.role) ?? cards.length;
  const entries: Entry[] = [
    ...sourceRoles.map((r) => ({ role: r.id, direct: r.direct, groupIds: r.groupIds })),
    ...sourceScoped.map((s) => ({ role: s.role, department: s.department, direct: true, groupIds: [] })),
  ];
  // In the order of step 3; a club-wide one before one for a department of the same role.
  entries.sort((a, b) => rank(a) - rank(b) || Number(!!a.department) - Number(!!b.department));

  const ruleGroups = new Set((sourceGroups ?? []).filter((g) => g.kind === 'rule').map((g) => g.id));
  const roles: RoleChoice[] = [];
  const skippedRoles: SkippedRole[] = [];
  const skip = (e: Entry, reason: RoleSkipReason, cardReason?: CardReason) =>
    skippedRoles.push({ role: e.role, ...(e.department ? { department: e.department } : {}), reason, ...(cardReason ? { cardReason } : {}) });

  for (const e of entries) {
    const card = cards.find((c) => c.id === e.role);
    if (e.role === ADMIN_ROLE || card?.admin) skip(e, 'admin');
    else if (!e.direct) skip(e, e.groupIds.some((g) => ruleGroups.has(g)) ? 'ruleGroup' : 'viaGroup');
    else if (!card) skip(e, 'notOffered');
    else if (card.reason !== null) skip(e, 'notGrantable', card.reason);
    else if (card.scoped !== !!e.department) skip(e, 'scopeMismatch');
    else if (roles.some((r) => r.role === e.role)) skip(e, 'duplicate');
    else if (roles.length >= MAX_INVITE_ROLES) skip(e, 'limit');
    else roles.push(e.department ? { role: e.role, department: e.department } : { role: e.role });
  }

  const groups: string[] = [];
  const skippedGroups: SkippedGroup[] = [];
  for (const g of sourceGroups ?? []) {
    if (g.kind === 'rule') skippedGroups.push({ id: g.id, name: g.name, reason: 'rule' });
    else if (!offered?.has(g.id)) skippedGroups.push({ id: g.id, name: g.name, reason: 'notOffered' });
    else groups.push(g.id);
  }
  return { roles, groups, skippedRoles, skippedGroups };
}
