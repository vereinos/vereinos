// After Stockkarte (fork of Hive-Pal, MIT, see modules/imkerei/NOTICE):
// apps/frontend/src/pages/round/round-state.ts, without comb photo, brood
// pattern and notes.
import type { InspectionInput, RoundHive, RoundLast } from '@/types';

/** Yes / no / not checked. */
export type Finding = boolean | null;

export interface RoundDraft {
  queenSeen: boolean;
  eggs: Finding;
  queenCells: Finding;
  calm: boolean;
  broodFrames: number;
  storesFrames: number;
}

export const MAX_FRAMES = 30;

/** A change of a draft, from the draft as it is now. */
export type DraftChange = (d: RoundDraft) => Partial<RoundDraft>;

/**
 * Starting point for a hive: today's sightings start open, the frame counts
 * and the temperament carry over from the last inspection.
 */
export function initialDraft(last: RoundLast | null): RoundDraft {
  return {
    queenSeen: false,
    eggs: null,
    queenCells: null,
    calm: last?.temperament !== 'defensive',
    broodFrames: last?.broodFrames ?? 0,
    storesFrames: last?.storesFrames ?? 0,
  };
}

/** Tapping cycles a finding: not checked → yes → no → not checked. */
export function nextFinding(value: Finding): Finding {
  if (value === null) return true;
  if (value) return false;
  return null;
}

export function clampFrames(value: number): number {
  return Math.max(0, Math.min(MAX_FRAMES, value));
}

/**
 * The observations of a draft. "Eggs seen" means at least one frame with
 * eggs; whatever was not checked is left out.
 */
export function toObservations(draft: RoundDraft): InspectionInput['observations'] {
  const { queenSeen, eggs, queenCells } = draft;
  return {
    queenSeen,
    ...(eggs === null ? {} : { eggsFrames: eggs ? 1 : 0 }),
    ...(queenCells === null ? {} : { swarmCells: queenCells }),
    ...(queenCells === false ? { queenCells: 0 } : {}),
    cappedBroodFrames: draft.broodFrames,
    honeyFrames: draft.storesFrames,
    additionalObservations: [draft.calm ? 'calm' : 'defensive'],
  };
}

/** Index of the next hive still to do after from, wrapping around; null when none is left. */
export function nextOpenIndex(hives: RoundHive[], from: number, isClosed: (hive: RoundHive) => boolean): number | null {
  for (let step = 1; step < hives.length; step++) {
    const index = (from + step) % hives.length;
    if (!isClosed(hives[index]!)) return index;
  }
  return null;
}

export const sameDraft = (a: RoundDraft, b: RoundDraft) => JSON.stringify(a) === JSON.stringify(b);
