// Roles of the core (/api/v1/roles): which role bundles which rights and
// which account holds which role. The rules in mayManage only explain what
// the core will refuse; the core decides (docs/rollen.md).
import type { TFunction } from 'i18next';
import { ADMIN_PATH } from './admin';
import { apiCall } from './api';
import { ApiError } from './auth';

const BASE = '/api/v1/roles';
const ME_RIGHTS = '/api/v1/me/rights';

export const ROLES_PATH = `${ADMIN_PATH}/rollen`;
/** The page that creates a role. */
export const ROLE_NEW_PATH = `${ROLES_PATH}/neu`;
/** Query of ROLE_NEW_PATH that edits the role with the id "neu", whose own path is the one to create. */
export const EDIT_NEU_QUERY = 'bearbeiten';

/** The page that edits the role id. */
export function roleEditPath(id: string): string {
  return id === 'neu' ? `${ROLE_NEW_PATH}?${EDIT_NEU_QUERY}` : `${ROLES_PATH}/${encodeURIComponent(id)}`;
}

/** The built-in role with every right, also those of modules installed later. */
export const ADMIN_ROLE = 'admin';

export const RIGHT_MEMBERS_READ = 'core.members.read';
export const RIGHT_MEMBERS_WRITE = 'core.members.write';
export const RIGHT_ACCOUNTS_READ = 'core.accounts.read';
export const RIGHT_ROLES_READ = 'core.roles.read';
export const RIGHT_ROLES_WRITE = 'core.roles.write';
export const RIGHT_ACCOUNTS_MANAGE = 'core.accounts.manage';

/** Rights of the core; each has a title under roles.rightShort.<id with _ for .> and an explanation under roles.right.<…>. */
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
  'core.groups.read',
  'core.groups.write',
  'core.calendar.manage',
  'core.members.birthdate',
  'core.mail.broadcast',
  'core.mail.mandatory',
] as const;

/** Rights admin does not hold implicitly, only through a role that lists them (access.Explicit). */
export const EXPLICIT_RIGHTS: readonly string[] = ['core.mcp.use'];

export interface Role {
  id: string;
  name: string;
  builtin: boolean;
  /** Empty for admin, which holds every right implicitly. */
  rights: string[];
  /** Can be given for one department only (assignScoped); false when the core does not say. */
  scopable?: boolean;
}

