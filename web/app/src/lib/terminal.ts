// The web terminal of the core (docs/supervisor.md, "Terminal"). No import
// of @xterm/xterm here: only src/terminal/ may, so xterm stays in the lazy
// chunk of the terminal page.
import { apiCall } from './api';
import { ADMIN_PATH } from './admin';
import { STRUCTURE_KINDS } from './transport';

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

// Confirmations (docs/terminal.md, "Supervisor-Befehle in der Shell"):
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
  /** For a role bound to a rule group that gains a sensitive right: how many people it reaches; null otherwise. */
  reach: number | null;
  /** The key under which the reach is confirmed; '' without a reach. */
  confirm: string;
}

/** One step of the club structure of a transport: keys, a name from the stand file, the reach from the core. */
export interface TransportStructureStep {
  kind: string;
  department: string;
  feeType: string;
  group: string;
  parent: string;
  groupKind: string;
  role: string;
  name: string;
  rule: { department: string; subtree: boolean; feeType: string }[] | null;
  reach: number | null;
  confirm: string;
  /** The sensitive rights a binding hands out. */
  sensitive: string[];
}

/** The most structure steps the confirmation shows (terminal.MaxStructureSteps). */
export const MAX_STRUCTURE_STEPS = 200;
/** The most lines of a group rule (stand.MaxRuleLines). */
const MAX_RULE_LINES = 20;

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
  withDepartments?: boolean;
  steps?: TransportStep[];
  roles?: TransportRoleStep[];
  structure?: TransportStructureStep[];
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
// A key of a department, fee type or group, and a confirm key.
const STRUCTURE_KEY = /^[a-z0-9-]{1,64}$/;
const CONFIRM_KEY = /^(role:[a-z0-9][a-z0-9_-]{0,63}|group:[a-z0-9-]{1,64}|[a-z0-9][a-z0-9_-]{0,63}@[a-z0-9-]{1,64})$/;

const isCount = (v: unknown): v is number => typeof v === 'number' && Number.isInteger(v) && v >= 0;

/** The reach and its key of an object with optional "reach" and "confirm": both or neither. */
function reachOf(o: Record<string, unknown>): { reach: number | null; confirm: string } | null {
  const reach = o.reach ?? null;
  const confirm = o.confirm ?? '';
  if (reach === null && confirm === '') return { reach: null, confirm: '' };
  if (!isCount(reach) || typeof confirm !== 'string' || !CONFIRM_KEY.test(confirm)) return null;
  return { reach, confirm };
}

/** v with exactly keys and optionally reach and confirm together. */
function exactlyWithReach(v: unknown, keys: readonly string[]): Record<string, unknown> | null {
  return exactly(v, keys) ?? exactly(v, [...keys, 'reach', 'confirm']);
}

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
    const keys = ['kind', 'role', 'name', 'add', 'remove'];
    const r = exactlyWithReach(item, keys) ?? exactlyWithReach(item, [...keys, 'holders']);
    if (!r || (r.kind !== 'role_create' && r.kind !== 'role_update') || typeof r.role !== 'string' || !ROLE_ID.test(r.role)) return null;
    if (typeof r.name !== 'string' || r.name.length > MAX_ROLE_NAME || out.some((o) => o.role === r.role)) return null;
    const add = rights(r.add);
    const remove = rights(r.remove);
    const holders = r.holders ?? null;
    const reach = reachOf(r);
    if (!add || !remove || (holders !== null && !isCount(holders)) || !reach) return null;
    out.push({ kind: r.kind, role: r.role, name: r.name, add, remove, holders, ...reach });
  }
  return out;
}

const keyOrEmpty = (v: unknown): v is string => typeof v === 'string' && (v === '' || STRUCTURE_KEY.test(v));

/** The lines of a rule; null when the step sets none, undefined when invalid. */
function ruleLines(v: unknown): TransportStructureStep['rule'] | undefined {
  if (v === null) return null;
  if (!Array.isArray(v) || v.length > MAX_RULE_LINES) return undefined;
  const out: NonNullable<TransportStructureStep['rule']> = [];
  for (const item of v) {
    const l = exactly(item, ['department', 'subtree', 'fee_type']);
    if (!l || typeof l.department !== 'string' || !STRUCTURE_KEY.test(l.department) || typeof l.subtree !== 'boolean' || !keyOrEmpty(l.fee_type)) return undefined;
    out.push({ department: l.department, subtree: l.subtree, feeType: l.fee_type });
  }
  return out;
}

const STRUCTURE_STEP_KEYS = ['kind', 'department', 'fee_type', 'group', 'parent', 'group_kind', 'role', 'name', 'rule', 'sensitive'];

