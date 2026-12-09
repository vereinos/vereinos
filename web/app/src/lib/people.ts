// The list of people, put together in the browser: members with their
// departments, their access (account, invitation) and their functions
// (roles club-wide and for a department). Pure functions only; names and
// the search text stay in memory, never in URLs, storage or logs.
import type { AdminAccount, Invite } from './accounts';
import type { TreeNode } from './departments';
import type { Member, StatusFilter } from './members';
import type { RoleHolders } from './roles';

/** The state of the access of a person, as the chip names it. */
export const ACCESS_STATES = ['yes', 'invited', 'none', 'locked'] as const;
export type AccessState = (typeof ACCESS_STATES)[number];

/** URL parameters of the filters; the search never goes into the URL. */
export const ROLE_PARAM = 'funktion';
export const ACCESS_PARAM = 'zugang';

/** The value of ACCESS_PARAM for each state (German addresses, like the paths). */
export const ACCESS_VALUES: Record<AccessState, string> = { yes: 'ja', invited: 'eingeladen', none: 'kein', locked: 'gesperrt' };

/** The state of an ACCESS_PARAM value, or '' for none or an unknown one. */
export function accessFromParam(v: string | null): AccessState | '' {
  return ACCESS_STATES.find((s) => ACCESS_VALUES[s] === v) ?? '';
}

/** A function of a person: a role club-wide, or with department for one department (and below). */
export interface PersonFunction {
  role: string;
  department?: string;
}

export interface Person {
  member: Member;
  /** null without core.accounts.read: the state is not known. */
  access: AccessState | null;
  /** null without core.roles.read and core.accounts.read: the functions are not known. */
  functions: PersonFunction[] | null;
}

export interface PeopleInput {
  members: readonly Member[];
  /** null without core.accounts.read. */
  accounts: readonly AdminAccount[] | null;
  invites: readonly Invite[] | null;
  /** null without core.roles.read (or without accounts: holders are accounts). */
  holders: RoleHolders | null;
}

/**
 * The people of the members, in their order: the account of a member is the
 * one with its memberId; an open invitation counts only without an account.
 */
export function buildPeople({ members, accounts, invites, holders }: PeopleInput): Person[] {
  const accountOf = new Map<string, AdminAccount>();
  for (const a of accounts ?? []) if (a.memberId !== null && a.kind !== 'guest') accountOf.set(a.memberId, a);
  const invited = new Set((invites ?? []).map((i) => i.memberId));
  const functionsOf = new Map<string, PersonFunction[]>();
  if (holders) {
    const known = new Set(holders.roles.map((r) => r.id));
    const add = (principal: string, f: PersonFunction) => {
      if (!known.has(f.role)) return;
      const list = functionsOf.get(principal) ?? [];
      if (!list.some((x) => x.role === f.role && x.department === f.department)) list.push(f);
      functionsOf.set(principal, list);
    };
    for (const h of holders.holders) add(h.principal, { role: h.role });
    for (const s of holders.scoped) add(s.principal, { role: s.role, department: s.department });
  }
  return members.map((member) => {
    const account = accountOf.get(member.id);
    let access: AccessState | null = null;
    if (accounts !== null) {
      if (account) access = account.status === 'disabled' ? 'locked' : 'yes';
      else access = invited.has(member.id) ? 'invited' : 'none';
    }
    let functions: PersonFunction[] | null = null;
    if (holders !== null && accounts !== null) functions = account ? (functionsOf.get(account.id) ?? []) : [];
    return { member, access, functions };
  });
}

/** Lower case without accents, for the search: "MÜLLER" and "muller" match. */
export function fold(s: string): string {
  return s.normalize('NFD').replace(/\p{M}/gu, '').toLocaleLowerCase('en');
}

/** Whether every word of the search is in the given or family name of the member. */
export function matchesSearch(member: Pick<Member, 'givenName' | 'familyName'>, search: string): boolean {
  const words = fold(search).split(/\s+/).filter(Boolean);
  if (words.length === 0) return true;
  const name = `${fold(member.givenName)} ${fold(member.familyName)}`;
  return words.every((w) => name.includes(w));
}

/** The department and, with subtree, its sub-departments; only the id for one the tree does not know. */
export function departmentSet(nodes: readonly TreeNode[], id: string, subtree: boolean): Set<string> {
  const node = nodes.find((n) => n.department.id === id);
  if (!node || !subtree) return new Set([id]);
  const out = new Set<string>();
  const walk = (n: TreeNode) => {
    out.add(n.department.id);
    n.children.forEach(walk);
  };
  walk(node);
  return out;
}

export interface PeopleFilter {
  status: StatusFilter;
  /** The departments of the filter (with sub-departments); null for none. */
  departments: ReadonlySet<string> | null;
  /** The members of the group of the filter; null for none. */
  group: ReadonlySet<string> | null;
  /** A role id, '' for none. */
  role: string;
  access: AccessState | '';
  search: string;
}

/** The people every filter keeps (AND). */
export function filterPeople(people: readonly Person[], f: PeopleFilter): Person[] {
  return people.filter(({ member, access, functions }) => {
    if (f.status !== 'all' && member.status !== f.status) return false;
    if (f.departments && !(member.departments ?? []).some((d) => f.departments!.has(d))) return false;
    if (f.group && !f.group.has(member.id)) return false;
    if (f.role && !(functions ?? []).some((x) => x.role === f.role)) return false;
    if (f.access && access !== f.access) return false;
    return matchesSearch(member, f.search);
  });
}
