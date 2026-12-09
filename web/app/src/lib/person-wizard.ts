// The assistant "Person einrichten" (pages/person-wizard.tsx) without
// React: the draft in sessionStorage, which steps the account may use, the
// cards of step 3 and the plan of writes with partial failures. The core
// decides every write again; this only prepares and explains.
import type { InviteRole } from './accounts';
import type { RoleTemplate } from './role-templates';
import { isAdminRole, mayManage, type Grants, type Role } from './roles';

/** Where the draft lives: sessionStorage of the tab, so it ends with the tab and never reaches the server. */
export const DRAFT_KEY = 'vos.personWizard';

export const STEP_KEYS = ['who', 'where', 'roles', 'access', 'check'] as const;
export type StepKey = (typeof STEP_KEYS)[number];
export const STEP_COUNT = STEP_KEYS.length;
export const ROLES_STEP = STEP_KEYS.indexOf('roles');
export const ACCESS_STEP = STEP_KEYS.indexOf('access');
export const CHECK_STEP = STEP_KEYS.indexOf('check');

export const ACCESS_CHOICES = ['mail', 'link', 'none'] as const;
export type AccessChoice = (typeof ACCESS_CHOICES)[number];

/** A chosen role: an existing role or a template (same id), club-wide or for one department. */
export interface RoleChoice {
  role: string;
  department?: string;
}

/**
 * Everything the assistant keeps between steps and tabs reloads, and no
 * more (docs of the spec, "Entwurf"): the names to continue with, ids, the
 * choice of access and the id of a member already created. Never a date
 * of birth, an address, a note or an invitation link.
 */
export interface PersonDraft {
  step: number;
  givenName: string;
  familyName: string;
  joinedOn: string;
  number: string;
  departmentId: string;
  feeTypeId: string;
  groupIds: string[];
  roles: RoleChoice[];
  access: AccessChoice | null;
  memberId: string | null;
}

export function newDraft(joinedOn: string, prefill: { departmentId?: string; groupId?: string } = {}): PersonDraft {
  return {
    step: 0,
    givenName: '',
    familyName: '',
    joinedOn,
    number: '',
    departmentId: prefill.departmentId ?? '',
    feeTypeId: '',
    groupIds: prefill.groupId ? [prefill.groupId] : [],
    roles: [],
    access: null,
    memberId: null,
  };
}

const isString = (v: unknown): v is string => typeof v === 'string';
const isStrings = (v: unknown): v is string[] => Array.isArray(v) && v.every(isString);

function toRoleChoice(v: unknown): RoleChoice | null {
  const o = (v ?? {}) as Record<string, unknown>;
  if (!isString(o.role) || !(o.department === undefined || isString(o.department))) return null;
  return o.department ? { role: o.role, department: o.department } : { role: o.role };
}

/** The draft of this tab, or null if there is none or it does not read as one. Unknown fields are dropped. */
export function readDraft(): PersonDraft | null {
  let raw: string | null;
  try {
    raw = window.sessionStorage.getItem(DRAFT_KEY);
  } catch {
    return null;
  }
  if (!raw) return null;
  let o: Record<string, unknown>;
  try {
    o = JSON.parse(raw) as Record<string, unknown>;
  } catch {
    return null;
  }
  if (typeof o !== 'object' || o === null) return null;
  const strings = ['givenName', 'familyName', 'joinedOn', 'number', 'departmentId', 'feeTypeId'] as const;
  if (!strings.every((k) => isString(o[k])) || !isStrings(o.groupIds) || !Array.isArray(o.roles)) return null;
  if (typeof o.step !== 'number' || !Number.isInteger(o.step) || o.step < 0 || o.step >= STEP_COUNT) return null;
  if (!(o.access === null || ACCESS_CHOICES.includes(o.access as AccessChoice))) return null;
  if (!(o.memberId === null || isString(o.memberId))) return null;
  const roles = o.roles.map(toRoleChoice);
  if (roles.some((r) => r === null)) return null;
  return {
    step: o.step,
    givenName: o.givenName as string,
    familyName: o.familyName as string,
    joinedOn: o.joinedOn as string,
    number: o.number as string,
    departmentId: o.departmentId as string,
    feeTypeId: o.feeTypeId as string,
    groupIds: o.groupIds,
    roles: roles as RoleChoice[],
    access: o.access as AccessChoice | null,
    memberId: o.memberId as string | null,
  };
}

