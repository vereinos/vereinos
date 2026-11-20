// The access report (Art. 15 GDPR, /api/v1/data-export,
// docs/datenschutz/auskunft.md): the core collects the data of the own
// account, or with core.privacy.manage of a member or of any account, from
// itself and every module into one ZIP that can be downloaded for 24 hours.
import { apiCall, apiGetOrNull } from './api';
import { ApiError } from './auth';

const BASE = '/api/v1/data-export';

export const MY_DATA_PATH = '/konto/meine-daten';
export const RIGHT_PRIVACY_MANAGE = 'core.privacy.manage';
/** How often the page asks while the report is being built. */
export const POLL_MS = 2000;

export type ExportState = 'queued' | 'running' | 'ready' | 'failed';
export type PartStatus = 'ok' | 'unreachable' | 'error' | 'invalid' | 'too_large' | 'files_incomplete';

export interface ExportPart {
  /** "" for the core. */
  module: string;
  /** The part of the module about the member, not about the account. */
  member: boolean;
  status: PartStatus;
  /** Error code of the module with status "error". */
  error?: string;
}

export interface DataExport {
  status: ExportState;
  done: number;
  total: number;
  createdAt: Date;
  finishedAt?: Date;
  expiresAt?: Date;
  /** The person has no account: only modules that know members were asked. */
  noAccount: boolean;
  parts: ExportPart[];
}

const STATES: readonly ExportState[] = ['queued', 'running', 'ready', 'failed'];
const PART_STATES: readonly PartStatus[] = ['ok', 'unreachable', 'error', 'invalid', 'too_large', 'files_incomplete'];

function isRecord(v: unknown): v is Record<string, unknown> {
  return typeof v === 'object' && v !== null && !Array.isArray(v);
}

function date(v: unknown): Date | undefined {
  if (typeof v !== 'string') return undefined;
  const d = new Date(v);
  return Number.isNaN(d.getTime()) ? undefined : d;
}

/** Reads an answer of the API; throws invalid_response for anything else. */
export function parseExport(v: unknown): DataExport {
  if (!isRecord(v) || !STATES.includes(v.status as ExportState)) throw new ApiError(200, 'invalid_response');
  const createdAt = date(v.created_at);
  if (!createdAt) throw new ApiError(200, 'invalid_response');
  const parts: ExportPart[] = [];
  for (const p of Array.isArray(v.parts) ? v.parts : []) {
    if (!isRecord(p) || !PART_STATES.includes(p.status as PartStatus)) continue;
    const part: ExportPart = {
      module: typeof p.module === 'string' ? p.module : '',
      member: p.subject_kind === 'member',
      status: p.status as PartStatus,
    };
    if (typeof p.error === 'string' && p.error !== '') part.error = p.error;
    parts.push(part);
  }
  const out: DataExport = {
    status: v.status as ExportState,
    done: typeof v.done === 'number' ? v.done : 0,
    total: typeof v.total === 'number' && v.total > 0 ? v.total : 1,
    createdAt,
    noAccount: v.no_account === true,
    parts,
  };
  const finishedAt = date(v.finished_at);
  if (finishedAt) out.finishedAt = finishedAt;
  const expiresAt = date(v.expires_at);
  if (expiresAt) out.expiresAt = expiresAt;
  return out;
}

/**
 * Whose report: the own one (undefined), or with core.privacy.manage that of
 * a member or of an account (guests and locked accounts included).
 */
export type ExportTarget = { member: string } | { account: string } | undefined;

/** The API of the report of target. */
export function exportBase(target?: ExportTarget): string {
  if (target === undefined) return BASE;
  if ('member' in target) return `${BASE}/members/${encodeURIComponent(target.member)}`;
  return `${BASE}/accounts/${encodeURIComponent(target.account)}`;
}

export function downloadUrl(target?: ExportTarget): string {
  return `${exportBase(target)}/download`;
}

/** The current job, or null if there is none (the core answers 200 null). */
export async function getExport(target?: ExportTarget, signal?: AbortSignal): Promise<DataExport | null> {
  try {
    const data = await apiGetOrNull(exportBase(target), signal);
    return data === null ? null : parseExport(data);
  } catch (err) {
    // An older core answers 404 instead, for example during an update.
    if (err instanceof ApiError && err.status === 404 && err.code === 'not_found') return null;
    throw err;
  }
}

/**
 * Starts a job; 409 "exists" if one is running or ready, 429 "rate_limited"
 * (with retryAfter) after three starts for the person within 24 hours.
 */
export async function startExport(target?: ExportTarget): Promise<DataExport> {
  return parseExport(await apiCall('POST', exportBase(target)));
}

/**
 * Asks whether the report of a member or account can be downloaded now;
 * 403 reauth_required without a fresh confirmation (see useReauth).
 */
export async function checkDownload(target: ExportTarget): Promise<void> {
  await apiCall('GET', `${downloadUrl(target)}/check`);
}

/** Deletes the job with its ZIP; one that is gone already counts as done. */
export async function deleteExport(target?: ExportTarget): Promise<void> {
  try {
    await apiCall('DELETE', exportBase(target));
  } catch (err) {
    if (err instanceof ApiError && err.status === 404) return;
    throw err;
  }
}
