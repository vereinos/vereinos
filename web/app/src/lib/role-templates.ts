// Ready-made roles of the core (/api/v1/role-templates): Vorsitz,
// Kassenwart and the like, completed by the suggested roles of installed
// modules. The core says whether the account may take one over; the page
// only shows it (docs/rollen.md, "Funktionsvorlagen").
import { apiCall } from './api';
import { ApiError } from './auth';

const BASE = '/api/v1/role-templates';

/** The IDs of the templates the core knows today; each has texts under roles.templates.<id>. */
export const TEMPLATE_IDS = ['vorstand', 'kassenwart', 'schriftfuehrung', 'abteilungsleitung', 'abteilungskassierer', 'kassenpruefer'] as const;

export interface RoleTemplate {
  id: string;
  /** Meant to be given for one department only. */
  scoped: boolean;
  /** Every right the role gets: core rights and those of installed modules. */
  rights: string[];
  state: 'create' | 'extend' | 'present';
  /** The rights the existing role lacks; all of them for "create". */
  missing: string[];
  /** Name and rights of the existing role; '' and [] for "create". */
  roleName: string;
  roleRights: string[];
  /** How many people hold the existing role. */
  holders: number;
  allowed: boolean;
  /** Why not: rights the account lacks, built in, or no right at all (no fitting module installed). */
  reason: '' | 'escalation' | 'builtin' | 'empty';
}

/** Module rights that move or release money; finanzen.bestaetigen confirms approvals as the second person. */
const MONEY_RIGHTS = ['finanzen.buchen', 'finanzen.abschliessen', 'finanzen.teilkasse', 'beitraege.einziehen'];
const CONFIRM_RIGHT = 'finanzen.bestaetigen';

/** Whether a template is about money: 'confirm' if it confirms approvals, 'book' if it books or collects, else null. */
export function moneyKind(rights: readonly string[]): 'confirm' | 'book' | null {
  if (rights.includes(CONFIRM_RIGHT)) return 'confirm';
  return rights.some((r) => MONEY_RIGHTS.includes(r)) ? 'book' : null;
}

const isStrings = (v: unknown): v is string[] => Array.isArray(v) && v.every((x) => typeof x === 'string');

function toTemplate(v: unknown): RoleTemplate {
  const o = (v ?? {}) as Record<string, unknown>;
  if (
    typeof o.id !== 'string' ||
    typeof o.scoped !== 'boolean' ||
    !isStrings(o.rights) ||
    (o.state !== 'create' && o.state !== 'extend' && o.state !== 'present') ||
    !isStrings(o.missing) ||
    typeof o.role_name !== 'string' ||
    !isStrings(o.role_rights) ||
    typeof o.holders !== 'number' ||
    !Number.isInteger(o.holders) ||
    o.holders < 0 ||
    typeof o.allowed !== 'boolean' ||
    (o.reason !== '' && o.reason !== 'escalation' && o.reason !== 'builtin' && o.reason !== 'empty')
  ) {
    throw new ApiError(200, 'invalid_response');
  }
  return {
    id: o.id,
    scoped: o.scoped,
    rights: o.rights,
    state: o.state,
    missing: o.missing,
    roleName: o.role_name,
    roleRights: o.role_rights,
    holders: o.holders,
    allowed: o.allowed,
    reason: o.reason,
  };
}

/** The templates the core knows that the page has texts for, in the order of the core. */
export async function listRoleTemplates(signal?: AbortSignal): Promise<RoleTemplate[]> {
  const body = ((await apiCall('GET', BASE, undefined, signal)) ?? {}) as { templates?: unknown };
  if (!Array.isArray(body.templates)) throw new ApiError(200, 'invalid_response');
  return body.templates.map(toTemplate).filter((tpl) => (TEMPLATE_IDS as readonly string[]).includes(tpl.id));
}

/**
 * Takes a template over: creates the role with name, or adds the missing
 * rights to the existing role as the page saw it. 409 changed when the
 * role or the template changed meanwhile; 409 confirmation_required when
 * completing reaches a rule group, confirmed with confirmReach
 * (useReachConfirm).
 */
export async function applyRoleTemplate(tpl: RoleTemplate, name: string, confirmReach?: number): Promise<void> {
  const body =
    tpl.state === 'create' ? { name, rights: tpl.rights }
    : confirmReach === undefined ? { rights: tpl.rights, from_name: tpl.roleName, from_rights: tpl.roleRights }
    : { rights: tpl.rights, from_name: tpl.roleName, from_rights: tpl.roleRights, confirm_reach: confirmReach };
  await apiCall('POST', `${BASE}/${encodeURIComponent(tpl.id)}`, body);
}