/** Stores the draft; only the fields of PersonDraft, whatever else the object holds. */
export function writeDraft(d: PersonDraft): void {
  const only: PersonDraft = {
    step: d.step,
    givenName: d.givenName,
    familyName: d.familyName,
    joinedOn: d.joinedOn,
    number: d.number,
    departmentId: d.departmentId,
    feeTypeId: d.feeTypeId,
    groupIds: d.groupIds,
    roles: d.roles.map((r) => (r.department ? { role: r.role, department: r.department } : { role: r.role })),
    access: d.access,
    memberId: d.memberId,
  };
  try {
    window.sessionStorage.setItem(DRAFT_KEY, JSON.stringify(only));
  } catch {
    // Without storage the draft lives as long as the page.
  }
}

/** Drops the draft: on completion, "Not now" and signing out. */
export function clearDraft(): void {
  try {
    window.sessionStorage.removeItem(DRAFT_KEY);
  } catch {
    // Nothing was stored then.
  }
}

/** Modules whose rights handle the club's money; a role with one of them gets a notice in step 5. */
export const MONEY_MODULES = ['finanzen', 'beitraege', 'spenden'] as const;

export function handlesMoney(rights: readonly string[]): boolean {
  return rights.some((r) => MONEY_MODULES.some((m) => r.startsWith(`${m}.`)));
}

/** Why a step is left out: the account may not give roles or invite. */
export type SkipReason = 'noRolesWrite' | 'noInvite';

/**
 * The steps the account cannot use: without core.accounts.invite there is
 * no access, and so no role either (roles go to accounts); without
 * core.roles.write no role.
 */
export function skippedSteps({ rolesWrite, invite }: { rolesWrite: boolean; invite: boolean }): Partial<Record<StepKey, SkipReason>> {
  const out: Partial<Record<StepKey, SkipReason>> = {};
  if (!invite) {
    out.access = 'noInvite';
    out.roles = 'noInvite';
  } else if (!rolesWrite) out.roles = 'noRolesWrite';
  return out;
}

/** The next step from step in direction dir (+1 or -1) that is not skipped. */
export function moveStep(step: number, dir: 1 | -1, skipped: Partial<Record<StepKey, SkipReason>>): number {
  let next = step + dir;
  while (next > 0 && next < STEP_COUNT - 1 && skipped[STEP_KEYS[next]!]) next += dir;
  return Math.min(Math.max(next, 0), STEP_COUNT - 1);
}

/** Why a card of step 3 cannot be chosen. */
export type CardReason = 'onlyAdmin' | 'missingRights' | 'escalation' | 'builtin' | 'empty' | 'noDepartments';

/** One card of step 3: a template or an existing role, with what it gives. */
export interface RoleCard {
  /** The role id; for a template the id of the role it creates or is. */
  id: string;
  /** The name of the existing role; '' for a template to create (the page names it). */
  roleName: string;
  template: RoleTemplate | null;
  rights: string[];
  /** Asks "Für welche Abteilung?". */
  scoped: boolean;
  admin: boolean;
  /** null if it can be chosen. */
  reason: CardReason | null;
}

/**
 * The cards of step 3: the templates in the order of the core, then the
 * other roles by name, administration last. A template the club has as a
 * role shows that role. Whether the account may give one follows the rule
 * of the core (mayManage, the template's allowed); without departments a
 * role meant for one department cannot be chosen.
 */
