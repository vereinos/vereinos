import { QUEEN_DISPOSITIONS, type QueenDisposition } from '@/types';

// Local drafts ("Später"): only on this device, in the localStorage of the
// module's subdomain, at most 7 days, gone at the next 401 (signIn()),
// after success and with "Jetzt nicht". They never go to the server. A
// draft holds IDs of boxes and apiaries, numbers, a code, a day and the
// freely chosen name of the hive: no notes (free text may name people), no
// person, nothing of the core. Without localStorage (blocked, private
// mode) nothing is kept and the app works the same.

/** All keys of local drafts start like this; clearLocalDrafts() removes them. */
export const DRAFT_PREFIXES = ['imkerei.split-draft.'] as const;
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

const expired = (d: SplitDraft, now: number) => now - Date.parse(d.savedAt) > DRAFT_MAX_AGE_MS;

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

/** At the start of the app: removes every split draft that is expired or unreadable. */
export function clearExpired(now = Date.now()): void {
  for (const k of keys()) {
    if (!k.startsWith(SPLIT_PREFIX)) continue;
    let raw: string | null = null;
    try {
      raw = storage()?.getItem(k) ?? null;
    } catch {
      // read as gone
    }
    const d = k.startsWith(`${SPLIT_PREFIX}${SPLIT_VERSION}.`) ? parse(raw) : undefined;
    if (!d || expired(d, now)) remove(k);
  }
}

/** On signing out (every 401): removes all local drafts, other keys stay. */
export function clearLocalDrafts(): void {
  for (const k of keys()) {
    if (DRAFT_PREFIXES.some((p) => k.startsWith(p))) remove(k);
  }
}