/** The structure steps of a transport: up to MAX_STRUCTURE_STEPS, keys only, each confirm key once. */
function transportStructure(v: unknown): TransportStructureStep[] | null {
  if (!Array.isArray(v) || v.length > MAX_STRUCTURE_STEPS) return null;
  const out: TransportStructureStep[] = [];
  for (const item of v) {
    const s = exactlyWithReach(item, STRUCTURE_STEP_KEYS);
    if (!s || !(STRUCTURE_KINDS as readonly unknown[]).includes(s.kind)) return null;
    if (![s.department, s.fee_type, s.group, s.parent].every(keyOrEmpty)) return null;
    if (s.group_kind !== '' && s.group_kind !== 'manual' && s.group_kind !== 'rule') return null;
    if (typeof s.role !== 'string' || (s.role !== '' && !ROLE_ID.test(s.role))) return null;
    if (typeof s.name !== 'string' || s.name.length > MAX_ROLE_NAME) return null;
    const rule = ruleLines(s.rule);
    const sensitive = rights(s.sensitive);
    const reach = reachOf(s);
    if (rule === undefined || !sensitive || !reach || (reach.confirm !== '' && out.some((o) => o.confirm === reach.confirm))) return null;
    out.push({
      kind: s.kind as string,
      department: s.department as string,
      feeType: s.fee_type as string,
      group: s.group as string,
      parent: s.parent as string,
      groupKind: s.group_kind,
      role: s.role,
      name: s.name,
      rule,
      sensitive,
      ...reach,
    });
  }
  return out;
}

const CONFIRM_KEYS = ['type', 'id', 'action', 'module', 'all', 'expires_at'];

/**
 * Reads {"type":"confirm","id","action","module","all","expires_at"},
 * strictly: exactly these fields, a known action, a module ID or all for
 * a backup; a transport has no module but "plan_id", "with_departments",
 * "steps", "roles" and "structure" as well, at least one step. Null for
 * anything else.
 */
export function parseConfirm(text: string): ConfirmRequest | null {
  const m = message(text, CONFIRM_KEYS) ?? message(text, [...CONFIRM_KEYS, 'plan_id', 'with_departments', 'steps', 'roles', 'structure']);
  if (!m || m.type !== 'confirm' || typeof m.id !== 'string' || !CONFIRM_ID.test(m.id)) return null;
  if (!(CONFIRM_ACTIONS as readonly unknown[]).includes(m.action) || typeof m.all !== 'boolean' || typeof m.module !== 'string') return null;
  const transport = m.action === 'transport';
  if (transport !== 'plan_id' in m) return null;
  let steps: TransportStep[] | null = null;
  let roles: TransportRoleStep[] | null = null;
  let structure: TransportStructureStep[] | null = null;
  if (transport) {
    if (m.all || m.module !== '' || typeof m.plan_id !== 'string' || !PLAN_ID.test(m.plan_id) || typeof m.with_departments !== 'boolean') return null;
    if (!(steps = transportSteps(m.steps)) || !(roles = transportRoles(m.roles)) || !(structure = transportStructure(m.structure))) return null;
    if (steps.length + roles.length + structure.length === 0) return null;
  } else if (m.all ? m.action !== 'backup' || m.module !== '' : !MODULE_ID.test(m.module) || m.module === 'core') return null;
  if (typeof m.expires_at !== 'string') return null;
  const expiresAt = new Date(m.expires_at);
  if (Number.isNaN(expiresAt.getTime())) return null;
  const req: ConfirmRequest = { id: m.id, action: m.action as ConfirmAction, module: m.module, all: m.all, expiresAt };
  if (steps && roles && structure) {
    req.planId = m.plan_id as string;
    req.withDepartments = m.with_departments as boolean;
    req.steps = steps;
    req.roles = roles;
    req.structure = structure;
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

/** The reach of every step of a transport that has one, by its confirm key, exactly as the core sent it. */
export function reachesOf(req: ConfirmRequest): Record<string, number> {
  const steps = [...(req.roles ?? []), ...(req.structure ?? [])];
  return Object.fromEntries(steps.filter((s) => s.reach !== null).map((s) => [s.confirm, s.reach!]));
}

/**
 * Confirms the request: the core runs exactly this action. A transport
 * confirms its structure steps and gives back the reach of each step that
 * has one, exactly as the request named it; the dialog asks for each
 * before. Throws ApiError (403 reauth_required, 410 confirmation_expired,
 * 409 confirmation_closed, confirmation_required, plan_changed or busy,
 * 503).
 */
export async function confirmRequest(req: ConfirmRequest): Promise<void> {
  const body: Record<string, unknown> = { action: req.action, module: req.module, all: req.all };
  if (req.action === 'transport') {
    // A transport is bound to the plan the dialog showed.
    body.plan_id = req.planId;
    if ((req.structure ?? []).length > 0) body.confirm_structure = true;
    const reach = reachesOf(req);
    if (Object.keys(reach).length > 0) body.confirm_reach = reach;
  }
  await apiCall('POST', `${CONFIRM_PATH}/${req.id}`, body);
}

/** Rejects the request; nothing runs. */
export async function rejectRequest(id: string): Promise<void> {
  await apiCall('DELETE', `${CONFIRM_PATH}/${id}`);
}