export function roleCards(templates: readonly RoleTemplate[], roles: readonly Role[], grants: Grants, hasDepartments: boolean, lang: string): RoleCard[] {
  const byId = new Map(roles.map((r) => [r.id, r]));
  const reasonFor = (role: Role): CardReason | null => {
    if (mayManage(grants, role)) return null;
    return isAdminRole(role) ? 'onlyAdmin' : 'missingRights';
  };
  const cards: RoleCard[] = templates.map((tpl) => {
    const role = byId.get(tpl.id);
    let reason: CardReason | null;
    if (role) reason = reasonFor(role);
    else reason = tpl.allowed ? null : tpl.reason || 'escalation';
    if (!reason && tpl.scoped && !hasDepartments) reason = 'noDepartments';
    return {
      id: tpl.id,
      roleName: role?.name ?? '',
      template: tpl,
      rights: role ? role.rights : tpl.rights,
      scoped: tpl.scoped,
      admin: false,
      reason,
    };
  });
  const taken = new Set(templates.map((t) => t.id));
  const collator = new Intl.Collator(lang, { sensitivity: 'base', numeric: true });
  const rest = roles.filter((r) => !taken.has(r.id)).sort((a, b) => Number(isAdminRole(a)) - Number(isAdminRole(b)) || collator.compare(a.name, b.name));
  for (const role of rest) {
    cards.push({ id: role.id, roleName: role.name, template: null, rights: role.rights, scoped: false, admin: isAdminRole(role), reason: reasonFor(role) });
  }
  return cards;
}

/** The roles the invitation gives: none without access or when step 3 was left out. */
export function inviteRoles(d: PersonDraft, rolesAllowed: boolean): InviteRole[] {
  if (!rolesAllowed || d.access === null || d.access === 'none') return [];
  return d.roles.map((r) => (r.department ? { role: r.role, department: r.department } : { role: r.role }));
}

/** One write of the plan, in the order (a) templates, (b) the member, (c) groups, (d) the invitation. */
export type Task = { kind: 'template'; id: string } | { kind: 'member' } | { kind: 'group'; id: string } | { kind: 'invite' };

export function taskKey(t: Task): string {
  return t.kind === 'template' || t.kind === 'group' ? `${t.kind}:${t.id}` : t.kind;
}

/**
 * The writes of a draft: the templates still to create among the roles
 * the invitation gives, the member unless it exists (memberId), each
 * manual group and the invitation if access is wanted.
 */
export function planTasks(d: PersonDraft, roles: readonly InviteRole[], toCreate: ReadonlySet<string>): Task[] {
  const out: Task[] = [];
  for (const id of new Set(roles.map((r) => r.role))) if (toCreate.has(id)) out.push({ kind: 'template', id });
  if (!d.memberId) out.push({ kind: 'member' });
  for (const id of d.groupIds) out.push({ kind: 'group', id });
  if (d.access === 'mail' || d.access === 'link') out.push({ kind: 'invite' });
  return out;
}

/** Whether the plan writes something that needs a fresh confirmation (roles, invitation). */
export function needsConfirmation(tasks: readonly Task[]): boolean {
  return tasks.some((t) => t.kind === 'template' || t.kind === 'invite');
}

/**
 * Runs the tasks not in done, in order, and stops at the first failure.
 * It returns the keys done now (with those before) and the failed task.
 */
export async function runTasks<T = Task>(
  tasks: readonly T[],
  done: ReadonlySet<string>,
  exec: (t: T) => Promise<void>,
  keyOf: (t: T) => string = taskKey as unknown as (t: T) => string,
): Promise<{ done: Set<string>; failed: { task: T; error: unknown } | null }> {
  const now = new Set(done);
  for (const task of tasks) {
    if (now.has(keyOf(task))) continue;
    try {
      await exec(task);
    } catch (error) {
      return { done: now, failed: { task, error } };
    }
    now.add(keyOf(task));
  }
  return { done: now, failed: null };
}
