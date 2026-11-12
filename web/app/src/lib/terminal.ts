// The web terminal of the core (docs/supervisor.md, "Terminal"). No import
// of @xterm/xterm here: only src/terminal/ may, so xterm stays in the lazy
// chunk of the terminal page.
import { apiCall } from './api';
import { ADMIN_PATH } from './admin';

export const TERMINAL_PATH = `${ADMIN_PATH}/terminal`;
export const RIGHT_TERMINAL_USE = 'core.terminal.use';

const SOCKET_PATH = '/api/v1/terminal';
const CHECK_PATH = `${SOCKET_PATH}/check`;

/** End reasons of the core that the page explains; every other one is an error. */
export const END_REASONS = [
  'idle',
  'max_duration',
  'session_ended',
  'account_locked',
  'right_revoked',
  'shutdown',
  'exit',
  'closed',
] as const;
export type EndReason = (typeof END_REASONS)[number];

export function isEndReason(reason: unknown): reason is EndReason {
  return typeof reason === 'string' && (END_REASONS as readonly string[]).includes(reason);
}

/**
 * Asks the core whether a start could succeed now: resolves on 204, throws
 * ApiError otherwise (401, 403 forbidden, 503 supervisor_off, 409
 * terminal_open, 403 reauth_required). Starts nothing.
 */
export async function checkTerminal(signal?: AbortSignal): Promise<void> {
  await apiCall('GET', CHECK_PATH, undefined, signal);
}

/** The URL of the WebSocket on the origin of the page: wss on https, ws otherwise. */
export function terminalSocketURL(location: Pick<Location, 'protocol' | 'host'> = window.location): string {
  return `${location.protocol === 'https:' ? 'wss:' : 'ws:'}//${location.host}${SOCKET_PATH}`;
}

/**
 * Reads the end message of the core, {"type":"end","reason":"…"}; null for
 * anything else.
 */
export function parseEnd(text: string): string | null {
  try {
    const msg = JSON.parse(text) as { type?: unknown; reason?: unknown };
    return msg.type === 'end' && typeof msg.reason === 'string' ? msg.reason : null;
  } catch {
    return null;
  }
}

/** The resize message of the core; rows and cols are 1 to 500. */
export function resizeMessage(rows: number, cols: number): string {
  return JSON.stringify({ type: 'resize', rows, cols });
}

// Confirmations (docs/supervisor.md, "Supervisor-Befehle in der Shell"):
// the shell asks for start, stop, backup or a transport (docs/stand.md),
// the browser that opened the terminal confirms each one.

const CONFIRM_PATH = `${SOCKET_PATH}/confirmations`;

export const CONFIRM_ACTIONS = ['start', 'stop', 'backup', 'transport'] as const;
export type ConfirmAction = (typeof CONFIRM_ACTIONS)[number];

export const CONFIRM_STATES = ['confirmed', 'rejected', 'expired', 'cancelled', 'failed'] as const;
export type ConfirmState = (typeof CONFIRM_STATES)[number];

/** One module update of a transport. */
export interface TransportStep {
  module: string;
  from: string;
  to: string;
}

/** The most module updates one transport has. */
export const MAX_TRANSPORT_STEPS = 32;

/** One role step of a transport: a new role or a changed one. */
export interface TransportRoleStep {
  kind: 'role_create' | 'role_update';
  role: string;
  /** The name of a new role or the new name; '' if it stays. From the stand file. */
  name: string;
  add: string[];
  remove: string[];
  /** For a role that loses rights: how many accounts hold it; null otherwise. */
  holders: number | null;
}

/** The most role steps one transport has. */
export const MAX_TRANSPORT_ROLES = 64;

/**
 * An action the shell asked for; module is '' for a backup of all modules
 * and for a transport, which has planId, steps and roles instead.
 */
export interface ConfirmRequest {
  id: string;
  action: ConfirmAction;
  module: string;
  all: boolean;
  expiresAt: Date;
  planId?: string;
  steps?: TransportStep[];
  roles?: TransportRoleStep[];
}

export interface ConfirmClosed {
  id: string;
  state: ConfirmState;
}

const CONFIRM_ID = /^[0-9a-f]{32}$/;
const PLAN_ID = /^[0-9a-f]{64}$/;
// The module ID of the manifest: 2–32 lowercase letters, digits and dashes.
const MODULE_ID = /^[a-z][a-z0-9-]{1,31}$/;
// A calendar version YYYY.M.N of a release.
const RELEASE = /^20[0-9]{2}\.([1-9]|1[0-2])\.(0|[1-9][0-9]{0,8})$/;
// A role ID as the roles service takes it, and a right as in the catalog.
const ROLE_ID = /^[a-z0-9][a-z0-9_-]{0,63}$/;
const RIGHT = /^[a-z][a-z0-9_-]*(\.[a-z][a-z0-9_-]*)+$/;
const MAX_ROLE_NAME = 256;

/** v as an object with exactly these keys, else null. */
function exactly(v: unknown, keys: readonly string[]): Record<string, unknown> | null {
  if (typeof v !== 'object' || v === null || Array.isArray(v)) return null;
  const got = Object.keys(v).sort();
  const want = [...keys].sort();
  if (got.length !== want.length || got.some((k, i) => k !== want[i])) return null;
  return v as Record<string, unknown>;
}

