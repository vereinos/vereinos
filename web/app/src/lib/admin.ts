// The administration area of the app (/verwaltung): which rights open it
// and where its pages live. Only the UI follows these rules; every API of
// the core checks its own right.
// No value import of ./roles: it takes ADMIN_PATH from here.
import type { Grants } from './roles';

export const ADMIN_PATH = '/verwaltung';
/** Overview of the club settings: setup wizard and domain. */
export const CLUB_PATH = `${ADMIN_PATH}/verein`;

/**
 * Rights that open the administration area; access.AdminRights in the core.
 * Module rights never count here, with two exceptions: the right of an export
 * kind opens overview and export (useExportAccess), that of a list to import
 * overview and import (useImportAccess).
 */
export const ADMIN_RIGHTS = [
  'core.members.read',
  'core.members.write',
  'core.accounts.read',
  'core.accounts.invite',
  'core.accounts.manage',
  'core.roles.read',
  'core.roles.write',
  'core.club.write',
  'core.system.read',
  'core.inbox.manage',
  'core.modules.manage',
  'core.privacy.manage',
  'core.ai.manage',
  'core.terminal.use',
  'core.transport.apply',
  'core.departments.write',
  'core.groups.read',
  'core.groups.write',
  'core.mail.broadcast',
  'core.mail.mandatory',
] as const;

export function hasAnyRight(grants: Grants, rights: readonly string[]): boolean {
  return grants.admin || rights.some((r) => grants.rights.has(r));
}

/**
 * Rights that also open the administration when held only for some
 * departments: the core filters the members by the scope. Every other
 * right counts club-wide only. access.ScopedAdminRights in the core, which
 * shows the tile "Verwaltung" of the app grid by the same rule.
 */
export const SCOPED_ADMIN_RIGHTS = ['core.members.read', 'core.mail.broadcast'] as const;

/** hasAnyRight, or one of rights held for at least one department (Grants.scoped). */
export function hasAnyRightSomewhere(grants: Grants, rights: readonly string[]): boolean {
  return hasAnyRight(grants, rights) || rights.some((r) => (grants.scoped?.get(r)?.length ?? 0) > 0);
}

/** Whether the grants open the administration area: an admin right, or a scoped admin right within a scope. */
export function mayAdminister(grants: Grants): boolean {
  return hasAnyRight(grants, ADMIN_RIGHTS) || hasAnyRightSomewhere(grants, SCOPED_ADMIN_RIGHTS);
}

/** Whether pathname lies in the administration area. */
export function isAdminPath(pathname: string): boolean {
  return pathname === ADMIN_PATH || pathname.startsWith(`${ADMIN_PATH}/`);
}
