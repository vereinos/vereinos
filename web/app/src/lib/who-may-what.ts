// "Who may do what?": the functions of the club by person, and by module
// which functions and people work with it. Pure functions only, put
// together in the browser from the answers of the core (roles with their
// holders, accounts, departments, groups). Names stay in memory, never in
// URLs, storage or logs.
import type { TFunction } from 'i18next';
import { ADMIN_PATH } from './admin';
import type { AdminAccount } from './accounts';
import type { Department } from './departments';
import type { Group } from './groups';
import { isAdminRole, type RightGroup, type Role, type RoleHolders } from './roles';

export const WHO_MAY_WHAT_PATH = `${ADMIN_PATH}/wer-darf-was`;

/**
 * Where a function of a person comes from: given directly, through a group
 * (name null without core.groups.read or for a group the list lacks) or
 * for one department only (name null for one the list lacks).
 */
export type Origin =
  | { kind: 'direct' }
  | { kind: 'group'; id: string; name: string | null }
  | { kind: 'scoped'; id: string; name: string | null };

/** The origin in words, never with an ID: "direkt", "über Gruppe X", "nur Abteilung Y". */
export function originText(t: TFunction, o: Origin): string {
  if (o.kind === 'direct') return t('whoMayWhat.origin.direct');
  if (o.kind === 'group') return o.name ? t('whoMayWhat.origin.group', { group: o.name }) : t('whoMayWhat.origin.someGroup');
  return o.name ? t('whoMayWhat.origin.scoped', { department: o.name }) : t('whoMayWhat.origin.someDepartment');
}

export interface OverviewRow {
  account: string;
  name: string;
  /** Origins by role id; a role the person does not hold is missing. */
  cells: Record<string, Origin[]>;
}

export interface Overview {
  /** The functions someone of the rows holds, Administration first, then by name. */
  columns: Role[];
  rows: OverviewRow[];
  /** Other accounts of people, without a function or locked; counted, never named. */
  others: number;
  /** Guest accounts; counted, never named. */
  guests: number;
}

export interface OverviewInput {
  roles: readonly Role[];
  holders: Pick<RoleHolders, 'holders' | 'scoped'>;
  accounts: readonly AdminAccount[];
  /** null when they could not be read: departments are then unnamed. */
  departments: readonly Department[] | null;
  /** null without core.groups.read: groups are then unnamed. */
  groups: readonly Group[] | null;
  /** With a department: only the functions given for it or one above it. */
  department?: string;
  language?: string;
}

/** The department and every department above it; only the id for one the list lacks. */
export function departmentAndAbove(departments: readonly Department[] | null, id: string): Set<string> {
  const byId = new Map((departments ?? []).map((d) => [d.id, d]));
  const out = new Set<string>();
  // The bound keeps a broken answer with a cycle finite.
  for (let cur: string | null = id; cur !== null && !out.has(cur) && out.size <= byId.size; cur = byId.get(cur)?.parentId ?? null) out.add(cur);
  return out;
}

/** Administration first, then by name in the order of the language. */
export function byFunctionName(language = 'de') {
  const collator = new Intl.Collator(language, { sensitivity: 'base', numeric: true });
  return (a: Role, b: Role) => Number(isAdminRole(b)) - Number(isAdminRole(a)) || collator.compare(a.name, b.name) || a.id.localeCompare(b.id);
}

