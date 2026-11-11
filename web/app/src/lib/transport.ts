// Transport from a test installation to this one (docs/stand.md,
// "Transport anwenden"): the core plans the target stand against its own,
// a person with core.transport.apply releases exactly that plan with a
// fresh confirmation, and the supervisor runs it as one job. The stand
// file goes only to the own core, which stores nothing of it.
import { ADMIN_PATH } from './admin';
import { apiCall } from './api';
import { ApiError } from './auth';
import { JOB_CODES } from './modules';

export const TRANSPORT_PATH = `${ADMIN_PATH}/transport`;
export const RIGHT_TRANSPORT_APPLY = 'core.transport.apply';

const PLAN = '/api/v1/transport/plan';
const APPLY = '/api/v1/transport/apply';
const JOBS = '/api/v1/modules/jobs';
const STAND = '/api/v1/stand';

/** The largest stand file the core reads (stand.MaxSize). */
export const MAX_STAND_SIZE = 1 << 20;
/** The most module updates one transport has (modules.MaxSteps). */
export const MAX_UPDATES = 32;
export const STAND_ACCEPT = '.json,application/json';

/** Refusals of a plan, each with a text under transport.refusal.<code>. */
export const REFUSALS = ['blocked', 'core_update_required', 'install_by_hand', 'too_many_updates', 'nothing_to_transport'] as const;
/** Codes of a blocker, each with a text under transport.blocker.<code>. */
export const BLOCKER_CODES = ['downgrade', 'digest_differs', 'schema_differs', 'not_a_release', 'modules_unknown', 'invalid_id'] as const;
/** Codes of a note, each with a text under transport.note.<code>. */
export const NOTE_CODES = ['only_current', 'config', 'roles'] as const;

/** Codes of a transport job or step that modules.jobCodes does not explain; texts under transport.codes.<code>. */
export const TRANSPORT_ONLY_CODES = ['catalog_differs', 'not_newer', 'consent_required', 'restore_pending'] as const;
export const TRANSPORT_CODES = [...JOB_CODES, ...TRANSPORT_ONLY_CODES] as const;
export type TransportCode = (typeof TRANSPORT_CODES)[number];

export interface PlanStep {
  kind: string;
  /** '' for the core, the backup and the verification. */
  module: string;
  from: string;
  to: string;
}

export interface PlanBlocker {
  code: string;
  module: string;
  /** 'target', 'current' or ''. */
  side: string;
  from: string;
  to: string;
}

export interface PlanNote {
  code: string;
  /** Such as "config.log_level"; never a value. */
  path: string;
}

export interface Plan {
  planId: string;
  applicable: boolean;
  /** '' when the plan can be applied. */
  refusal: string;
  steps: PlanStep[];
  blockers: PlanBlocker[];
  notes: PlanNote[];
}

export const STEP_STATES = ['pending', 'running', 'succeeded', 'failed', 'skipped'] as const;
export type StepState = (typeof STEP_STATES)[number];
export type JobState = 'running' | 'succeeded' | 'failed';

export interface TransportStep {
  module: string;
  /** '' until the supervisor read the installed version. */
  from: string;
  to: string;
  state: StepState;
  /** Only for a failed step. */
  code: TransportCode | null;
}

export interface TransportJob {
  id: string;
  state: JobState;
  /** Only for a failed job. */
  code: TransportCode | null;
  steps: TransportStep[];
}

const isString = (v: unknown): v is string => typeof v === 'string';
const isObject = (v: unknown): v is Record<string, unknown> => typeof v === 'object' && v !== null && !Array.isArray(v);
const PLAN_ID = /^[0-9a-f]{64}$/;

function invalid(): never {
  throw new ApiError(200, 'invalid_response');
}

function strings<K extends string>(v: unknown, keys: readonly K[]): Record<K, string> {
  if (!isObject(v) || !keys.every((k) => isString(v[k]))) invalid();
  return Object.fromEntries(keys.map((k) => [k, v[k]])) as Record<K, string>;
}

function list<T>(v: unknown, item: (v: unknown) => T): T[] {
  if (!Array.isArray(v)) invalid();
  return v.map(item);
}

export function toPlan(body: unknown): Plan {
  if (!isObject(body) || !isString(body.plan_id) || !PLAN_ID.test(body.plan_id) || typeof body.applicable !== 'boolean' || !isString(body.refusal)) {
    invalid();
  }
  return {
    planId: body.plan_id,
    applicable: body.applicable,
    refusal: body.refusal,
    steps: list(body.steps, (s) => strings(s, ['kind', 'module', 'from', 'to'] as const)),
    blockers: list(body.blockers, (b) => strings(b, ['code', 'module', 'side', 'from', 'to'] as const)),
    notes: list(body.notes, (n) => strings(n, ['code', 'path'] as const)),
  };
}

/** The module updates of a plan. */
export function updatesOf(p: Plan): PlanStep[] {
  return p.steps.filter((s) => s.kind === 'module_update');
}

/**
 * Why the plan cannot be released, '' if it can. The core refuses more
 * than MAX_UPDATES only on apply; the page says so before.
 */
export function refusalOf(p: Plan): string {
  if (p.refusal !== '') return p.refusal;
  if (!p.applicable) return 'blocked';
  return updatesOf(p).length > MAX_UPDATES ? 'too_many_updates' : '';
}

