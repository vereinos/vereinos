// Transport from a test installation to this one (docs/stand.md,
// "Transport anwenden"): the core plans the target stand against its own,
// a person with core.transport.apply releases exactly that plan with a
// fresh confirmation, the core applies the role steps at once and the
// supervisor runs the module updates as one job. The stand file goes
// only to the own core, which stores nothing of it.
import { ADMIN_PATH } from './admin';
import { apiCall } from './api';
import { ApiError } from './auth';
import { RESTART_COMMAND } from './domain';
import { JOB_CODES } from './modules';

export const TRANSPORT_PATH = `${ADMIN_PATH}/transport`;
export const RIGHT_TRANSPORT_APPLY = 'core.transport.apply';
/** Reading what a plan tells about departments and groups (as GET /api/v1/stand). */
export const RIGHT_GROUPS_READ = 'core.groups.read';

const PLAN = '/api/v1/transport/plan';
const APPLY = '/api/v1/transport/apply';
const JOBS = '/api/v1/modules/jobs';
const STAND = '/api/v1/stand';

/** The largest stand file the core reads (stand.MaxSize). */
export const MAX_STAND_SIZE = 1 << 20;
/** The most module updates one transport has (modules.MaxSteps). */
export const MAX_UPDATES = 32;
/** The most role steps one transport has (transport.MaxRoleSteps). */
export const MAX_ROLE_STEPS = 64;
export const STAND_ACCEPT = '.json,application/json';

/** Refusals of a plan, each with a text under transport.refusal.<code>. */
export const REFUSALS = [
  'blocked',
  'core_update_required',
  'config_by_hand',
  'install_by_hand',
  'unknown_right',
  'too_many_updates',
  'too_many_roles',
  'nothing_to_transport',
  'confirmation_required',
] as const;
/** Codes of a blocker, each with a text under transport.blocker.<code>. */
export const BLOCKER_CODES = [
  'downgrade',
  'digest_differs',
  'schema_differs',
  'not_a_release',
  'modules_unknown',
  'invalid_id',
  'invalid_config_value',
] as const;
/** Codes of a note on the club structure; each has a text and an advice under transport.note.<code> and transport.noteAdvice.<code>. */
const STRUCTURE_NOTE_CODES_LIST = [
  'department_moved',
  'group_kind_differs',
  'key_missing',
  'binding_only_current',
  'binding_admin',
  'binding_role_missing',
] as const;
export const STRUCTURE_NOTE_CODES: readonly string[] = STRUCTURE_NOTE_CODES_LIST;

/** The kinds of structure steps, in the order of a plan. */
export const STRUCTURE_KINDS = [
  'department_create',
  'department_update',
  'fee_type_create',
  'fee_type_update',
  'group_create',
  'group_update',
  'role_group_bind',
] as const;
export type StructureKind = (typeof STRUCTURE_KINDS)[number];

/** Every kind of step a plan of this core has. */
const STEP_KINDS: readonly string[] = [
  'backup',
  'core_update',
  'config_set',
  'module_update',
  'module_install',
  'role_create',
  'role_update',
  ...STRUCTURE_KINDS,
  'verify',
];

/** Codes of a note, each with a text under transport.note.<code>. */
export const NOTE_CODES = [
  'only_current',
  'config',
  'role_only_current',
  'role_builtin',
  'retention_shorter',
  ...STRUCTURE_NOTE_CODES_LIST,
] as const;

/** The configuration keys a transport carries as config_set (stand.TransportableConfig). */
export const CONFIG_KEYS = ['inbox_quota_mb', 'member_retention_years'] as const;
/** A value of a config_set step: a whole number without sign or leading zeros, as the core checks it. */
const CONFIG_VALUE = /^(0|[1-9][0-9]{0,8})$/;

/** Codes of a transport job or step that modules.jobCodes does not explain; texts under transport.codes.<code>. */
export const TRANSPORT_ONLY_CODES = ['catalog_differs', 'not_newer', 'consent_required', 'restore_pending'] as const;
export const TRANSPORT_CODES = [...JOB_CODES, ...TRANSPORT_ONLY_CODES] as const;
export type TransportCode = (typeof TRANSPORT_CODES)[number];