/** The origins of the functions by account and role, without the roles the list lacks. */
function originsByAccount(input: Pick<OverviewInput, 'roles' | 'holders' | 'departments' | 'groups' | 'department' | 'language'>) {
  const { roles, holders, departments, groups, department } = input;
  const known = new Set(roles.map((r) => r.id));
  const groupName = new Map((groups ?? []).map((g) => [g.id, g.name]));
  const deptName = new Map((departments ?? []).map((d) => [d.id, d.name]));
  const within = department ? departmentAndAbove(departments, department) : null;
  const out = new Map<string, Map<string, Origin[]>>();
  const add = (principal: string, role: string, origin: Origin) => {
    if (!known.has(role)) return;
    const cells = out.get(principal) ?? new Map<string, Origin[]>();
    cells.set(role, [...(cells.get(role) ?? []), origin]);
    out.set(principal, cells);
  };
  if (!within) {
    for (const h of holders.holders) {
      if (h.direct) add(h.principal, h.role, { kind: 'direct' });
      for (const g of h.groupIds) add(h.principal, h.role, { kind: 'group', id: g, name: groups ? (groupName.get(g) ?? null) : null });
    }
  }
  for (const s of holders.scoped) {
    if (within && !within.has(s.department)) continue;
    add(s.principal, s.role, { kind: 'scoped', id: s.department, name: deptName.get(s.department) ?? null });
  }
  const collator = new Intl.Collator(input.language ?? 'de', { sensitivity: 'base', numeric: true });
  const rank = { direct: 0, group: 1, scoped: 2 } as const;
  const label = (o: Origin) => (o.kind === 'direct' ? '' : (o.name ?? ''));
  for (const cells of out.values()) {
    for (const list of cells.values()) list.sort((a, b) => rank[a.kind] - rank[b.kind] || collator.compare(label(a), label(b)));
  }
  return out;
}

/**
 * The overview: one row per active account of a person with at least one
 * function, sorted by name, and one column per function someone of them
 * holds. Locked accounts and guests never get a row; they are counted.
 */
export function buildOverview(input: OverviewInput): Overview {
  const language = input.language ?? 'de';
  const origins = originsByAccount(input);
  const collator = new Intl.Collator(language, { sensitivity: 'base', numeric: true });
  const rows: OverviewRow[] = [];
  let others = 0;
  let guests = 0;
  for (const a of input.accounts) {
    if (a.kind === 'guest') {
      guests++;
      continue;
    }
    const cells = origins.get(a.id);
    if (a.status !== 'active' || !cells || cells.size === 0) {
      others++;
      continue;
    }
    rows.push({ account: a.id, name: a.displayName, cells: Object.fromEntries(cells) });
  }
  rows.sort((a, b) => collator.compare(a.name, b.name) || a.account.localeCompare(b.account));
  const held = new Set(rows.flatMap((r) => Object.keys(r.cells)));
  const columns = input.roles.filter((r) => held.has(r.id)).sort(byFunctionName(language));
  return { columns, rows, others, guests };
}

/** A holder of a function that works with a module. */
export interface ModuleHolder {
  principal: string;
  origins: Origin[];
}

/** A function that works with a module: its rights of the module, in catalogue order, and who holds it. */
export interface ModuleFunction {
  role: Role;
  /** Administration: may do everything in the module, without rights of its own. */
  admin: boolean;
  rights: string[];
  holders: ModuleHolder[];
}

/**
 * The functions with at least one right of the module (by the group of the
 * catalogue), Administration first as its own line, each with its holders
 * club-wide and for a department. A function with no right of the module
 * is left out.
 */
export function modulePeople(
  moduleId: string,
  catalog: readonly RightGroup[],
  roles: readonly Role[],
  holders: Pick<RoleHolders, 'holders' | 'scoped'>,
  names: { departments?: readonly Department[] | null; groups?: readonly Group[] | null; language?: string } = {},
): ModuleFunction[] {
  const moduleRights = catalog.find((g) => g.module === moduleId)?.rights.map((r) => r.id) ?? [];
  const origins = originsByAccount({ roles, holders, departments: names.departments ?? null, groups: names.groups ?? null, language: names.language });
  const out: ModuleFunction[] = [];
  for (const role of [...roles].sort(byFunctionName(names.language))) {
    const admin = isAdminRole(role);
    const rights = admin ? [] : moduleRights.filter((r) => role.rights.includes(r));
    if (!admin && rights.length === 0) continue;
    const list: ModuleHolder[] = [];
    for (const [principal, cells] of origins) {
      const o = cells.get(role.id);
      if (o) list.push({ principal, origins: o });
    }
    out.push({ role, admin, rights, holders: list });
  }
  return out;
}
