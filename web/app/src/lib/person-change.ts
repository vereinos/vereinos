// The assistant "Funktion und Zugang ändern" (pages/person-change.tsx)
// without React: the state a person has today, the difference to what the
// assistant shows after the changes and the writes for it. A retry loads
// the state again and writes only what is left of the confirmed plan, so
// nothing is given twice and nothing unconfirmed is written. The core
// checks every write again.
import type { Invite, InviteRole } from './accounts';
import { MEMBERS_PATH } from './members';
import { ACCESS_CHOICES, type AccessChoice, type RoleChoice } from './person-wizard';

/** The last segment of the assistant's path under the person page. */
export const PERSON_CHANGE_SEGMENT = 'aendern';

export function personChangePath(memberId: string): string {
  return `${MEMBERS_PATH}/${encodeURIComponent(memberId)}/${PERSON_CHANGE_SEGMENT}`;
}

/** Where the change draft lives: sessionStorage of the tab, like the draft of "Person einrichten". */
export const CHANGE_DRAFT_KEY = 'vos.personChange';

/** The state of the access: an account (active or locked), an open invitation, or nothing. */
export type AccessState = 'account' | 'locked' | 'invited' | 'none';

/** What the person has today, as far as the assistant changes it. */
export interface Current {
  state: AccessState;
  accountId: string | null;
  invite: Invite | null;
  /** The groups kept by hand the member is in. */
  groupIds: string[];
  /** Roles given directly and for one department; with an invitation the roles it gives. */
  roles: RoleChoice[];
}

/** The state a draft was made from: groups and role keys. */
export interface DraftBase {
  groupIds: string[];
  roles: string[];
}

/** What the assistant keeps between steps: the groups, roles and access after the change, and the state they were chosen on. */
export interface ChangeDraft {
  memberId: string;
  step: number;
  groupIds: string[];
  roles: RoleChoice[];
  access: AccessChoice | null;
  base: DraftBase;
}

export function roleKey(r: RoleChoice): string {
  return r.department ? `${r.role}@${r.department}` : r.role;
}

const plain = (r: RoleChoice): RoleChoice => (r.department ? { role: r.role, department: r.department } : { role: r.role });

/** Whether both name the same roles, in any order. */
export function sameRoles(a: readonly RoleChoice[], b: readonly RoleChoice[]): boolean {
  const ka = new Set(a.map(roleKey));
  const kb = new Set(b.map(roleKey));
  return ka.size === kb.size && [...ka].every((k) => kb.has(k));
}

/** What stays, what comes and what goes. */
export function diff<T>(before: readonly T[], after: readonly T[], key: (x: T) => string): { kept: T[]; added: T[]; removed: T[] } {
  const b = new Set(before.map(key));
  const a = new Set(after.map(key));
  return {
    kept: after.filter((x) => b.has(key(x))),
    added: after.filter((x) => !b.has(key(x))),
    removed: before.filter((x) => !a.has(key(x))),
  };
}

/** One write, in the order templates → groups → roles → invitation. */
export type ChangeTask =
  | { kind: 'template'; id: string }
  | { kind: 'groupAdd'; id: string }
  | { kind: 'groupRemove'; id: string }
  | { kind: 'assign'; role: RoleChoice }
  | { kind: 'unassign'; role: RoleChoice }
  /** from and prior name the state it replaces: a retry on another state needs a new confirmation. */
  | { kind: 'invite'; from: 'none' | 'invited'; prior: string[] };

export function changeTaskKey(t: ChangeTask): string {
  switch (t.kind) {
    case 'template':
    case 'groupAdd':
    case 'groupRemove':
      return `${t.kind}:${t.id}`;
    case 'assign':
    case 'unassign':
      return `${t.kind}:${roleKey(t.role)}`;
    case 'invite':
      return `${t.kind}:${t.from}:${t.prior.join(',')}`;
  }
}

/** What the change wants: the draft's groups, roles and access, and whether roles may be changed at all. */
export interface Wanted {
  groupIds: readonly string[];
  roles: readonly RoleChoice[];
  access: AccessChoice | null;
  /** The account may change roles here (core.roles.write, a computer, not locked). */
  rolesAllowed: boolean;
}

/** The roles the new invitation gives: the wanted ones if roles may be changed, else those of the open invitation. */
export function inviteRolesOf(current: Current, want: Wanted): InviteRole[] {
  return (want.rolesAllowed ? want.roles : current.roles).map(plain);
}

/**
 * Whether the change issues a new invitation: for an invited person when
 * the roles change (the core replaces the open one), for a person without
 * access when a way was chosen.
 */
