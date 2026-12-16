import { QUEEN_DISPOSITIONS, QUEEN_SOURCES, type QueenDisposition, type QueenSource } from '@/types';

// Local drafts ("Später"): only on this device, in the localStorage of the
// module's subdomain, at most 7 days, gone at the next 401 (signIn()),
// after success and with "Jetzt nicht". They never go to the server. A
// draft holds IDs of boxes, apiaries and queens, numbers, codes, flags, a
// day and the freely chosen name of the hive: no notes and no line of a
// queen (free text may name people), no
// person, nothing of the core. Without localStorage (blocked, private
// mode) nothing is kept and the app works the same.

/** All keys of local drafts start like this; clearLocalDrafts() removes them. */
export const DRAFT_PREFIXES = ['imkerei.split-draft.', 'imkerei.queen-draft.'] as const;
const SPLIT_PREFIX = 'imkerei.split-draft.';
const SPLIT_VERSION = 'v1';
export const DRAFT_MAX_AGE_MS = 7 * 24 * 60 * 60 * 1000;

export const splitDraftKey = (hiveId: string) => `${SPLIT_PREFIX}${SPLIT_VERSION}.${hiveId}`;

/** Step 1–3 of the wizard, 4 is the summary. */
export type SplitStep = 1 | 2 | 3 | 4;

export interface SplitDraft {
  /** ISO 8601. */
  savedAt: string;
  step: SplitStep;
  /** Frames to move by box ID. */
  frames: Record<string, number>;
  newHiveName: string;
  /** yyyy-mm-dd. */
  day: string;
  apiaryId: string;
  queenDisposition: QueenDisposition | '';
}

function storage(): Storage | null {
  try {
    return window.localStorage ?? null;
  } catch {
    return null;
  }
}

function remove(key: string) {
  try {
    storage()?.removeItem(key);
  } catch {
    // nothing to remove
  }
}

function keys(): string[] {
  const s = storage();
  if (!s) return [];
  try {
    const out: string[] = [];
    for (let i = 0; i < s.length; i++) {
      const k = s.key(i);
      if (k !== null) out.push(k);
    }
    return out;
  } catch {
    return [];
  }
}

const isRecord = (v: unknown): v is Record<string, unknown> => typeof v === 'object' && v !== null && !Array.isArray(v);

/** The draft in raw, when it has the shape this version writes; else undefined. */
function parse(raw: string | null): SplitDraft | undefined {
  if (raw === null) return undefined;
  let v: unknown;
  try {
    v = JSON.parse(raw);
  } catch {
    return undefined;
  }
  if (!isRecord(v)) return undefined;
  const { savedAt, step, frames, newHiveName, day, apiaryId, queenDisposition } = v;
  if (typeof savedAt !== 'string' || Number.isNaN(Date.parse(savedAt))) return undefined;
  if (step !== 1 && step !== 2 && step !== 3 && step !== 4) return undefined;
  if (!isRecord(frames)) return undefined;
  const counts: Record<string, number> = {};
  for (const [k, n] of Object.entries(frames)) {
    if (typeof n !== 'number' || !Number.isInteger(n) || n < 0) return undefined;
    counts[k] = n;
  }
  if (typeof newHiveName !== 'string' || typeof day !== 'string' || typeof apiaryId !== 'string') return undefined;
  if (queenDisposition !== '' && !(QUEEN_DISPOSITIONS as readonly unknown[]).includes(queenDisposition)) return undefined;
  return {
    savedAt,
    step,
    frames: counts,
    newHiveName,
    day,
    apiaryId,
    queenDisposition: queenDisposition as SplitDraft['queenDisposition'],
  };
}

const expired = (d: { savedAt: string }, now: number) => now - Date.parse(d.savedAt) > DRAFT_MAX_AGE_MS;

/** Keeps the draft of a split; false when the browser keeps nothing. */
export function saveSplitDraft(hiveId: string, draft: SplitDraft): boolean {
  const s = storage();
  if (!s) return false;
  try {
    s.setItem(splitDraftKey(hiveId), JSON.stringify(draft));
    return true;
  } catch {
    return false;
  }
}

