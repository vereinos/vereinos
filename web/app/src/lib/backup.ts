// The backups of the server (/api/v1/system/backup, docs/backup.md): their
// state per part and the setup of the backup key. The identity (private
// key) lives only in the state of the assistant: never in localStorage,
// sessionStorage, the URL or a log.
import { ADMIN_PATH } from './admin';
import { apiCall } from './api';
import { ApiError } from './auth';

const BASE = '/api/v1/system/backup';

export const BACKUP_PATH = `${ADMIN_PATH}/backup`;

/** Levels of the report; each has a text under backup.level.<level>. */
export const BACKUP_LEVELS = ['ok', 'warning', 'off', 'unknown'] as const;
export type BackupLevel = (typeof BACKUP_LEVELS)[number];

/** How old the newest backup of a part may be (core: backupstatus.MaxAge). */
export const MAX_AGE_HOURS = 48;

/**
 * Codes of a failed run with their own text under backup.code.<code>; any
 * other shows backup.code.other.
 */
export const RUN_CODES = ['no_recipients', 'recipients_unreadable', 'locked', 'interrupted', 'failed'] as const;

export interface BackupPart {
  /** "core" or a module ID. */
  part: string;
  last_ok: string | null;
  last_run: string | null;
  result: '' | 'ok' | 'failed';
  code: string;
  age_hours: number | null;
  warning: boolean;
}

/**
 * Codes of a failed copy off-site (package offsite) with their own text
 * under backup.offsite.code.<code>; any other shows backup.offsite.code.failed.
 */
export const OFFSITE_CODES = [
  'config_invalid',
  'unreachable',
  'tls',
  'timeout',
  'auth',
  'not_found',
  'quota',
  'redirect',
  'size_mismatch',
  'server',
  'local_read',
  'failed',
  'remote_conflict',
  'address_refused',
] as const;

/** The target of the copy as the core shows it: no path, no user, never the password. */
export interface OffsiteTarget {
  host: string;
  keep_days: number;
}

/** States of the last setup request of the web UI. */
export type OffsiteSetupState = 'pending' | 'ok' | 'failed' | 'not_taken';

/** The last setup request since the start of the core. */
export interface OffsiteSetup {
  id: string;
  state: OffsiteSetupState;
  /** Of the root service: ok, invalid, exists, locked, failed; "" while pending. */
  code: string;
}

/** The copy of the backups off-site (vos-backup-offsite). */
export interface BackupOffsite {
  /** Whether /etc/vereinos/backup-offsite.json exists. */
  configured: boolean;
  last_run: string | null;
  result: '' | 'ok' | 'failed';
  code: string;
  last_ok: string | null;
  /** The status file exists but cannot be read. */
  unreadable: boolean;
  /** Missing from a core older than K3-ii; null without the overview. */
  target?: OffsiteTarget | null;
  /** The lock file keeps the web UI from changing the target. */
  locked?: boolean;
  setup?: OffsiteSetup | null;
}

/** How the page shows the copy off-site. */
export type OffsiteView = 'off' | 'unknown' | 'failed' | 'pending' | 'stale' | 'ok';

/** The view of the copy off-site at now, with the thresholds of the system state (48 hours). */
export function offsiteView(o: BackupOffsite | undefined, now: number): OffsiteView {
  if (!o) return 'unknown';
  if (!o.configured) return 'off';
  if (o.unreadable) return 'unknown';
  const lastOk = o.last_ok ? Date.parse(o.last_ok) : NaN;
  const lastRun = o.last_run ? Date.parse(o.last_run) : NaN;
  if (o.result === 'failed' && (Number.isNaN(lastOk) || lastRun > lastOk)) return 'failed';
  if (Number.isNaN(lastOk)) return 'pending';
  return now - lastOk > MAX_AGE_HOURS * 3_600_000 ? 'stale' : 'ok';
}

export interface BackupReport {
  level: BackupLevel;
  /** State of the recipients file: ok, missing, unreadable, invalid. */
  key: string;
  supervisor: 'ok' | 'off' | 'unavailable';
  grace: boolean;
  parts: BackupPart[];
  /** Missing from a core older than K3-i. */
  offsite?: BackupOffsite;
}

export interface KeyPair {
  identity: string;
  recipient: string;
  created: string;
}

function isReport(v: unknown): v is BackupReport {
  if (typeof v !== 'object' || v === null) return false;
  const r = v as Record<string, unknown>;
  return (
    BACKUP_LEVELS.includes(r.level as BackupLevel) &&
    typeof r.key === 'string' &&
    typeof r.supervisor === 'string' &&
    typeof r.grace === 'boolean' &&
    Array.isArray(r.parts) &&
    r.parts.every((p) => typeof p === 'object' && p !== null && typeof (p as BackupPart).part === 'string') &&
    (r.offsite === undefined || isOffsite(r.offsite))
  );
}

