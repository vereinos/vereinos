// Restoring a core backup in the browser (/api/v1/system/backup/restore,
// docs/backup.md): choose a backup on the server or upload one, check it
// with the identity, look at the preview, and hand the restore to
// vos-upgrade with a fresh confirmation. The identity lives only in the
// state of the assistant and in the one request that checks the backup:
// never in localStorage, sessionStorage, the URL or a log.
import { apiCall } from './api';
import { ApiError } from './auth';

const BASE = '/api/v1/system/backup/restore';

/** A core backup in the backup directory of the server. */
export interface LocalBackup {
  name: string;
  created_at: string;
  size: number;
  /** The .sha256 file lies next to it. */
  checksum: boolean;
}

/** What the core read from the checked backup: numbers only, never names of people. */
export interface RestorePreview {
  created_at: string;
  program_version: string;
  schema_version: number;
  current_program_version: string;
  current_schema_version: number;
  club_name: string;
  members: number;
  accounts: number;
  inbox_documents: number;
  same_installation: boolean;
  club_name_required: boolean;
  you_exist: boolean;
  can_sign_in: boolean;
  pre_backup: string;
}

export const SESSION_STATES = ['uploading', 'uploaded', 'preparing', 'ready', 'failed', 'requested', 'running'] as const;
export type SessionState = (typeof SESSION_STATES)[number];

export interface RestoreSession {
  id: string;
  state: SessionState;
  source: 'local' | 'upload';
  name: string;
  progress: { done: number; total: number };
  code: string;
  preview: RestorePreview | null;
}

/** A restore vos-upgrade works on; phase as in state.json. */
export interface RestoreRun {
  id: string;
  phase: string;
}

/** The last result of vos-upgrade restore with its log (no personal data). */
export interface RestoreResult {
  id: string;
  outcome: RestoreOutcome;
  code: string;
  step: string;
  started_at: string;
  finished_at: string;
  /** Erasures queued again; -1 when none were looked at. */
  replays: number;
  log: string;
}

export interface RestoreStatus {
  /** false without vos-upgrade (development): a request is never taken (not_taken). */
  available: boolean;
  upload_max: number;
  pre_backup: string;
  backups: LocalBackup[];
  session: RestoreSession | null;
  run: RestoreRun | null;
  result: RestoreResult | null;
}

/** Outcomes of a finished restore, each with a title and text under backup.restore.outcome.<outcome>. */
export const RESTORE_OUTCOMES = ['restored', 'refused', 'rolled_back', 'rollback_failed'] as const;
export type RestoreOutcome = (typeof RESTORE_OUTCOMES)[number];

/**
 * Codes of answers and sessions with a text under backup.restore.code.<code>;
 * any other shows backup.restore.code.other.
 */
export const RESTORE_CODES = [
  'busy',
  'no_space',
  'too_large',
  'length_required',
  'incomplete',
  'invalid_name',
  'invalid_identity',
  'invalid_request',
  'no_identity_match',
  'corrupt',
  'not_core',
  'schema_too_new',
  'other_installation',
  'nobody_can_sign_in',
  'club_name_mismatch',
  'not_ready',
  'not_found',
  'not_in_terminal',
  'not_taken',
  'network',
] as const;

/**
 * Codes of a result of vos-upgrade with a text under
 * backup.restore.resultCode.<code>; rollback_<step> and unknown codes have
 * their own.
 */
export const RESULT_CODES = ['bad_request', 'backup_failed', 'core_failed', 'restore_failed', 'health_timeout', 'interrupted', 'busy', 'not_taken', 'request_failed'] as const;

/** Steps of a failed rollback (code rollback_<step>), each under backup.restore.rollbackSteps.<step>. */
const ROLLBACK_STEPS = ['stop', 'restore', 'start'] as const;

/** The steps of the progress, each with a text under backup.restore.steps.<step>. */
export const RESTORE_STEPS = ['pre_backup', 'stop', 'restore', 'start', 'health'] as const;
export type RestoreStep = (typeof RESTORE_STEPS)[number];

/** Where a phase of vos-upgrade (state.json) or the step of a result is in RESTORE_STEPS. */
const STEP_OF: Record<string, RestoreStep> = {
  checking: 'pre_backup',
  pre_backup: 'pre_backup',
  stopping: 'stop',
  stop: 'stop',
  restoring: 'restore',
  restore: 'restore',
  starting: 'start',
  start: 'start',
  health: 'health',
};