/** The draft of a split; an expired or broken one is removed and gives null. */
export function loadSplitDraft(hiveId: string, now = Date.now()): SplitDraft | null {
  const s = storage();
  if (!s) return null;
  let raw: string | null;
  try {
    raw = s.getItem(splitDraftKey(hiveId));
  } catch {
    return null;
  }
  if (raw === null) return null;
  const d = parse(raw);
  if (!d || expired(d, now)) {
    remove(splitDraftKey(hiveId));
    return null;
  }
  return d;
}

export function dropSplitDraft(hiveId: string): void {
  remove(splitDraftKey(hiveId));
}

/** At the start of the app: removes every draft that is expired or unreadable. */
export function clearExpired(now = Date.now()): void {
  for (const k of keys()) {
    const split = k.startsWith(SPLIT_PREFIX);
    if (!split && !k.startsWith(QUEEN_PREFIX)) continue;
    let raw: string | null = null;
    try {
      raw = storage()?.getItem(k) ?? null;
    } catch {
      // read as gone
    }
    const d = split
      ? k.startsWith(`${SPLIT_PREFIX}${SPLIT_VERSION}.`)
        ? parse(raw)
        : undefined
      : k.startsWith(`${QUEEN_PREFIX}${QUEEN_VERSION}.`)
        ? parseQueen(raw)
        : undefined;
    if (!d || expired(d, now)) remove(k);
  }
}

/** On signing out (every 401): removes all local drafts, other keys stay. */
export function clearLocalDrafts(): void {
  for (const k of keys()) {
    if (DRAFT_PREFIXES.some((p) => k.startsWith(p))) remove(k);
  }
}

const QUEEN_PREFIX = 'imkerei.queen-draft.';
const QUEEN_VERSION = 'v1';

export const queenDraftKey = (hiveId: string) => `${QUEEN_PREFIX}${QUEEN_VERSION}.${hiveId}`;

/** A queen begun in the assistant and kept with "Später": no line, no notes. */
export interface QueenDraft {
  /** ISO 8601. */
  savedAt: string;
  step: 1 | 2;
  /** The queen being edited; '' for a new one. */
  queenId: string;
  /** As typed, may be empty. */
  year: string;
  marked: boolean;
  clipped: boolean;
  source: QueenSource | '';
  /** yyyy-mm-dd. */
  day: string;
}

function parseQueen(raw: string | null): QueenDraft | undefined {
  if (raw === null) return undefined;
  let v: unknown;
  try {
    v = JSON.parse(raw);
  } catch {
    return undefined;
  }
  if (!isRecord(v)) return undefined;
  const { savedAt, step, queenId, year, marked, clipped, source, day } = v;
  if (typeof savedAt !== 'string' || Number.isNaN(Date.parse(savedAt))) return undefined;
  if (step !== 1 && step !== 2) return undefined;
  if (typeof queenId !== 'string' || typeof year !== 'string' || typeof day !== 'string') return undefined;
  if (typeof marked !== 'boolean' || typeof clipped !== 'boolean') return undefined;
  if (source !== '' && !(QUEEN_SOURCES as readonly unknown[]).includes(source)) return undefined;
  return { savedAt, step, queenId, year, marked, clipped, source: source as QueenDraft['source'], day };
}

/** Keeps the draft of a queen of hive; false when the browser keeps nothing. */
export function saveQueenDraft(hiveId: string, draft: QueenDraft): boolean {
  const s = storage();
  if (!s) return false;
  try {
    s.setItem(queenDraftKey(hiveId), JSON.stringify(draft));
    return true;
  } catch {
    return false;
  }
}

/** The draft of a queen of hive; an expired or broken one is removed and gives null. */
export function loadQueenDraft(hiveId: string, now = Date.now()): QueenDraft | null {
  const s = storage();
  if (!s) return null;
  let raw: string | null;
  try {
    raw = s.getItem(queenDraftKey(hiveId));
  } catch {
    return null;
  }
  if (raw === null) return null;
  const d = parseQueen(raw);
  if (!d || expired(d, now)) {
    remove(queenDraftKey(hiveId));
    return null;
  }
  return d;
}

export function dropQueenDraft(hiveId: string): void {
  remove(queenDraftKey(hiveId));
}