function isOffsite(v: unknown): v is BackupOffsite {
  if (typeof v !== 'object' || v === null) return false;
  const o = v as Record<string, unknown>;
  const time = (x: unknown) => x === null || typeof x === 'string';
  const target = (x: unknown) =>
    x === undefined || x === null || (typeof x === 'object' && typeof (x as OffsiteTarget).host === 'string' && typeof (x as OffsiteTarget).keep_days === 'number');
  const setup = (x: unknown) =>
    x === undefined || x === null || (typeof x === 'object' && typeof (x as OffsiteSetup).id === 'string' && typeof (x as OffsiteSetup).state === 'string' && typeof (x as OffsiteSetup).code === 'string');
  return (
    typeof o.configured === 'boolean' &&
    typeof o.unreadable === 'boolean' &&
    time(o.last_run) &&
    time(o.last_ok) &&
    typeof o.result === 'string' &&
    typeof o.code === 'string' &&
    target(o.target) &&
    setup(o.setup) &&
    (o.locked === undefined || typeof o.locked === 'boolean')
  );
}

/** GET the state of the backups; needs core.system.read or core.modules.manage. */
export async function getBackupReport(signal?: AbortSignal): Promise<BackupReport> {
  const r = await apiCall('GET', BASE, undefined, signal);
  if (!isReport(r)) throw new ApiError(0, 'invalid_response');
  return r;
}

/**
 * A new key pair, made in the memory of the core and kept nowhere. 409
 * key_exists once a recipients file is there.
 */
export async function generateKeyPair(): Promise<KeyPair> {
  const r = (await apiCall('POST', `${BASE}/keygen`)) as Partial<KeyPair> | null;
  if (typeof r?.identity !== 'string' || typeof r.recipient !== 'string' || typeof r.created !== 'string') {
    throw new ApiError(0, 'invalid_response');
  }
  return { identity: r.identity, recipient: r.recipient, created: r.created };
}

/**
 * Hands the public key to the root service of the server; 403
 * reauth_required without a fresh confirmation (useReauth).
 */
export async function installRecipient(recipient: string): Promise<void> {
  await apiCall('POST', `${BASE}/recipient`, { recipient });
}

/** How long the page waits for the root service to write the key. */
export const INSTALL_TIMEOUT_MS = 30_000;
export const INSTALL_POLL_MS = 1_000;

/** The last characters of the identity the person types to confirm she kept it. */
export function keyTail(identity: string): string {
  return identity.slice(-4);
}

/** The date of created (RFC 3339) as YYYY-MM-DD. */
function day(created: string): string {
  return /^\d{4}-\d{2}-\d{2}/.exec(created)?.[0] ?? 'datum';
}

/** The file name of the identity file. */
export function identityFileName(created: string): string {
  return `vereinos-backup-identitaet-${day(created)}.txt`;
}

/**
 * The identity file: comments with the date and the server (its address,
 * so files of several servers are not mixed up), then the key, as
 * vos-core backup keygen prints it.
 */
export function identityFile(k: KeyPair, server = ''): string {
  const where = server ? `# server: ${server}\n` : '';
  return `# VereinOS backup identity, created: ${k.created}\n${where}${k.identity}\n`;
}

/** Saves the identity as a text file through the browser; nothing is sent. */
export function downloadIdentity(k: KeyPair, server = ''): void {
  const url = URL.createObjectURL(new Blob([identityFile(k, server)], { type: 'text/plain' }));
  try {
    const a = document.createElement('a');
    a.href = url;
    a.download = identityFileName(k.created);
    a.hidden = true;
    document.body.append(a);
    a.click();
    a.remove();
  } finally {
    // Revoked after the click has started the download.
    setTimeout(() => URL.revokeObjectURL(url), 0);
  }
}

const DISMISS_KEY = 'vos.backupReminder.dismissed';

/** Whether "Not now" hid the reminder on the start page in this browser. */
export function reminderDismissed(): boolean {
  try {
    return window.localStorage.getItem(DISMISS_KEY) === '1';
  } catch {
    return false;
  }
}

/** "Not now": hides the reminder on the start page in this browser; the banner of the backup page stays. */
export function dismissReminder(): void {
  try {
    window.localStorage.setItem(DISMISS_KEY, '1');
  } catch {
    // Without storage the reminder comes back with the next visit.
  }
}