export interface PlanStep {
  kind: string;
  /** '' for the core, the backup, the verification and the role steps. */
  module: string;
  from: string;
  to: string;
  /** The role of a role step, '' otherwise. */
  role: string;
  /** The name of a new role or the new name of a role; '' if it stays. From the file: show it with roleName. */
  name: string;
  /** Rights the role gains and loses, sorted. */
  add: string[];
  remove: string[];
  /** For a role that loses rights: how many accounts hold it here; null otherwise. */
  holders: number | null;
  /** The key of a config_set, one of CONFIG_KEYS, with from and to as whole numbers; '' otherwise. */
  key: string;
  /** Keys of a structure step ('' if none): the department (and fee type), the group, the department above a new one. */
  department: string;
  feeType: string;
  group: string;
  parent: string;
  /** 'manual' or 'rule' for a new group, '' otherwise. */
  groupKind: string;
  /** The rule of a new rule group or the new rule of a group_update; null if none or it stays. */
  rule: RuleLine[] | null;
  /** How many people the step reaches, from the core; null if it needs no confirmation. */
  reach: number | null;
  /** The key under which the reach is confirmed; '' without a reach. */
  confirm: string;
}

/** A line of a group rule, by keys. */
export interface RuleLine {
  department: string;
  subtree: boolean;
  /** '' for every fee type. */
  feeType: string;
}