export function issuesInvite(current: Current, want: Wanted): boolean {
  if (current.state === 'invited') return want.rolesAllowed && !sameRoles(current.roles, want.roles);
  if (current.state === 'none') return want.access === 'mail' || want.access === 'link';
  return false;
}

/**
 * The roles the person has after the change: for an account the wanted
 * ones if they may change; with a new invitation those it gives; without
 * access none, since roles go to accounts.
 */
export function rolesAfter(current: Current, want: Wanted): RoleChoice[] {
  if (current.state === 'account') return (want.rolesAllowed ? want.roles : current.roles).map(plain);
  if (current.state === 'locked') return current.roles.map(plain);
  if (issuesInvite(current, want)) return inviteRolesOf(current, want);
  return current.state === 'invited' ? current.roles.map(plain) : [];
}

/**
 * The writes from current to want: templates still to create, groups to
 * join and leave, then for an account the roles, or a new invitation with
 * the roles. Someone else's roles are taken first, so a failure never
 * leaves the old and the new role together. The own roles are given
 * first, so one does not lose the right to give before giving. A locked
 * account keeps its roles. Empty when nothing changes.
 */
export function planChange(current: Current, want: Wanted, toCreate: ReadonlySet<string>, own = false): ChangeTask[] {
  const out: ChangeTask[] = [];
  const invite = issuesInvite(current, want);
  const roles = current.state === 'account' && want.rolesAllowed ? diff(current.roles, want.roles, roleKey) : null;
  const given = roles ? roles.added : invite ? inviteRolesOf(current, want) : [];
  for (const id of new Set(given.map((r) => r.role))) if (toCreate.has(id)) out.push({ kind: 'template', id });
  const groups = diff(current.groupIds, want.groupIds, (g) => g);
  for (const id of groups.added) out.push({ kind: 'groupAdd', id });
  for (const id of groups.removed) out.push({ kind: 'groupRemove', id });
  if (roles) {
    const give: ChangeTask[] = roles.added.map((role) => ({ kind: 'assign', role: plain(role) }));
    const take: ChangeTask[] = roles.removed.map((role) => ({ kind: 'unassign', role: plain(role) }));
    out.push(...(own ? [...give, ...take] : [...take, ...give]));
  }
  if (invite) {
    const from = current.state === 'invited' ? 'invited' : 'none';
    out.push({ kind: 'invite', from, prior: from === 'invited' ? current.roles.map(roleKey).sort() : [] });
  }
  return out;
}

/**
 * What a retry may write: the tasks of the fresh plan, if each was in the
 * plan shown and confirmed. Null when the fresh plan wants more, since
 * someone changed the person meanwhile: then it must be shown again.
 */
export function retryPlan(fresh: readonly ChangeTask[], shown: readonly ChangeTask[]): ChangeTask[] | null {
  const confirmed = new Set(shown.map(changeTaskKey));
  return fresh.every((t) => confirmed.has(changeTaskKey(t))) ? [...fresh] : null;
}

/** Whether a write of the plan needs a fresh confirmation: everything but groups. */
export function changeNeedsConfirmation(tasks: readonly ChangeTask[]): boolean {
  return tasks.some((t) => t.kind !== 'groupAdd' && t.kind !== 'groupRemove');
}

/**
 * The roles the own account loses with the plan: those taken directly and
 * those of groups it leaves, unless the same role for the same department
 * (roleKey) stays through another way. Empty when the plan is not for the
 * own account.
 */
export function ownLoss(
  current: Current,
  tasks: readonly ChangeTask[],
  me: string | undefined,
  afterKeys: ReadonlySet<string>,
  groupRoleIds: ReadonlyMap<string, readonly string[]>,
): RoleChoice[] {
  if (!me || current.accountId !== me) return [];
  const lost = new Map<string, RoleChoice>();
  for (const t of tasks) {
    if (t.kind === 'unassign') lost.set(roleKey(t.role), t.role);
    if (t.kind === 'groupRemove') for (const id of groupRoleIds.get(t.id) ?? []) lost.set(id, { role: id });
  }
  return [...lost].filter(([k]) => !afterKeys.has(k)).map(([, r]) => r);
}

function baseOf(current: Current): DraftBase {
  return { groupIds: [...current.groupIds], roles: current.roles.map(roleKey) };
}

export function newChangeDraft(memberId: string, current: Current, step: number): ChangeDraft {
  return { memberId, step, groupIds: [...current.groupIds], roles: current.roles.map(plain), access: null, base: baseOf(current) };
}

const sameSet = (a: readonly string[], b: readonly string[]) => {
  const sa = new Set(a);
  const sb = new Set(b);
  return sa.size === sb.size && [...sa].every((x) => sb.has(x));
};