/** How often the page asks while something runs. */
export const RESTORE_POLL_MS = 2_000;

/** How long the page waits for a restarting core before it says so (as the core update). */
export const RESTORE_RESTART_MS = 10 * 60 * 1000;

/** The identity file of the assistant "Set up backup" is far smaller; the core takes 8 KiB with the request. */
export const IDENTITY_MAX_BYTES = 7 * 1024;

const isObject = (v: unknown): v is Record<string, unknown> => typeof v === 'object' && v !== null && !Array.isArray(v);
const isString = (v: unknown): v is string => typeof v === 'string';
const isNumber = (v: unknown): v is number => typeof v === 'number' && Number.isFinite(v);

function invalid(): never {
  throw new ApiError(200, 'invalid_response');
}

function toBackup(v: unknown): LocalBackup {
  if (!isObject(v) || !isString(v.name) || !isString(v.created_at) || !isNumber(v.size)) invalid();
  return { name: v.name, created_at: v.created_at, size: v.size, checksum: v.checksum === true };
}

function toPreview(v: unknown): RestorePreview | null {
  if (v === null || v === undefined) return null;
  if (!isObject(v)) invalid();
  const strings = ['created_at', 'program_version', 'current_program_version', 'club_name', 'pre_backup'] as const;
  const numbers = ['schema_version', 'current_schema_version', 'members', 'accounts', 'inbox_documents'] as const;
  const flags = ['same_installation', 'club_name_required', 'you_exist', 'can_sign_in'] as const;
  if (!strings.every((k) => isString(v[k])) || !numbers.every((k) => isNumber(v[k])) || !flags.every((k) => typeof v[k] === 'boolean')) invalid();
  return v as unknown as RestorePreview;
}

function toSession(v: unknown): RestoreSession | null {
  if (v === null || v === undefined) return null;
  if (!isObject(v) || !isString(v.id) || !isString(v.state) || !isString(v.source)) invalid();
  // A state a newer core knows counts as failed: the assistant starts over.
  const state = (SESSION_STATES as readonly string[]).includes(v.state) ? (v.state as SessionState) : 'failed';
  const p = isObject(v.progress) ? v.progress : {};
  return {
    id: v.id,
    state,
    source: v.source === 'upload' ? 'upload' : 'local',
    name: isString(v.name) ? v.name : '',
    progress: { done: isNumber(p.done) ? p.done : 0, total: isNumber(p.total) ? p.total : 0 },
    code: isString(v.code) ? v.code : '',
    preview: toPreview(v.preview),
  };
}

function toResult(v: unknown): RestoreResult | null {
  if (v === null || v === undefined) return null;
  if (!isObject(v) || !isString(v.id) || !isString(v.outcome) || !isString(v.code)) invalid();
  // An outcome a newer core knows counts as a failure that needs a look.
  const outcome = (RESTORE_OUTCOMES as readonly string[]).includes(v.outcome) ? (v.outcome as RestoreOutcome) : 'rollback_failed';
  return {
    id: v.id,
    outcome,
    code: v.code,
    step: isString(v.step) ? v.step : '',
    started_at: isString(v.started_at) ? v.started_at : '',
    finished_at: isString(v.finished_at) ? v.finished_at : '',
    replays: isNumber(v.replays) ? v.replays : -1,
    log: isString(v.log) ? v.log : '',
  };
}

export function toRestoreStatus(body: unknown): RestoreStatus {
  if (!isObject(body) || typeof body.available !== 'boolean' || !Array.isArray(body.backups)) invalid();
  const run = body.run;
  return {
    available: body.available,
    upload_max: isNumber(body.upload_max) ? body.upload_max : 0,
    pre_backup: isString(body.pre_backup) ? body.pre_backup : 'off',
    backups: body.backups.map(toBackup),
    session: toSession(body.session),
    run: isObject(run) && isString(run.id) && isString(run.phase) ? { id: run.id, phase: run.phase } : null,
    result: toResult(body.result),
  };
}

/** The state of the restore; needs core.modules.manage and core.accounts.manage. */
export async function getRestoreStatus(signal?: AbortSignal): Promise<RestoreStatus> {
  return toRestoreStatus(await apiCall('GET', BASE, undefined, signal));
}

/** Ends the session: the server removes all its plain text. 409 busy once the restore was asked for. */
export async function cancelRestore(): Promise<void> {
  await apiCall('DELETE', BASE);
}