/** The default retention of the copies off-site (offsite.DefaultKeepDays). */
export const OFFSITE_KEEP_DAYS = 30;
export const OFFSITE_MAX_KEEP_DAYS = 3650;

/** What the assistant sends; the password lives only in its state. */
export interface OffsiteAccess {
  url: string;
  user: string;
  password: string;
}

/**
 * Tests the connection from the server (PROPFIND on the folder); writes
 * nothing. "ok" or a code of OFFSITE_CODES; 429 rate_limited after 10 tests
 * in a minute.
 */
export async function testOffsite(a: OffsiteAccess): Promise<string> {
  const r = (await apiCall('POST', `${BASE}/offsite/test`, { url: a.url, user: a.user, password: a.password })) as { code?: unknown } | null;
  if (typeof r?.code !== 'string') throw new ApiError(0, 'invalid_response');
  return r.code;
}

/**
 * Saves the target: the server tests again and hands it to its root
 * service. 403 reauth_required without a fresh confirmation (useReauth);
 * 409 pending, locked or exists; 422 with the code of a failed test.
 */
export async function saveOffsite(a: OffsiteAccess, keepDays: number, replace: boolean): Promise<string> {
  const r = (await apiCall('POST', `${BASE}/offsite`, { url: a.url, user: a.user, password: a.password, keep_days: keepDays, replace })) as { id?: unknown } | null;
  if (typeof r?.id !== 'string') throw new ApiError(0, 'invalid_response');
  return r.id;
}

/** Switches the copy off-site off through the root service; like saveOffsite. */
export async function switchOffsiteOff(): Promise<string> {
  const r = (await apiCall('POST', `${BASE}/offsite/off`, {})) as { id?: unknown } | null;
  if (typeof r?.id !== 'string') throw new ApiError(0, 'invalid_response');
  return r.id;
}

/** How long the page waits for the root service (the core gives up after 60 s). */
export const OFFSITE_TIMEOUT_MS = 65_000;

/**
 * Asks for the state of the backups until the request id is no longer
 * pending, at most OFFSITE_TIMEOUT_MS; null if it stays pending. A failed
 * question counts as "not yet".
 */
export async function waitForOffsite(id: string, signal?: AbortSignal): Promise<{ setup: OffsiteSetup; report: BackupReport } | null> {
  const end = Date.now() + OFFSITE_TIMEOUT_MS;
  while (Date.now() < end && !signal?.aborted) {
    try {
      const report = await getBackupReport(signal);
      const setup = report.offsite?.setup;
      if (setup && setup.id === id && setup.state !== 'pending') return { setup, report };
    } catch {
      // The next question may work.
    }
    await new Promise((r) => setTimeout(r, INSTALL_POLL_MS));
  }
  return null;
}

/** "Later" of the assistant: where it stood, without the password. */
export interface OffsiteDraft {
  url: string;
  user: string;
  keepDays: number;
}

const DRAFT_KEY = 'vos.offsiteDraft';
const OFFSITE_DISMISS_KEY = 'vos.offsiteHint.dismissed';

/** The draft of "Later" in this tab, or null. */
export function loadOffsiteDraft(): OffsiteDraft | null {
  try {
    const v = JSON.parse(window.sessionStorage.getItem(DRAFT_KEY) ?? 'null') as Partial<OffsiteDraft> | null;
    if (v && typeof v.url === 'string' && typeof v.user === 'string' && typeof v.keepDays === 'number') return { url: v.url, user: v.user, keepDays: v.keepDays };
  } catch {
    // No storage, no draft.
  }
  return null;
}

/** Keeps the draft for this tab only; never the password. */
export function saveOffsiteDraft(d: OffsiteDraft | null): void {
  try {
    if (d) window.sessionStorage.setItem(DRAFT_KEY, JSON.stringify({ url: d.url, user: d.user, keepDays: d.keepDays }));
    else window.sessionStorage.removeItem(DRAFT_KEY);
  } catch {
    // Without storage "Later" starts empty again.
  }
}

/** Whether "Not now" hid the hint to set up the copy off-site in this browser. */
export function offsiteHintDismissed(): boolean {
  try {
    return window.localStorage.getItem(OFFSITE_DISMISS_KEY) === '1';
  } catch {
    return false;
  }
}

/** "Not now": hides the hint; the assistant stays reachable in Administration → Backup. */
export function dismissOffsiteHint(): void {
  try {
    window.localStorage.setItem(OFFSITE_DISMISS_KEY, '1');
  } catch {
    // Without storage the hint comes back with the next visit.
  }
}
