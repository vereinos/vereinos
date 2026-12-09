// What a person may do, computed in the browser from the roles the core
// names for the account (GET /api/v1/roles?principal=) and the catalogue
// of rights, the way the core counts them: the union of the rights of every
// role; admin holds every right of the catalogue but the explicit ones; a
// right outside the catalogue (removed module) gives nothing. It only
// explains; the core decides.
import { CORE_GROUP, EXPLICIT_RIGHTS, isAdminRole, type HeldRole, type RightGroup, type Role } from './roles';

/** Why the person holds a right: a role given directly, a group, or a role for one department. */
export type RightReason =
  | { kind: 'role'; role: string }
  /** group is null when the name may not be shown. */
  | { kind: 'group'; id: string; group: string | null }
  | { kind: 'scoped'; role: string; department: string };

/** A role given for one department, with the department as the page names it. */
export interface ScopedRole {
  role: Role;
  department: string;
}

export interface PersonRightsInput {
  roles: readonly HeldRole[];
  scoped: readonly ScopedRole[];
  catalog: readonly RightGroup[];
  /** The name of a group, or null when it may not be shown. */
  groupName: (id: string) => string | null;
}

/**
 * Whether a member with this leaving date has left by today (both
 * YYYY-MM-DD): roles for a department then no longer count, as in the core
 * (left_on > today keeps them).
 */
export function hasLeft(leftOn: string | null | undefined, today: string): boolean {
  return !!leftOn && leftOn <= today;
}

/** The core rights whose absence the page names first, in this order. */
export const NOT_PRIORITY = [
  'core.members.write',
  'core.roles.write',
  'core.accounts.manage',
  'core.club.write',
  'core.modules.manage',
  'core.system.read',
] as const;

/** At most this many entries of NOT_PRIORITY. */
export const NOT_MAX = 5;

function rightsOf(role: Role, catalog: readonly RightGroup[]): string[] {
  const all = catalog.flatMap((g) => g.rights.map((r) => r.id));
  if (isAdminRole(role)) return all.filter((r) => !EXPLICIT_RIGHTS.includes(r));
  const known = new Set(all);
  return role.rights.filter((r) => known.has(r));
}

const reasonKey = (r: RightReason) => (r.kind === 'role' ? `role:${r.role}` : r.kind === 'group' ? `group:${r.id}` : `scoped:${r.role}:${r.department}`);

/** Every right the person holds, each with all its reasons, in the order they were found. */
export function personRights({ roles, scoped, catalog, groupName }: PersonRightsInput): Map<string, RightReason[]> {
  const out = new Map<string, RightReason[]>();
  const add = (rights: readonly string[], reason: RightReason) => {
    for (const right of rights) {
      const list = out.get(right) ?? [];
      if (!list.some((r) => reasonKey(r) === reasonKey(reason))) out.set(right, [...list, reason]);
    }
  };
  for (const role of roles) {
    const rights = rightsOf(role, catalog);
    if (role.direct) add(rights, { kind: 'role', role: role.name });
    for (const id of role.groupIds) add(rights, { kind: 'group', id, group: groupName(id) });
  }
  for (const { role, department } of scoped) add(rightsOf(role, catalog), { kind: 'scoped', role: role.name, department });
  return out;
}

/** What the person may not do: missing rights of NOT_PRIORITY (at most NOT_MAX) and installed modules without any right. */
export function notAllowed(held: ReadonlyMap<string, unknown>, catalog: readonly RightGroup[]): { rights: string[]; modules: string[] } {
  const rights = NOT_PRIORITY.filter((r) => !held.has(r)).slice(0, NOT_MAX);
  const modules = catalog
    .filter((g) => g.module !== CORE_GROUP && g.rights.length > 0 && !g.rights.some((r) => held.has(r.id)))
    .map((g) => g.module);
  return { rights, modules };
}