/**
 * The draft moved onto the state of today: only what it added or took
 * compared to its base stays, so what someone else changed meanwhile is
 * neither given back nor taken again. changed says the state is not the
 * one the draft was made on.
 */
export function rebaseDraft(d: ChangeDraft, current: Current): { draft: ChangeDraft; changed: boolean } {
  const baseRoles = new Set(d.base.roles);
  const draftRoles = new Set(d.roles.map(roleKey));
  const nowRoles = new Set(current.roles.map(roleKey));
  const roles = [
    ...current.roles.filter((r) => !baseRoles.has(roleKey(r)) || draftRoles.has(roleKey(r))),
    ...d.roles.filter((r) => !baseRoles.has(roleKey(r)) && !nowRoles.has(roleKey(r))),
  ];
  const baseGroups = new Set(d.base.groupIds);
  const draftGroups = new Set(d.groupIds);
  const groupIds = [
    ...current.groupIds.filter((g) => !baseGroups.has(g) || draftGroups.has(g)),
    ...d.groupIds.filter((g) => !baseGroups.has(g) && !current.groupIds.includes(g)),
  ];
  const changed = !sameSet(d.base.roles, [...nowRoles]) || !sameSet(d.base.groupIds, current.groupIds);
  return { draft: { ...d, groupIds, roles: roles.map(plain), base: baseOf(current) }, changed };
}

const isString = (v: unknown): v is string => typeof v === 'string';

/** The change draft of this tab for the member, or null. Unknown fields are dropped. */
export function readChangeDraft(memberId: string, steps: number): ChangeDraft | null {
  let o: Record<string, unknown>;
  try {
    const raw = window.sessionStorage.getItem(CHANGE_DRAFT_KEY);
    if (!raw) return null;
    o = JSON.parse(raw) as Record<string, unknown>;
  } catch {
    return null;
  }
  if (typeof o !== 'object' || o === null || o.memberId !== memberId) return null;
  if (typeof o.step !== 'number' || !Number.isInteger(o.step) || o.step < 0 || o.step >= steps) return null;
  if (!Array.isArray(o.groupIds) || !o.groupIds.every(isString) || !Array.isArray(o.roles)) return null;
  if (!(o.access === null || ACCESS_CHOICES.includes(o.access as AccessChoice))) return null;
  const b = (o.base ?? {}) as Record<string, unknown>;
  if (!Array.isArray(b.groupIds) || !b.groupIds.every(isString) || !Array.isArray(b.roles) || !b.roles.every(isString)) return null;
  const roles: RoleChoice[] = [];
  for (const v of o.roles) {
    const r = (v ?? {}) as Record<string, unknown>;
    if (!isString(r.role) || !(r.department === undefined || isString(r.department))) return null;
    roles.push(plain({ role: r.role, department: r.department as string | undefined }));
  }
  return {
    memberId,
    step: o.step,
    groupIds: o.groupIds as string[],
    roles,
    access: o.access as AccessChoice | null,
    base: { groupIds: b.groupIds as string[], roles: b.roles as string[] },
  };
}

export function writeChangeDraft(d: ChangeDraft): void {
  const only: ChangeDraft = {
    memberId: d.memberId,
    step: d.step,
    groupIds: d.groupIds,
    roles: d.roles.map(plain),
    access: d.access,
    base: { groupIds: d.base.groupIds, roles: d.base.roles },
  };
  try {
    window.sessionStorage.setItem(CHANGE_DRAFT_KEY, JSON.stringify(only));
  } catch {
    // Without storage the draft lives as long as the page.
  }
}

/** Drops the change draft: on completion, "Not now" and signing out. */
export function clearChangeDraft(): void {
  try {
    window.sessionStorage.removeItem(CHANGE_DRAFT_KEY);
  } catch {
    // Nothing was stored then.
  }
}

/** One entry of "Vorher / Nachher"; mark says whether it comes or goes. */
export interface CompareEntry {
  key: string;
  text: string;
  mark?: 'new' | 'gone';
}

/** Both columns of "Vorher / Nachher": what goes is marked before, what comes after; the same key is the same entry. */
export function compareEntries(before: readonly CompareEntry[], after: readonly CompareEntry[]): { before: CompareEntry[]; after: CompareEntry[] } {
  const d = diff(before, after, (e) => e.key);
  const gone = new Set(d.removed.map((e) => e.key));
  const added = new Set(d.added.map((e) => e.key));
  return {
    before: before.map((e) => ({ key: e.key, text: e.text, ...(gone.has(e.key) ? { mark: 'gone' as const } : {}) })),
    after: after.map((e) => ({ key: e.key, text: e.text, ...(added.has(e.key) ? { mark: 'new' as const } : {}) })),
  };
}