export interface PlanBlocker {
  code: string;
  module: string;
  /** 'target', 'current' or ''. */
  side: string;
  from: string;
  to: string;
  /** The configuration key of invalid_config_value, '' otherwise. */
  key: string;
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

function stringList(v: unknown): string[] {
  return list(v, (s) => (isString(s) ? s : invalid()));
}

const isConfigKey = (k: string) => (CONFIG_KEYS as readonly string[]).includes(k);

/** The key of a step or blocker; a core without config_set sends none. */
function keyOf(o: Record<string, unknown>): string {
  const key = o.key ?? '';
  return isString(key) ? key : invalid();
}

const isCount = (v: unknown): v is number => typeof v === 'number' && Number.isInteger(v) && v >= 0;

/** A key of a department, fee type or group, as the core takes it. */
const STRUCTURE_KEY = /^[a-z0-9-]{1,64}$/;
/** A confirm key: role:<id>, group:<key> or <role>@<group>. */
const CONFIRM_KEY = /^(role:[a-z0-9][a-z0-9_-]{0,63}|group:[a-z0-9-]{1,64}|[a-z0-9][a-z0-9_-]{0,63}@[a-z0-9-]{1,64})$/;

/** An optional key of a structure step: '' when the core sends none. */
function structureKey(o: Record<string, unknown>, field: string): string {
  const v = o[field] ?? '';
  if (!isString(v) || (v !== '' && !STRUCTURE_KEY.test(v))) invalid();
  return v;
}

function toRuleLine(v: unknown): RuleLine {
  if (!isObject(v) || !isString(v.department) || !STRUCTURE_KEY.test(v.department) || typeof v.subtree !== 'boolean') invalid();
  const feeType = v.fee_type ?? '';
  if (!isString(feeType) || (feeType !== '' && !STRUCTURE_KEY.test(feeType))) invalid();
  return { department: v.department, subtree: v.subtree, feeType };
}

function toPlanStep(v: unknown): PlanStep {
  const s = strings(v, ['kind', 'module', 'from', 'to', 'role', 'name'] as const);
  if (!STEP_KINDS.includes(s.kind)) invalid();
  const o = v as Record<string, unknown>;
  const holders = o.holders ?? null;
  if (holders !== null && !isCount(holders)) invalid();
  const key = keyOf(o);
  // A config_set becomes a command to copy: only a known key and numbers.
  if (s.kind === 'config_set' ? !isConfigKey(key) || !CONFIG_VALUE.test(s.from) || !CONFIG_VALUE.test(s.to) : key !== '') invalid();
  const groupKind = o.group_kind ?? '';
  if (groupKind !== '' && groupKind !== 'manual' && groupKind !== 'rule') invalid();
  const rule = o.rule === undefined || o.rule === null ? null : list(o.rule, toRuleLine);
  const reach = o.reach ?? null;
  const confirm = o.confirm ?? '';
  // The reach and its key come together; the page confirms exactly them.
  if ((reach !== null && !isCount(reach)) || !isString(confirm) || (confirm === '') !== (reach === null) || (confirm !== '' && !CONFIRM_KEY.test(confirm))) {
    invalid();
  }
  return {
    ...s,
    add: stringList(o.add),
    remove: stringList(o.remove),
    holders,
    key,
    department: structureKey(o, 'department'),
    feeType: structureKey(o, 'fee_type'),
    group: structureKey(o, 'group'),
    parent: structureKey(o, 'parent'),
    groupKind: groupKind as string,
    rule,
    reach,
    confirm,
  };
}

function toBlocker(v: unknown): PlanBlocker {
  const b = strings(v, ['code', 'module', 'side', 'from', 'to'] as const);
  const key = keyOf(v as Record<string, unknown>);
  if (key !== '' && !isConfigKey(key)) invalid();
  return { ...b, key };
}

export function toPlan(body: unknown): Plan {
  if (!isObject(body) || !isString(body.plan_id) || !PLAN_ID.test(body.plan_id) || typeof body.applicable !== 'boolean' || !isString(body.refusal)) {
    invalid();
  }
  return {
    planId: body.plan_id,
    applicable: body.applicable,
    refusal: body.refusal,
    steps: list(body.steps, toPlanStep),
    blockers: list(body.blockers, toBlocker),
    notes: list(body.notes, (n) => strings(n, ['code', 'path'] as const)),
  };
}

/** The module updates of a plan. */
export function updatesOf(p: Plan): PlanStep[] {
  return p.steps.filter((s) => s.kind === 'module_update');
}

/** The config_set steps of a plan, sorted by key. */
export function configStepsOf(p: Plan): PlanStep[] {
  return p.steps.filter((s) => s.kind === 'config_set');
}

/** Backs up the core now (docs/backup.md); fails visibly without the key pair of the backups. */
export const CORE_BACKUP_COMMAND = 'sudo -u vereinos vos-core backup create';

/** Whether s shortens member_retention_years, given the note retention_shorter of its plan. */
export function shortensRetention(s: PlanStep, shorter: boolean): boolean {
  return shorter && s.kind === 'config_set' && s.key === 'member_retention_years';
}

/**
 * The commands of a config_set step: set the value, then restart the core.
 * A shorter retention erases for good at the restart, and the backup step
 * of the plan never runs for config_set (config_by_hand): the core backup
 * comes first. One chain with && that stops at the first error, also when
 * pasted as a block: no restart after a failed backup, and sudo cannot read
 * the next line as its password.
 */
export function configCommands(s: PlanStep, shorter: boolean): string {
  const cmds = [`sudo vos-core config set ${s.key} ${s.to}`, RESTART_COMMAND];
  if (shortensRetention(s, shorter)) cmds.unshift(CORE_BACKUP_COMMAND);
  return cmds.join(' &&\n');
}

/** The structure steps of a plan, in its order. */
export function structureStepsOf(p: Plan): PlanStep[] {
  return p.steps.filter((s) => (STRUCTURE_KINDS as readonly string[]).includes(s.kind));
}

/** The steps of a plan that need a confirmation of their reach: structure steps and role_update with a sensitive right. */
export function reachStepsOf(p: Plan): PlanStep[] {
  return p.steps.filter((s) => s.reach !== null);
}

/** The reach of every step that has one, by its confirm key: exactly the numbers of the core. */
export function reachesOf(p: Plan): Record<string, number> {
  return Object.fromEntries(reachStepsOf(p).map((s) => [s.confirm, s.reach!]));
}

/** Rights that make a binding to a rule group need a confirmation (roles.Sensitive). */
export function isSensitiveRight(right: string): boolean {
  return right === 'core.roles.write' || right.startsWith('core.accounts.');
}

/**
 * The sensitive rights the role gets through step s, from the stand file
 * text: of a binding the rights of the role in the file, of a role_update
 * the ones it gains. [] when the file does not name the role.
 */
export function sensitiveRightsOf(s: PlanStep, text: string): string[] {
  if (s.kind === 'role_update') return s.add.filter(isSensitiveRight);
  if (s.kind !== 'role_group_bind') return [];
  const roles = parseStand(text)?.roles;
  if (!Array.isArray(roles)) return [];
  const role: unknown = roles.find((r: unknown) => isObject(r) && r.id === s.role);
  if (!isObject(role) || !Array.isArray(role.rights)) return [];
  return role.rights.filter((r): r is string => isString(r) && isSensitiveRight(r));
}

/** The role steps of a plan: new roles first, then changed ones. */
export function roleStepsOf(p: Plan): PlanStep[] {
  return p.steps.filter((s) => s.kind === 'role_create' || s.kind === 'role_update');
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

/** What a plan carries besides the stand. */
export interface PlanOptions {
  /** Departments and fee types as well; off by default. */
  withDepartments: boolean;
}

/**
 * The plan from the stand in text to this installation; changes nothing.
 * 400 invalid_stand, 413 too_large, 403 with rights core.groups.read for
 * a plan that shows the club structure.
 */
export async function planTransport(text: string, opts: PlanOptions, signal?: AbortSignal): Promise<Plan> {
  const stand = parseStand(text);
  if (!stand) throw new ApiError(400, 'invalid_stand');
  return toPlan(await apiCall('POST', PLAN, { stand, with_departments: opts.withDepartments }, signal));
}

/** What a release did. */
export interface Applied {
  /** The job of the module updates; null without module updates or when it did not start. */
  job: TransportJob | null;
  /** The role steps were applied (or there were none to apply: false). */
  rolesApplied: boolean;
  /** A plan of role steps only: the core found the new plan empty. */
  verified: boolean;
  /** The roles were applied, but the job did not start: busy or supervisor_unavailable. */
  jobError: string;
}

/**
 * Releases plan, the last plan of the stand in text: the core applies the
 * role and structure steps and starts the job of the module updates. A
 * plan with structure steps goes with confirm_structure, and the reach of
 * every step that has one goes back exactly as the core sent it in plan;
 * the page asks for each before. 403 reauth_required without a fresh
 * session or roles_forbidden, 409 plan_changed, confirmation_required (the
 * reach differs), busy or a refusal, 503 supervisor_off or
 * supervisor_unavailable; all of them changed nothing. A job that did not
 * start after the roles were applied is no error but jobError.
 */
export async function applyTransport(text: string, plan: Plan, opts: PlanOptions): Promise<Applied> {
  const stand = parseStand(text);
  if (!stand) throw new ApiError(400, 'invalid_stand');
  const req: Record<string, unknown> = { stand, plan_id: plan.planId, with_departments: opts.withDepartments };
  if (structureStepsOf(plan).length > 0) req.confirm_structure = true;
  if (reachStepsOf(plan).length > 0) req.confirm_reach = reachesOf(plan);
  let body: unknown;
  try {
    body = await apiCall('POST', APPLY, req);
  } catch (e) {
    if (e instanceof ApiError && isObject(e.body) && e.body.roles_applied === true) {
      return { job: null, rolesApplied: true, verified: false, jobError: e.code };
    }
    throw e;
  }
  if (!isObject(body) || (body.roles_applied !== undefined && typeof body.roles_applied !== 'boolean')) invalid();
  const rolesApplied = body.roles_applied === true;
  if (body.job === undefined) {
    if (!rolesApplied || typeof body.verified !== 'boolean') invalid();
    return { job: null, rolesApplied, verified: body.verified, jobError: '' };
  }
  return { job: toTransportJob(body.job), rolesApplied, verified: false, jobError: '' };
}

/** The transport jobs of the supervisor, newest first. */
export async function getTransportJobs(signal?: AbortSignal): Promise<TransportJob[]> {
  return toTransportJobs(await apiCall('GET', JOBS, undefined, signal));
}

// Control and format characters from U+007F on stay escaped, as the core
// writes them (docs/stand.md): a role name from the file could otherwise
// hide or turn around lines in a terminal.
const HIDDEN = /(?![\x00-\x7e])[\p{Cc}\p{Cf}]/gu;

function escapeHidden(s: string, hidden = HIDDEN): string {
  // A character above U+FFFF becomes its two UTF-16 halves, as in JSON.
  return s.replace(hidden, (c) =>
    Array.from({ length: c.length }, (_, i) => `\\u${c.charCodeAt(i).toString(16).padStart(4, '0')}`).join(''),
  );
}

const CONTROL = /[\p{Cc}\p{Cf}\p{Zl}\p{Zp}]/gu;

/**
 * A role name from a stand file as the page shows it: every control,
 * format, line and paragraph separator as \uXXXX, as `vos stand plan`
 * prints it, so a name cannot turn around or hide the text around it.
 */
export function roleName(name: string): string {
  return escapeHidden(name, CONTROL);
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
 * core.system.read, core.roles.read and core.groups.read, 503
 * supervisor_unavailable.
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

/** What "Later" keeps in sessionStorage of this tab: the chosen file, the step and the switch for departments; never a confirmation. */
export interface StoredTransport {
  name: string;
  text: string;
  step: number;
  withDepartments: boolean;
}

const STORAGE_KEY = 'vos-transport';

export function loadStored(): StoredTransport | null {
  try {
    const raw = window.sessionStorage.getItem(STORAGE_KEY);
    if (!raw) return null;
    const v: unknown = JSON.parse(raw);
    if (!isObject(v) || !isString(v.name) || !isString(v.text) || typeof v.step !== 'number') return null;
    return { name: v.name, text: v.text, step: v.step, withDepartments: v.withDepartments === true };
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

// Set right before the reload after a core update: the new bundle plans
// the kept file at once. Holds no data, only that it was set.
const REPLAN_KEY = 'vos-transport-replan';

export function markReplan(): void {
  try {
    window.sessionStorage.setItem(REPLAN_KEY, '1');
  } catch {
    // Then the page opens at step 1 with "Continue with …".
  }
}

/** Whether the mark was set; removes it in any case, so it works once. */
export function takeReplan(): boolean {
  try {
    const set = window.sessionStorage.getItem(REPLAN_KEY) === '1';
    window.sessionStorage.removeItem(REPLAN_KEY);
    return set;
  } catch {
    return false;
  }
}

/** The reload of the tab; an object, so tests can replace it (jsdom cannot reload). */
export const browserPage = {
  reload: (): void => window.location.reload(),
};