/**
 * Sends file raw to the server, with its progress in bytes; resolves to
 * the ID of the new session. fetch cannot tell the progress of an upload,
 * XMLHttpRequest can. Throws ApiError like apiCall; 'aborted' after signal.
 * No time limit: the server ends an upload without progress for 5 minutes.
 */
export function uploadBackup(file: Blob, onProgress: (done: number, total: number) => void, signal?: AbortSignal): Promise<string> {
  return new Promise((resolve, reject) => {
    if (signal?.aborted) {
      reject(new ApiError(0, 'aborted'));
      return;
    }
    const xhr = new XMLHttpRequest();
    const abort = () => xhr.abort();
    signal?.addEventListener('abort', abort);
    const done = (fn: () => void) => {
      signal?.removeEventListener('abort', abort);
      fn();
    };
    xhr.open('POST', `${BASE}/upload`);
    xhr.withCredentials = true;
    xhr.setRequestHeader('Accept', 'application/json');
    xhr.setRequestHeader('Content-Type', 'application/octet-stream');
    xhr.upload.onprogress = (e) => onProgress(e.loaded, e.lengthComputable ? e.total : file.size);
    xhr.onabort = () => done(() => reject(new ApiError(0, 'aborted')));
    xhr.onerror = () => done(() => reject(new ApiError(0, 'network')));
    xhr.onload = () =>
      done(() => {
        let body: unknown = null;
        try {
          body = JSON.parse(xhr.responseText);
        } catch {
          // handled below
        }
        if (xhr.status >= 200 && xhr.status < 300) {
          if (isObject(body) && isString(body.id)) resolve(body.id);
          else reject(new ApiError(xhr.status, 'invalid_response'));
          return;
        }
        const code = isObject(body) && isString(body.error) ? body.error : 'http';
        reject(new ApiError(xhr.status, code));
      });
    xhr.send(file);
  });
}

/** What the check of a backup needs; identity is dropped by the caller right after. */
export type PrepareSource = { source: 'local'; name: string } | { source: 'upload' };

/** Starts the check in the background (202); the state tells how it ends. */
export async function prepareRestore(from: PrepareSource, identity: string): Promise<string> {
  const body = from.source === 'local' ? { source: 'local', name: from.name, identity } : { source: 'upload', identity };
  const r = await apiCall('POST', `${BASE}/prepare`, body);
  if (!isObject(r) || !isString(r.id)) invalid();
  return r.id;
}

/**
 * Hands the restore of session id to vos-upgrade. 403 reauth_required
 * without a fresh confirmation, 409 busy, 422 club_name_mismatch or
 * nobody_can_sign_in.
 */
export async function applyRestore(id: string, clubName?: string): Promise<void> {
  await apiCall('POST', `${BASE}/apply`, clubName ? { id, club_name: clubName } : { id });
}

/** The key of the text of a code under backup.restore.code. */
export function restoreCodeKey(code: string): string {
  return `backup.restore.code.${(RESTORE_CODES as readonly string[]).includes(code) ? code : 'other'}`;
}

/** The key of the text of a result code; rollback_<step> and unknown codes have their own. */
export function resultCodeKey(code: string): string {
  if ((RESULT_CODES as readonly string[]).includes(code)) return `backup.restore.resultCode.${code}`;
  if (code.startsWith('rollback_')) return rollbackStep(code) ? 'backup.restore.resultCode.rollback' : 'backup.restore.resultCode.rollbackOther';
  return 'backup.restore.resultCode.unknown';
}

/** The step of the rollback a code rollback_<step> names, or undefined. */
export function rollbackStep(code: string): (typeof ROLLBACK_STEPS)[number] | undefined {
  const step = code.startsWith('rollback_') ? code.slice('rollback_'.length) : '';
  return ROLLBACK_STEPS.find((s) => s === step);
}

/** The step of the progress a phase or a result step names, or undefined. */
export function restoreStepName(step: string): RestoreStep | undefined {
  return STEP_OF[step];
}

/** The index in RESTORE_STEPS a run is at; -1 while the server has not taken the order yet. */
export function restoreStepOf(run: RestoreRun | null): number {
  if (!run) return -1;
  const step = STEP_OF[run.phase];
  // Rolling back follows the health check or a failed step: the list stays at its end.
  return step ? RESTORE_STEPS.indexOf(step) : RESTORE_STEPS.length - 1;
}