/** The effective rights of an account. */
export interface Grants {
  admin: boolean;
  /** Held club-wide. */
  rights: ReadonlySet<string>;
  /**
   * Rights held only for some departments (each with its sub-departments),
   * never one of rights. Only hasRightSomewhere reads it.
   */
  scoped?: ReadonlyMap<string, readonly string[]>;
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
  const role: Role = { id: r.id, name: r.name, builtin: r.builtin, rights: r.rights };
  if (r.scopable !== undefined) {
    if (typeof r.scopable !== 'boolean') throw new ApiError(200, 'invalid_response');
    role.scopable = r.scopable;
  }
  return role;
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

/** Texts by language from a module manifest, e.g. {"de": "Imkerei", "en": "Beekeeping"}. */
export type Texts = Readonly<Record<string, string>>;

/** The module ID of the group of core rights; it has no name, the UI names it. */
export const CORE_GROUP = 'core';

/** A right of the catalogue. */
export interface CatalogRight {
  id: string;
  /** provides.right_names of the manifest, if the module gives one. */
  name?: Texts;
  /** Direct prerequisites: a role with this right must hold them too. */
  requires: string[];
}

/** The core rights or the rights of one module, as the catalogue orders them. */
export interface RightGroup {
  module: string;
  /** Name of the module from its manifest; none for the core. */
  name?: Texts;
  rights: CatalogRight[];
}

function toTexts(v: unknown): Texts | undefined {
  if (v === undefined) return undefined;
  if (typeof v !== 'object' || v === null || Array.isArray(v) || !Object.values(v).every(isString)) {
    throw new ApiError(200, 'invalid_response');
  }
  return v as Texts;
}

function toGroup(v: unknown): RightGroup {
  const g = (v ?? {}) as Record<string, unknown>;
  if (!isString(g.module) || !Array.isArray(g.rights)) throw new ApiError(200, 'invalid_response');
  const rights = g.rights.map((r: unknown): CatalogRight => {
    const o = (r ?? {}) as Record<string, unknown>;
    if (!isString(o.id)) throw new ApiError(200, 'invalid_response');
    // A core before the prerequisites sends none.
    const requires = o.requires === undefined ? [] : toStrings(o, 'requires');
    const name = toTexts(o.name);
    return name ? { id: o.id, name, requires } : { id: o.id, requires };
  });
  const name = toTexts(g.name);
  return name ? { module: g.module, name, rights } : { module: g.module, rights };
}

/** The catalogue by origin: core rights first, then each module with its names. */
export async function listRightGroups(signal?: AbortSignal): Promise<RightGroup[]> {
  const b = ((await apiCall('GET', `${BASE}/rights`, undefined, signal)) ?? {}) as Record<string, unknown>;
  if (!Array.isArray(b.groups)) throw new ApiError(200, 'invalid_response');
  return b.groups.map(toGroup);
}

/** The text for lang, else English; undefined without either. */
export function localText(texts: Texts | undefined, lang: string): string | undefined {
  return texts?.[lang] || texts?.en || undefined;
}

const rolePath = (id: string) => `${BASE}/${encodeURIComponent(id)}`;

/** One role; 404 not_found when it is gone. */
export async function getRole(id: string, signal?: AbortSignal): Promise<Role> {
  return toRole(await apiCall('GET', rolePath(id), undefined, signal));
}

/** Creates a role; the id cannot change afterwards. */
export async function createRole(id: string, name: string, rights: readonly string[]): Promise<Role> {
  return toRole(await apiCall('POST', BASE, { id, name, rights }));
}

export async function renameRole(id: string, name: string): Promise<Role> {
  return toRole(await apiCall('PATCH', rolePath(id), { name }));
}

/**
 * Gives the role exactly these rights. confirmReach confirms the reach the
 * core named in its last 409 confirmation_required (reachToConfirm).
 */
export async function setRoleRights(id: string, rights: readonly string[], confirmReach?: number): Promise<Role> {
  const body = confirmReach === undefined ? { rights } : { rights, confirm_reach: confirmReach };
  return toRole(await apiCall('PUT', `${rolePath(id)}/rights`, body));
}

/** Where a role of an account comes from: given directly, or through a group. */
export const ORIGIN_DIRECT = 'direct';
export const ORIGIN_GROUP_PREFIX = 'group:';

/** A role an account holds today, with where it comes from (direct and/or groups). */
export interface HeldRole extends Role {
  direct: boolean;
  /** Ids of the groups that give the role. */
  groupIds: string[];
}

/**
 * The roles an account holds today, directly and through groups, each with
 * its origins (GET /api/v1/roles?principal=).
 */
export async function rolesWithOrigins(principal: string, signal?: AbortSignal): Promise<HeldRole[]> {
  return toHeldRoles(await apiCall('GET', `${BASE}?principal=${encodeURIComponent(principal)}`, undefined, signal));
}

/** Everything GET /api/v1/roles?principal= says about one account. */
export interface PersonRoles {
  roles: HeldRole[];
  scoped: ScopedAssignment[];
}

/** The roles of an account with their origins and those given for one department, in one request. */
export async function personRoles(principal: string, signal?: AbortSignal): Promise<PersonRoles> {
  const body = await apiCall('GET', `${BASE}?principal=${encodeURIComponent(principal)}`, undefined, signal);
  return { roles: toHeldRoles(body), scoped: toPrincipalScoped(body, principal) };
}

function toHeldRoles(raw: unknown): HeldRole[] {
  const body = raw as { roles?: unknown } | undefined;
  if (!Array.isArray(body?.roles)) throw new ApiError(200, 'invalid_response');
  return body.roles.map((v: unknown): HeldRole => {
    const role = toRole(v);
    const raw = (v as Record<string, unknown>).origins;
    // A core before groups sends no origins: every role is direct then.
    const origins = raw === undefined ? [ORIGIN_DIRECT] : toStrings(v, 'origins');
    return {
      ...role,
      direct: origins.includes(ORIGIN_DIRECT),
      groupIds: origins.filter((o) => o.startsWith(ORIGIN_GROUP_PREFIX)).map((o) => o.slice(ORIGIN_GROUP_PREFIX.length)),
    };
  });
}

/** A group a role is bound to, with how many accounts it reaches today or later. */
export interface RoleGroupBinding {
  groupId: string;
  kind: 'manual' | 'rule';
  reach: number;
}

const groupBindingPath = (id: string, group: string) => `${rolePath(id)}/groups/${encodeURIComponent(group)}`;

/** The groups a role is bound to (GET /api/v1/roles/{id}/groups). */
export async function roleGroups(id: string, signal?: AbortSignal): Promise<RoleGroupBinding[]> {
  const body = (await apiCall('GET', `${rolePath(id)}/groups`, undefined, signal)) as { groups?: unknown };
  if (!Array.isArray(body?.groups)) throw new ApiError(200, 'invalid_response');
  return body.groups.map((v: unknown) => {
    const g = (v ?? {}) as Record<string, unknown>;
    if (!isString(g.group_id) || (g.kind !== 'manual' && g.kind !== 'rule') || typeof g.reach !== 'number') {
      throw new ApiError(200, 'invalid_response');
    }
    return { groupId: g.group_id, kind: g.kind, reach: g.reach };
  });
}

/**
 * Binds the role to a group. Without confirmReach it sends no body; the
 * core may answer 409 confirmation_required with the reach to confirm.
 */
export async function bindGroup(id: string, group: string, confirmReach?: number): Promise<void> {
  await apiCall('PUT', groupBindingPath(id, group), confirmReach === undefined ? undefined : { confirm_reach: confirmReach });
}

export async function unbindGroup(id: string, group: string): Promise<void> {
  await apiCall('DELETE', groupBindingPath(id, group));
}

/**
 * The reach the core asks to confirm (409 confirmation_required with
 * reach), or null for any other error. The client never makes it up.
 */
export function reachToConfirm(err: unknown): number | null {
  if (!(err instanceof ApiError) || err.status !== 409 || err.code !== 'confirmation_required') return null;
  const reach = (err.body as { reach?: unknown } | undefined)?.reach;
  return typeof reach === 'number' && Number.isInteger(reach) && reach >= 0 ? reach : null;
}

/**
 * The sensitive rights that make the core ask to confirm the reach (409
 * confirmation_required with rights, roles.Sensitive), in its order; []
 * for any other error or an answer without them.
 */
export function rightsToConfirm(err: unknown): string[] {
  if (reachToConfirm(err) === null) return [];
  const rights = ((err as ApiError).body as { rights?: unknown } | undefined)?.rights;
  return Array.isArray(rights) ? rights.filter((r): r is string => typeof r === 'string') : [];
}

/** Deletes the role; the core takes it from every account and records that. */
export async function deleteRole(id: string): Promise<void> {
  await apiCall('DELETE', rolePath(id));
}

/** Pattern of a role id in the core (docs/rollen.md). */
export const ROLE_ID_PATTERN = /^[a-z][a-z0-9-]{1,31}$/;
export const ROLE_ID_MAX = 32;
/** Reserved for the path of the catalogue, /api/v1/roles/rights. */
export const RESERVED_ROLE_ID = 'rights';
export const ROLE_NAME_MAX = 64;

/**
 * An id for a new role from its name: lowercase, umlauts as ae/oe/ue, ß as
 * ss, other accents dropped, everything else a dash. It starts with a
 * letter (leading digits move to the end, "2. Vorsitz" → "vorsitz-2"), has
 * at most 32 characters and is never the reserved "rights".
 */
export function suggestRoleId(name: string): string {
  let id = name
    .toLowerCase()
    .replaceAll('ä', 'ae')
    .replaceAll('ö', 'oe')
    .replaceAll('ü', 'ue')
    .replaceAll('ß', 'ss')
    .normalize('NFD')
    .replace(/\p{M}/gu, '')
    .replace(/[^a-z0-9]+/g, '-')
    .replace(/^-+|-+$/g, '');
  const lead = /^[0-9-]+/.exec(id)?.[0];
  if (lead && lead.length < id.length) id = `${id.slice(lead.length)}-${lead.replace(/-+$/, '')}`;
  else if (lead) id = '';
  id = id.slice(0, ROLE_ID_MAX).replace(/-+$/, '');
  return id === RESERVED_ROLE_ID ? `${id}-role` : id;
}

/**
 * Whether the core would let these grants give the right to a role or take
 * it away: admin may grant every right, also the explicit ones; everyone
 * else only rights they hold (docs/rollen.md, "Schutz vor Rechteausweitung").
 */
export function rightsGrantable(grants: Grants, right: string): boolean {
  return grants.admin || grants.rights.has(right);
}

/** Gives the role to the account; doing it twice changes nothing. */
export async function assignRole(roleId: string, principal: string): Promise<void> {
  await apiCall('PUT', principalPath(roleId, principal));
}

/** Takes the role from the account; doing it twice changes nothing. */
export async function unassignRole(roleId: string, principal: string): Promise<void> {
  await apiCall('DELETE', principalPath(roleId, principal));
}

/** A role given to an account for one department and its sub-departments. */
export interface ScopedAssignment {
  role: string;
  principal: string;
  department: string;
}

const scopedPath = (roleId: string, principal: string, department: string) =>
  `${rolePath(roleId)}/scoped/${encodeURIComponent(principal)}/${encodeURIComponent(department)}`;

/** Gives the role to the account for the department and its sub-departments; doing it twice changes nothing. */
export async function assignScoped(roleId: string, principal: string, department: string): Promise<void> {
  await apiCall('PUT', scopedPath(roleId, principal, department));
}

/** Takes the role for the department from the account; doing it twice changes nothing. */
export async function unassignScoped(roleId: string, principal: string, department: string): Promise<void> {
  await apiCall('DELETE', scopedPath(roleId, principal, department));
}

function toScoped(body: unknown, fill: (o: Record<string, unknown>) => ScopedAssignment | null): ScopedAssignment[] {
  const list = ((body ?? {}) as Record<string, unknown>).scoped;
  // A core before part 4-ii sends no scoped with the roles of an account.
  if (list === undefined) return [];
  if (!Array.isArray(list)) throw new ApiError(200, 'invalid_response');
  return list.map((v: unknown) => {
    const a = fill((v ?? {}) as Record<string, unknown>);
    if (!a) throw new ApiError(200, 'invalid_response');
    return a;
  });
}

/** The roles an account holds for one department (GET /api/v1/roles?principal=). */
export async function scopedOf(principal: string, signal?: AbortSignal): Promise<ScopedAssignment[]> {
  return toPrincipalScoped(await apiCall('GET', `${BASE}?principal=${encodeURIComponent(principal)}`, undefined, signal), principal);
}

function toPrincipalScoped(body: unknown, principal: string): ScopedAssignment[] {
  return toScoped(body, (o) => (isString(o.role) && isString(o.department) ? { role: o.role, principal, department: o.department } : null));
}

/** An account holding a role club-wide today, with where it comes from. */
export interface Holder {
  principal: string;
  role: string;
  direct: boolean;
  /** Ids of the groups that give the role. */
  groupIds: string[];
}

/** Every role with who holds it, club-wide and for a department, as GET /api/v1/roles?holders=1 answers. */
export interface RoleHolders {
  roles: Role[];
  holders: Holder[];
  scoped: ScopedAssignment[];
}

/**
 * All roles and all their holders in one request (GET /api/v1/roles?holders=1):
 * only ids, no names; for the list of people.
 */
export async function listHolders(signal?: AbortSignal): Promise<RoleHolders> {
  const body = await apiCall('GET', `${BASE}?holders=1`, undefined, signal);
  const raw = ((body ?? {}) as Record<string, unknown>).holders;
  if (!Array.isArray(raw)) throw new ApiError(200, 'invalid_response');
  const holders = raw.map((v: unknown): Holder => {
    const o = (v ?? {}) as Record<string, unknown>;
    if (!isString(o.principal) || !isString(o.role)) throw new ApiError(200, 'invalid_response');
    const origins = toStrings(o, 'origins');
    return {
      principal: o.principal,
      role: o.role,
      direct: origins.includes(ORIGIN_DIRECT),
      groupIds: origins.filter((x) => x.startsWith(ORIGIN_GROUP_PREFIX)).map((x) => x.slice(ORIGIN_GROUP_PREFIX.length)),
    };
  });
  const scoped = toScoped(body, (o) =>
    isString(o.principal) && isString(o.role) && isString(o.department) ? { role: o.role, principal: o.principal, department: o.department } : null,
  );
  return { roles: toRoles(body), holders, scoped };
}

/** Who holds the role for which department (GET /api/v1/roles/{id}/scoped). */
export async function scopedOfRole(roleId: string, signal?: AbortSignal): Promise<ScopedAssignment[]> {
  const body = await apiCall('GET', `${rolePath(roleId)}/scoped`, undefined, signal);
  if (!Array.isArray((body as { scoped?: unknown } | undefined)?.scoped)) throw new ApiError(200, 'invalid_response');
  return toScoped(body, (o) =>
    isString(o.principal) && isString(o.department) ? { role: roleId, principal: o.principal, department: o.department } : null,
  );
}

/**
 * The core rights of the signed-in account (GET /api/v1/me/rights). Unlike
 * rolesOf it needs no right, so every account can learn what it may use.
 */
export async function ownGrants(signal?: AbortSignal): Promise<Grants> {
  const b = ((await apiCall('GET', ME_RIGHTS, undefined, signal)) ?? {}) as Record<string, unknown>;
  if (typeof b.admin !== 'boolean') throw new ApiError(200, 'invalid_response');
  const grants: Grants = { admin: b.admin, rights: new Set(toStrings(b, 'rights')) };
  if (b.scoped === undefined) return grants;
  if (typeof b.scoped !== 'object' || b.scoped === null || Array.isArray(b.scoped)) throw new ApiError(200, 'invalid_response');
  const scoped = new Map<string, string[]>();
  for (const [right, depts] of Object.entries(b.scoped)) {
    if (!Array.isArray(depts) || !depts.every(isString)) throw new ApiError(200, 'invalid_response');
    // A right held club-wide is never narrowed by a scope.
    if (depts.length > 0 && !grants.rights.has(right)) scoped.set(right, depts);
  }
  return { ...grants, scoped };
}

/** admin holds every right but the explicit ones; otherwise the union of the rights of the roles. */
export function effectiveGrants(ownRoles: readonly Role[]): Grants {
  return {
    admin: ownRoles.some((r) => r.id === ADMIN_ROLE),
    rights: new Set(ownRoles.flatMap((r) => r.rights)),
  };
}

/**
 * The own grants as the core counts them: admin, or the rights of the own
 * roles that are in the catalogue (a stored right of a removed module
 * gives nothing).
 */
export function catalogGrants(own: readonly Role[], groups: readonly RightGroup[]): Grants {
  const catalog = new Set(groups.flatMap((g) => g.rights.map((r) => r.id)));
  const g = effectiveGrants(own);
  return { admin: g.admin, rights: new Set([...g.rights].filter((r) => catalog.has(r))) };
}

/** Whether the grants hold right club-wide. */
export function hasRight(grants: Grants, right: string): boolean {
  return (grants.admin && !EXPLICIT_RIGHTS.includes(right)) || grants.rights.has(right);
}

/**
 * Whether the grants hold right club-wide or for at least one department.
 * Only the places that the core filters by scope ask this; every other
 * place stays with hasRight.
 */
export function hasRightSomewhere(grants: Grants, right: string): boolean {
  return hasRight(grants, right) || (grants.scoped?.get(right)?.length ?? 0) > 0;
}

/** The departments where the grants hold right only within a scope; [] when held club-wide or not at all. */
export function scopeOf(grants: Grants, right: string): readonly string[] {
  return hasRight(grants, right) ? [] : (grants.scoped?.get(right) ?? []);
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

const isCoreRight = (right: string) => (CORE_RIGHTS as readonly string[]).includes(right);

/** i18n key of a right's explanation, or null for rights without one (module rights). */
export function rightLabelKey(right: string): string | null {
  return isCoreRight(right) ? `roles.right.${right.replaceAll('.', '_')}` : null;
}

/** i18n key of a right's short title, or null for rights without one (module rights). */
export function rightShortKey(right: string): string | null {
  return isCoreRight(right) ? `roles.rightShort.${right.replaceAll('.', '_')}` : null;
}

/**
 * The one explanation which roles can be given for a department, with the
 * names of the rights as the role editor shows them. Dialog, editor and
 * error texts append it instead of saying it each in their own words.
 */
export function scopeRuleText(t: TFunction): string {
  return t('roles.scopeRule', { read: t(rightShortKey(RIGHT_MEMBERS_READ)!), write: t(rightShortKey(RIGHT_MEMBERS_WRITE)!) });
}

/** The direct prerequisites of every right of the catalogue. */
export type Requirements = ReadonlyMap<string, readonly string[]>;

export function requirementsOf(groups: readonly RightGroup[]): Requirements {
  return new Map(groups.flatMap((g) => g.rights.map((r) => [r.id, r.requires] as const)));
}

/**
 * Every prerequisite of rights, also those of prerequisites, without the
 * rights themselves; only rights of the catalogue count, as in the core.
 */
export function prerequisites(rights: Iterable<string>, reqs: Requirements): Set<string> {
  const start = new Set(rights);
  const out = new Set<string>();
  const todo = [...start];
  while (todo.length > 0) {
    for (const q of reqs.get(todo.pop()!) ?? []) {
      if (!reqs.has(q) || out.has(q) || start.has(q)) continue;
      out.add(q);
      todo.push(q);
    }
  }
  return out;
}

/**
 * The rights of chosen that need right, directly or through another
 * right: what has to go when right goes.
 */
export function dependents(right: string, chosen: Iterable<string>, reqs: Requirements): string[] {
  return [...chosen].filter((r) => r !== right && prerequisites([r], reqs).has(right));
}

/**
 * The rights with every missing prerequisite added, and which were added:
 * a role stored before the prerequisites opens complete in the editor.
 */
export function fillGaps(rights: readonly string[], reqs: Requirements): { rights: Set<string>; added: string[] } {
  const added = [...prerequisites(rights, reqs)];
  return { rights: new Set([...rights, ...added]), added };
}
