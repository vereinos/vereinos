// Roles of the core (/api/v1/roles): which role bundles which rights and
// which account holds which role. The rules in mayManage only explain what
// the core will refuse; the core decides (docs/rollen.md).
import { ADMIN_PATH } from './admin';
import { apiCall } from './api';
import { ApiError } from './auth';

const BASE = '/api/v1/roles';
const ME_RIGHTS = '/api/v1/me/rights';

export const ROLES_PATH = `${ADMIN_PATH}/rollen`;

/** The built-in role with every right, also those of modules installed later. */
export const ADMIN_ROLE = 'admin';

export const RIGHT_MEMBERS_READ = 'core.members.read';
export const RIGHT_MEMBERS_WRITE = 'core.members.write';
export const RIGHT_ACCOUNTS_READ = 'core.accounts.read';
export const RIGHT_ROLES_READ = 'core.roles.read';
export const RIGHT_ROLES_WRITE = 'core.roles.write';
export const RIGHT_ACCOUNTS_MANAGE = 'core.accounts.manage';

/** Rights of the core; each has a text under roles.right.<id with _ for .>. */
export const CORE_RIGHTS = [
  'core.members.read',
  'core.members.write',
  'core.roles.read',
  'core.roles.write',
  'core.accounts.read',
  'core.accounts.invite',
  'core.accounts.manage',
  'core.club.write',
  'core.system.read',
  'core.inbox.manage',
  'core.modules.manage',
  'core.privacy.manage',
  'core.ai.manage',
  'core.terminal.use',
  'core.mcp.use',
  'core.transport.apply',
  'core.departments.write',
  'core.guests.invite',
] as const;

/** Rights admin does not hold implicitly, only through a role that lists them (access.Explicit). */
export const EXPLICIT_RIGHTS: readonly string[] = ['core.mcp.use'];

export interface Role {
  id: string;
  name: string;
  builtin: boolean;
  /** Empty for admin, which holds every right implicitly. */
  rights: string[];
}

/** The effective rights of an account. */
export interface Grants {
  admin: boolean;
  rights: ReadonlySet<string>;
}

const isString = (v: unknown): v is string => typeof v === 'string';

function toRole(v: unknown): Role {
  const r = (v ?? {}) as Record<string, unknown>;
  if (
    !isString(r.id) ||
    !isString(r.name) ||
    typeof r.builtin !== 'boolean' ||
    !Array.isArray(r.rights) ||
    !r.rights.every(isString)
  ) {
    throw new ApiError(200, 'invalid_response');
  }
  return { id: r.id, name: r.name, builtin: r.builtin, rights: r.rights };
}

function toRoles(body: unknown): Role[] {
  const b = (body ?? {}) as { roles?: unknown };
  if (!Array.isArray(b.roles)) throw new ApiError(200, 'invalid_response');
  return b.roles.map(toRole);
}

function toStrings(body: unknown, key: string): string[] {
  const list = ((body ?? {}) as Record<string, unknown>)[key];
  if (!Array.isArray(list) || !list.every(isString)) throw new ApiError(200, 'invalid_response');
  return list;
}

const principalPath = (roleId: string, principal: string) =>
  `${BASE}/${encodeURIComponent(roleId)}/principals/${encodeURIComponent(principal)}`;

/** All roles, sorted by id. */
export async function listRoles(signal?: AbortSignal): Promise<Role[]> {
  return toRoles(await apiCall('GET', BASE, undefined, signal));
}

/** The roles of one account. */
export async function rolesOf(principal: string, signal?: AbortSignal): Promise<Role[]> {
  return toRoles(await apiCall('GET', `${BASE}?principal=${encodeURIComponent(principal)}`, undefined, signal));
}

/** Who holds a role (account ids; older databases may hold ids without an account). */
export async function principalsOf(roleId: string, signal?: AbortSignal): Promise<string[]> {
  return toStrings(await apiCall('GET', `${BASE}/${encodeURIComponent(roleId)}/principals`, undefined, signal), 'principals');
}

/** The catalogue of rights that roles can hold. */
export async function listRights(signal?: AbortSignal): Promise<string[]> {
  return toStrings(await apiCall('GET', `${BASE}/rights`, undefined, signal), 'rights');
}

/** Gives the role to the account; doing it twice changes nothing. */
export async function assignRole(roleId: string, principal: string): Promise<void> {
  await apiCall('PUT', principalPath(roleId, principal));
}

/** Takes the role from the account; doing it twice changes nothing. */
export async function unassignRole(roleId: string, principal: string): Promise<void> {
  await apiCall('DELETE', principalPath(roleId, principal));
}

/**
 * The core rights of the signed-in account (GET /api/v1/me/rights). Unlike
 * rolesOf it needs no right, so every account can learn what it may use.
 */
export async function ownGrants(signal?: AbortSignal): Promise<Grants> {
  const b = ((await apiCall('GET', ME_RIGHTS, undefined, signal)) ?? {}) as Record<string, unknown>;
  if (typeof b.admin !== 'boolean') throw new ApiError(200, 'invalid_response');
  return { admin: b.admin, rights: new Set(toStrings(b, 'rights')) };
}

/** admin holds every right but the explicit ones; otherwise the union of the rights of the roles. */
export function effectiveGrants(ownRoles: readonly Role[]): Grants {
  return {
    admin: ownRoles.some((r) => r.id === ADMIN_ROLE),
    rights: new Set(ownRoles.flatMap((r) => r.rights)),
  };
}

export function hasRight(grants: Grants, right: string): boolean {
  return (grants.admin && !EXPLICIT_RIGHTS.includes(right)) || grants.rights.has(right);
}

export const isAdminRole = (role: Role) => role.builtin || role.id === ADMIN_ROLE;

/**
 * Whether the core would let these grants give or take the role (docs/rollen.md,
 * "Schutz vor Rechteausweitung"): admin always; everyone else needs
 * core.roles.write, never admin, and every right of the role.
 */
export function mayManage(grants: Grants, role: Role): boolean {
  if (grants.admin) return true;
  if (!grants.rights.has(RIGHT_ROLES_WRITE) || isAdminRole(role)) return false;
  return role.rights.every((r) => grants.rights.has(r));
}

/** i18n key of a right's label, or null for rights without one (module rights). */
export function rightLabelKey(right: string): string | null {
  return (CORE_RIGHTS as readonly string[]).includes(right) ? `roles.right.${right.replaceAll('.', '_')}` : null;
}