function code(state: string, v: string): TransportCode | null {
  if (state !== 'failed') return null;
  // A code a newer core knows is shown as "failed".
  return (TRANSPORT_CODES as readonly string[]).includes(v) ? (v as TransportCode) : 'failed';
}

function toStep(v: unknown): TransportStep {
  const s = strings(v, ['module', 'from', 'to', 'state', 'code'] as const);
  if (!(STEP_STATES as readonly string[]).includes(s.state)) invalid();
  return { module: s.module, from: s.from, to: s.to, state: s.state as StepState, code: code(s.state, s.code) };
}

function toTransportJob(v: unknown): TransportJob {
  if (!isObject(v) || !isString(v.id) || !isString(v.code) || (v.state !== 'running' && v.state !== 'succeeded' && v.state !== 'failed')) {
    invalid();
  }
  return { id: v.id, state: v.state, code: code(v.state, v.code), steps: list(v.steps ?? [], toStep) };
}

/** The transport jobs of a list of GET /api/v1/modules/jobs, newest first; other jobs are left out. */
export function toTransportJobs(body: unknown): TransportJob[] {
  if (!isObject(body) || !Array.isArray(body.jobs)) invalid();
  return body.jobs.filter((j) => isObject(j) && j.action === 'transport').map(toTransportJob);
}

/**
 * The stand in a file as the value to send, or null if it is no JSON
 * object. The core checks everything else (400 invalid_stand).
 */
export function parseStand(text: string): Record<string, unknown> | null {
  try {
    const v: unknown = JSON.parse(text);
    return isObject(v) ? v : null;
  } catch {
    return null;
  }
}

/** The plan from the stand in text to this installation; changes nothing. 400 invalid_stand, 413 too_large. */
export async function planTransport(text: string, signal?: AbortSignal): Promise<Plan> {
  const stand = parseStand(text);
  if (!stand) throw new ApiError(400, 'invalid_stand');
  return toPlan(await apiCall('POST', PLAN, stand, signal));
}

/**
 * Releases the plan planId of the stand in text and returns its job. 403
 * reauth_required without a fresh session, 409 plan_changed, busy or a
 * refusal, 503 supervisor_off or supervisor_unavailable.
 */
export async function applyTransport(text: string, planId: string): Promise<TransportJob> {
  const stand = parseStand(text);
  if (!stand) throw new ApiError(400, 'invalid_stand');
  const body = await apiCall('POST', APPLY, { stand, plan_id: planId });
  return toTransportJob(isObject(body) ? body.job : undefined);
}

/** The transport jobs of the supervisor, newest first. */
export async function getTransportJobs(signal?: AbortSignal): Promise<TransportJob[]> {
  return toTransportJobs(await apiCall('GET', JOBS, undefined, signal));
}

// Control and format characters from U+007F on stay escaped, as the core
// writes them (docs/stand.md): a role name from the file could otherwise
// hide or turn around lines in a terminal.
const HIDDEN = /(?![\x00-\x7e])[\p{Cc}\p{Cf}]/gu;

function escapeHidden(s: string): string {
  // A character above U+FFFF becomes its two UTF-16 halves, as in JSON.
  return s.replace(HIDDEN, (c) =>
    Array.from({ length: c.length }, (_, i) => `\\u${c.charCodeAt(i).toString(16).padStart(4, '0')}`).join(''),
  );
}

/** The file content of a stand as the core answers it, indented like `vos stand show`. */
export function standFile(stand: unknown): string {
  return `${escapeHidden(JSON.stringify(stand, null, 2))}\n`;
}

/** The file name for the stand of host, such as stand-test.verein.example.json. */
export function standFileName(host: string): string {
  const name = host.toLowerCase().replace(/[^a-z0-9.-]/g, '');
  return `stand-${name || 'verein'}.json`;
}

/**
 * Downloads the stand of this installation as a file; 403 without
 * core.system.read and core.roles.read, 503 supervisor_unavailable.
 */
export async function downloadOwnStand(): Promise<void> {
  const text = standFile(await apiCall('GET', STAND));
  const url = URL.createObjectURL(new Blob([text], { type: 'application/json' }));
  try {
    const a = document.createElement('a');
    a.href = url;
    a.download = standFileName(window.location.hostname);
    a.hidden = true;
    document.body.append(a);
    a.click();
    a.remove();
  } finally {
    // Revoked after the click has started the download.
    setTimeout(() => URL.revokeObjectURL(url), 0);
  }
}

/** What "Later" keeps in sessionStorage of this tab: the chosen file and the step. */
export interface StoredTransport {
  name: string;
  text: string;
  step: number;
}

const STORAGE_KEY = 'vos-transport';

export function loadStored(): StoredTransport | null {
  try {
    const raw = window.sessionStorage.getItem(STORAGE_KEY);
    if (!raw) return null;
    const v: unknown = JSON.parse(raw);
    if (!isObject(v) || !isString(v.name) || !isString(v.text) || typeof v.step !== 'number') return null;
    return { name: v.name, text: v.text, step: v.step };
  } catch {
    return null;
  }
}

/** Keeps s for this tab; false if the browser refused (full or blocked). */
export function storeTransport(s: StoredTransport): boolean {
  try {
    window.sessionStorage.setItem(STORAGE_KEY, JSON.stringify(s));
    return true;
  } catch {
    return false;
  }
}

export function forgetStored(): void {
  try {
    window.sessionStorage.removeItem(STORAGE_KEY);
  } catch {
    // Nothing was stored then.
  }
}
