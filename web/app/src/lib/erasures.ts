// Erasure on request and the erasure protocol (Art. 17 GDPR,
// docs/datenschutz/loeschung.md): POST /api/v1/members/{id}/erase deletes
// a member with its account at once, the core then erases its data in the
// modules; /api/v1/erasures shows what is still open and the history. No
// answer holds a name or a pseudonym, only ids.
import { ADMIN_PATH } from './admin';
import { apiCall } from './api';
import { ApiError } from './auth';

export const ERASURES_PATH = `${ADMIN_PATH}/loeschungen`;
const MEMBERS = '/api/v1/members';
const BASE = '/api/v1/erasures';

export interface ErasePreview {
  /** The member has an account, so the modules erase its data too. */
  account: boolean;
  /** Ids of the modules that get the erasure. */
  modules: string[];
}

const isStrings = (v: unknown): v is string[] => Array.isArray(v) && v.every((s) => typeof s === 'string');

export async function getErasePreview(memberId: string, signal?: AbortSignal): Promise<ErasePreview> {
  const v = (await apiCall('GET', `${MEMBERS}/${encodeURIComponent(memberId)}/erase-preview`, undefined, signal)) as Record<string, unknown>;
  if (typeof v.account !== 'boolean' || !isStrings(v.modules)) throw new ApiError(200, 'invalid_response');
  return { account: v.account, modules: v.modules };
}

/** Erases the member at once; needs a fresh confirmation (403 reauth_required). */
export async function eraseMember(memberId: string): Promise<void> {
  await apiCall('POST', `${MEMBERS}/${encodeURIComponent(memberId)}/erase`);
}

export type PartState = 'due' | 'failing' | 'waiting';
const PART_STATES: readonly PartState[] = ['due', 'failing', 'waiting'];

export interface OpenPart {
  /** "core" or the id of a module. */
  part: string;
  state: PartState;
  attempts: number;
  lastError?: string;
  nextAttemptAt: Date;
}

export interface OpenErasure {
  id: string;
  targetType: 'account' | 'member';
  targetId: string;
  reason: string;
  createdAt: Date;
  parts: OpenPart[];
}

export interface HistoryEntry {
  seq: number;
  action: string;
  at: Date;
  target?: { type: string; id: string };
  details: Record<string, string>;
}

export interface ErasureProtocol {
  open: OpenErasure[];
  /** All open erasures; open holds at most the oldest 200. */
  openTotal: number;
  history: HistoryEntry[];
}

function date(v: unknown): Date {
  const d = typeof v === 'string' ? new Date(v) : new Date(NaN);
  if (Number.isNaN(d.getTime())) throw new ApiError(200, 'invalid_response');
  return d;
}

function toPart(v: unknown): OpenPart {
  const p = (v ?? {}) as Record<string, unknown>;
  if (typeof p.part !== 'string' || !PART_STATES.includes(p.state as PartState) || typeof p.attempts !== 'number') {
    throw new ApiError(200, 'invalid_response');
  }
  const part: OpenPart = { part: p.part, state: p.state as PartState, attempts: p.attempts, nextAttemptAt: date(p.next_attempt_at) };
  if (typeof p.last_error === 'string') part.lastError = p.last_error;
  return part;
}

function toOpen(v: unknown): OpenErasure {
  const o = (v ?? {}) as Record<string, unknown>;
  if (
    typeof o.id !== 'string' ||
    (o.target_type !== 'account' && o.target_type !== 'member') ||
    typeof o.target_id !== 'string' ||
    typeof o.reason !== 'string' ||
    !Array.isArray(o.parts)
  ) {
    throw new ApiError(200, 'invalid_response');
  }
  return { id: o.id, targetType: o.target_type, targetId: o.target_id, reason: o.reason, createdAt: date(o.created_at), parts: o.parts.map(toPart) };
}

function toEntry(v: unknown): HistoryEntry {
  const h = (v ?? {}) as Record<string, unknown>;
  const details = (h.details ?? {}) as Record<string, unknown>;
  if (typeof h.seq !== 'number' || typeof h.action !== 'string' || typeof details !== 'object' || Object.values(details).some((d) => typeof d !== 'string')) {
    throw new ApiError(200, 'invalid_response');
  }
  const entry: HistoryEntry = { seq: h.seq, action: h.action, at: date(h.at), details: details as Record<string, string> };
  const target = h.target as Record<string, unknown> | null | undefined;
  if (target && typeof target.type === 'string' && typeof target.id === 'string') entry.target = { type: target.type, id: target.id };
  return entry;
}

/** Page size of the history. */
export const HISTORY_PAGE = 50;

/** Open erasures and the newest history entries, older than before if given. */
export async function getErasures(before?: number, signal?: AbortSignal): Promise<ErasureProtocol> {
  const q = new URLSearchParams({ limit: String(HISTORY_PAGE) });
  if (before !== undefined) q.set('before', String(before));
  const v = (await apiCall('GET', `${BASE}?${q.toString()}`, undefined, signal)) as Record<string, unknown>;
  if (!Array.isArray(v.open) || !Array.isArray(v.history) || typeof v.open_total !== 'number') throw new ApiError(200, 'invalid_response');
  return { open: v.open.map(toOpen), openTotal: v.open_total, history: v.history.map(toEntry) };
}

/** Makes the open parts due now; 429 too_soon within a minute of the last time. Returns how many. */
export async function retryErasures(): Promise<number> {
  const v = (await apiCall('POST', `${BASE}/retry`)) as Record<string, unknown>;
  if (typeof v.parts !== 'number') throw new ApiError(200, 'invalid_response');
  return v.parts;
}

/** The ids a module keeps by law, from the details retained, retained_2, … of erasure.part. */
export function retainedIds(details: Record<string, string>): string[] {
  const out: string[] = [];
  for (const key of ['retained', 'retained_2', 'retained_3', 'retained_4', 'retained_5']) {
    if (details[key]) out.push(...details[key].split(','));
  }
  return out;
}
