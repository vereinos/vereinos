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
] as const;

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
  return typeof o.configured === 'boolean' && typeof o.unreadable === 'boolean' && time(o.last_run) && time(o.last_ok) && typeof o.result === 'string' && typeof o.code === 'string';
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
