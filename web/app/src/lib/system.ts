// The state of the server (GET /api/v1/system/health, docs/systemzustand.md):
// one check each for backup, its copy off-site, certificates, disk space, modules and core
// update with level, code and since when, and the error list since the
// last start of the core. Needs core.system.read.
import { ADMIN_PATH } from './admin';
import { apiCall } from './api';
import { ApiError } from './auth';

export const SYSTEM_PATH = `${ADMIN_PATH}/system`;
const HEALTH = '/api/v1/system/health';

export const LEVELS = ['ok', 'warn', 'error', 'unknown'] as const;
export type Level = (typeof LEVELS)[number];

/** IDs of the checks; each has a name under system.check.<id>. */
export const CHECK_IDS = ['backup', 'backup_offsite', 'tls', 'disk', 'modules', 'core_update'] as const;

/**
 * Every code of the core (package syshealth) and of the error list; each
 * has a text under system.code.<code> in de and en, and the error list one
 * without placeholders (system.event.<code> or system.code.<code>; a vitest
 * checks both).
 */
export const CODES = [
  'ok',
  'backup_missing',
  'backup_stale',
  'backup_failed',
  'backup_unreadable',
  'offsite_off',
  'offsite_missing',
  'offsite_stale',
  'offsite_failed',
  'tls_off',
  'tls_pending',
  'tls_paused',
  'tls_expiring',
  'tls_unreadable',
  'disk_low',
  'disk_unreadable',
  'disk_unsupported',
  'module_down',
  'module_update',
  'supervisor_unreachable',
  'supervisor_off',
  'update_not_configured',
  'core_update_available',
  'update_check_failed',
  'structure_conflict',
  'structure_invalid',
  'too_many_structure_steps',
] as const;

/** Areas of the error list: the checks and the transport; each has a name under system.area.<area>. */
export const AREAS = [...CHECK_IDS, 'transport'] as const;

export interface Check {
  id: string;
  level: Level;
  code: string;
  since: Date;
  /** Numbers, a module ID or a code; never a path or host. */
  detail: Record<string, string>;
}

export interface SystemEvent {
  at: Date;
  area: string;
  code: string;
}

export interface Health {
  status: Level;
  checkedAt: Date;
  checks: Check[];
  /** Newest first. */
  events: SystemEvent[];
}

const isString = (v: unknown): v is string => typeof v === 'string';

function invalid(): never {
  throw new ApiError(200, 'invalid_response');
}

function date(v: unknown): Date {
  const d = isString(v) ? new Date(v) : new Date(NaN);
  if (Number.isNaN(d.getTime())) invalid();
  return d;
}

function level(v: unknown): Level {
  if (!LEVELS.includes(v as Level)) invalid();
  return v as Level;
}

function toCheck(v: unknown): Check {
  const c = (v ?? {}) as Record<string, unknown>;
  if (!isString(c.id) || !isString(c.code) || typeof c.detail !== 'object' || c.detail === null) invalid();
  const detail: Record<string, string> = {};
  for (const [k, x] of Object.entries(c.detail as Record<string, unknown>)) if (isString(x)) detail[k] = x;
  return { id: c.id, level: level(c.level), code: c.code, since: date(c.since), detail };
}

function toEvent(v: unknown): SystemEvent {
  const e = (v ?? {}) as Record<string, unknown>;
  if (!isString(e.area) || !isString(e.code)) invalid();
  return { at: date(e.at), area: e.area, code: e.code };
}

export function toHealth(body: unknown): Health {
  const b = (body ?? {}) as Record<string, unknown>;
  if (!Array.isArray(b.checks) || !Array.isArray(b.events)) invalid();
  return { status: level(b.status), checkedAt: date(b.checked_at), checks: b.checks.map(toCheck), events: b.events.map(toEvent) };
}

/** The last state; refresh checks again (the core does so at most once a minute). */
export async function getHealth(refresh = false, signal?: AbortSignal): Promise<Health> {
  return toHealth(await apiCall('GET', refresh ? `${HEALTH}?refresh=1` : HEALTH, undefined, signal));
}

/** Choice on the hint "No backup yet": later (reminder on the start page) or not now (hidden). */
export type BackupHint = 'open' | 'later' | 'dismissed';
const HINT_KEY = 'vos.system.backupHint';

export function readBackupHint(): BackupHint {
  try {
    const v = localStorage.getItem(HINT_KEY);
    return v === 'later' || v === 'dismissed' ? v : 'open';
  } catch {
    return 'open';
  }
}

export function saveBackupHint(v: BackupHint): void {
  try {
    if (v === 'open') localStorage.removeItem(HINT_KEY);
    else localStorage.setItem(HINT_KEY, v);
  } catch {
    // Without storage the hint comes back next time.
  }
}