/** The file name of the log of restore id. */
export function restoreLogFileName(id: string): string {
  return `vos-core-restore-${id.replace(/[^0-9a-f]/g, '') || 'log'}.log`;
}

/** Downloads the log of restore id as a text file. */
export function downloadRestoreLog(id: string, log: string): void {
  const url = URL.createObjectURL(new Blob([log], { type: 'text/plain' }));
  try {
    const a = document.createElement('a');
    a.href = url;
    a.download = restoreLogFileName(id);
    a.hidden = true;
    document.body.append(a);
    a.click();
    a.remove();
  } finally {
    // Revoked after the click has started the download.
    setTimeout(() => URL.revokeObjectURL(url), 0);
  }
}

/** How long the page shows a result nobody confirmed. */
export const RESULT_SHOW_DAYS = 7;

const SEEN_KEY = 'vos.backupRestore.seen';

/** Whether "Got it" hid the result id in this browser. */
export function resultSeen(id: string): boolean {
  try {
    return window.localStorage.getItem(SEEN_KEY) === id;
  } catch {
    return false;
  }
}

/** "Got it": hides the result id in this browser. Only the ID of the restore is kept. */
export function markResultSeen(id: string): void {
  try {
    window.localStorage.setItem(SEEN_KEY, id);
  } catch {
    // Without storage the card comes back with the next visit.
  }
}

/** Whether the page shows result r at now: not confirmed and at most RESULT_SHOW_DAYS old. */
export function showResult(r: RestoreResult | null, now: number): r is RestoreResult {
  if (!r || resultSeen(r.id)) return false;
  const at = Date.parse(r.finished_at);
  return Number.isNaN(at) || now - at <= RESULT_SHOW_DAYS * 24 * 3_600_000;
}

const RETURN_KEY = 'vos.backupRestore.return';

/**
 * The restore ended all sessions: the next sign-in in this tab leads back
 * to the Backup page. Only the mark "1" is kept, nothing about the person;
 * sessionStorage keeps it through the second factor and an external sign-in.
 */
export function markReturnToBackup(): void {
  try {
    window.sessionStorage.setItem(RETURN_KEY, '1');
  } catch {
    // Without storage the sign-in leads to the start page; the result still waits on the Backup page.
  }
}

/** Whether markReturnToBackup set the mark in this tab. */
export function returnToBackupPending(): boolean {
  try {
    return window.sessionStorage.getItem(RETURN_KEY) === '1';
  } catch {
    return false;
  }
}

export function clearReturnToBackup(): void {
  try {
    window.sessionStorage.removeItem(RETURN_KEY);
  } catch {
    // Nothing to clear without storage.
  }
}

/** Reads an identity file in the browser; nothing is sent. Throws 'too_large' for a file far bigger than an identity. */
export async function readIdentityFile(file: Blob): Promise<string> {
  if (file.size > IDENTITY_MAX_BYTES) throw new ApiError(0, 'too_large');
  return (await file.text()).trim();
}

/** Whether text looks like an age identity: the core checks it for real. */
export function looksLikeIdentity(text: string): boolean {
  return /AGE-SECRET-KEY-/i.test(text);
}

/** Whole days between iso and now, at least 0. */
export function daysSince(iso: string, now: number): number {
  const at = Date.parse(iso);
  return Number.isNaN(at) ? 0 : Math.max(0, Math.floor((now - at) / 86_400_000));
}

/** A size in bytes as people read it, in the language lang (kB, MB or GB, decimal). */
export function formatBytes(bytes: number, lang: string): string {
  const [unit, div] = bytes >= 1e9 ? (['gigabyte', 1e9] as const) : bytes >= 1e6 ? (['megabyte', 1e6] as const) : (['kilobyte', 1e3] as const);
  return new Intl.NumberFormat(lang, { style: 'unit', unit, maximumFractionDigits: 1 }).format(bytes / div);
}

/**
 * The version of a backup in plain words: the same as now, another program
 * with the same data format, or older (the core migrates it on start). A
 * newer one never gets a preview (schema_too_new).
 */
export function versionVerdict(p: Pick<RestorePreview, 'program_version' | 'schema_version' | 'current_program_version' | 'current_schema_version'>): 'same' | 'compatible' | 'older' {
  if (p.schema_version < p.current_schema_version) return 'older';
  return p.program_version === p.current_program_version ? 'same' : 'compatible';
}