/** The object of a text message with exactly these keys, else null. */
function message(text: string, keys: readonly string[]): Record<string, unknown> | null {
  try {
    return exactly(JSON.parse(text), keys);
  } catch {
    return null;
  }
}

/** The module updates of a transport: up to 32, each module once, releases only. */
function transportSteps(v: unknown): TransportStep[] | null {
  if (!Array.isArray(v) || v.length > MAX_TRANSPORT_STEPS) return null;
  const out: TransportStep[] = [];
  for (const item of v) {
    const s = exactly(item, ['module', 'from', 'to']);
    if (!s || typeof s.module !== 'string' || typeof s.from !== 'string' || typeof s.to !== 'string') return null;
    if (!MODULE_ID.test(s.module) || s.module === 'core' || !RELEASE.test(s.from) || !RELEASE.test(s.to)) return null;
    if (out.some((o) => o.module === s.module)) return null;
    out.push({ module: s.module, from: s.from, to: s.to });
  }
  return out;
}

function rights(v: unknown): string[] | null {
  if (!Array.isArray(v) || !v.every((r) => typeof r === 'string' && r.length <= 128 && RIGHT.test(r))) return null;
  return v as string[];
}

/** The role steps of a transport: up to 64, each role once. */
function transportRoles(v: unknown): TransportRoleStep[] | null {
  if (!Array.isArray(v) || v.length > MAX_TRANSPORT_ROLES) return null;
  const out: TransportRoleStep[] = [];
  for (const item of v) {
    const r = exactly(item, ['kind', 'role', 'name', 'add', 'remove']) ?? exactly(item, ['kind', 'role', 'name', 'add', 'remove', 'holders']);
    if (!r || (r.kind !== 'role_create' && r.kind !== 'role_update') || typeof r.role !== 'string' || !ROLE_ID.test(r.role)) return null;
    if (typeof r.name !== 'string' || r.name.length > MAX_ROLE_NAME || out.some((o) => o.role === r.role)) return null;
    const add = rights(r.add);
    const remove = rights(r.remove);
    const holders = r.holders ?? null;
    if (!add || !remove || (holders !== null && !(typeof holders === 'number' && Number.isInteger(holders) && holders >= 0))) return null;
    out.push({ kind: r.kind, role: r.role, name: r.name, add, remove, holders });
  }
  return out;
}

const CONFIRM_KEYS = ['type', 'id', 'action', 'module', 'all', 'expires_at'];

/**
 * Reads {"type":"confirm","id","action","module","all","expires_at"},
 * strictly: exactly these fields, a known action, a module ID or all for
 * a backup; a transport has no module but "plan_id", "steps" and "roles"
 * as well, at least one step. Null for anything else.
 */
export function parseConfirm(text: string): ConfirmRequest | null {
  const m = message(text, CONFIRM_KEYS) ?? message(text, [...CONFIRM_KEYS, 'plan_id', 'steps', 'roles']);
  if (!m || m.type !== 'confirm' || typeof m.id !== 'string' || !CONFIRM_ID.test(m.id)) return null;
  if (!(CONFIRM_ACTIONS as readonly unknown[]).includes(m.action) || typeof m.all !== 'boolean' || typeof m.module !== 'string') return null;
  const transport = m.action === 'transport';
  if (transport !== 'plan_id' in m) return null;
  let steps: TransportStep[] | null = null;
  let roles: TransportRoleStep[] | null = null;
  if (transport) {
    if (m.all || m.module !== '' || typeof m.plan_id !== 'string' || !PLAN_ID.test(m.plan_id)) return null;
    if (!(steps = transportSteps(m.steps)) || !(roles = transportRoles(m.roles)) || steps.length + roles.length === 0) return null;
  } else if (m.all ? m.action !== 'backup' || m.module !== '' : !MODULE_ID.test(m.module) || m.module === 'core') return null;
  if (typeof m.expires_at !== 'string') return null;
  const expiresAt = new Date(m.expires_at);
  if (Number.isNaN(expiresAt.getTime())) return null;
  const req: ConfirmRequest = { id: m.id, action: m.action as ConfirmAction, module: m.module, all: m.all, expiresAt };
  if (steps && roles) {
    req.planId = m.plan_id as string;
    req.steps = steps;
    req.roles = roles;
  }
  return req;
}

/** Reads {"type":"confirm_closed","id","state"}, strictly; null for anything else. */
export function parseConfirmClosed(text: string): ConfirmClosed | null {
  const m = message(text, ['type', 'id', 'state']);
  if (!m || m.type !== 'confirm_closed' || typeof m.id !== 'string' || !CONFIRM_ID.test(m.id)) return null;
  if (!(CONFIRM_STATES as readonly unknown[]).includes(m.state)) return null;
  return { id: m.id, state: m.state as ConfirmState };
}

/**
 * Confirms the request: the core runs exactly this action. Throws ApiError
 * (403 reauth_required, 410 confirmation_expired, 409 confirmation_closed
 * or busy, 503).
 */
export async function confirmRequest(req: ConfirmRequest): Promise<void> {
  const body: Record<string, unknown> = { action: req.action, module: req.module, all: req.all };
  // A transport is bound to the plan the dialog showed.
  if (req.action === 'transport') body.plan_id = req.planId;
  await apiCall('POST', `${CONFIRM_PATH}/${req.id}`, body);
}

/** Rejects the request; nothing runs. */
export async function rejectRequest(id: string): Promise<void> {
  await apiCall('DELETE', `${CONFIRM_PATH}/${id}`);
}
