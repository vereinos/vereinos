// Recording a planned inspection starts from the last completed one of the
// hive, like the columns of a paper hive card: only what is carried on
// from one inspection to the next. Brood, the findings of the day (queen
// seen, cells, behaviour, varroa), reminders, notes, actions and weather
// stay empty: carried on they would state what nobody saw, hide the
// warning "weisellos?" of the score or book feedings and treatments twice.
import type { Inspection, Observations } from '@/types';

/** What changes slowly between two inspections and is counted anew anyway. */
export const CARRIED = ['totalFrames', 'strength', 'honeyStores', 'pollenStores', 'honeyFrames', 'pollenFrames'] as const;
export type CarriedField = (typeof CARRIED)[number];
export type Carried = Pick<Observations, CarriedField>;

/** Older inspections do not help: values of autumn say nothing in spring. */
export const PREFILL_DAYS = 90;
const DAY_MS = 24 * 60 * 60 * 1000;

/**
 * The newest completed inspection before now and at most PREFILL_DAYS
 * old, never excludeId (the plan that is recorded).
 */
export function lastCompleted<T extends Pick<Inspection, 'id' | 'date' | 'status'>>(
  list: readonly T[],
  excludeId: string,
  now: Date = new Date(),
): T | undefined {
  const until = now.getTime();
  const since = until - PREFILL_DAYS * DAY_MS;
  let best: T | undefined;
  for (const i of list) {
    if (i.id === excludeId || i.status !== 'COMPLETED') continue;
    const at = Date.parse(i.date);
    if (!(at <= until && at >= since)) continue;
    if (!best || at > Date.parse(best.date)) best = i;
  }
  return best;
}

/** Exactly the carried fields of an inspection; what it did not record stays null. */
export function carriedObservations(ins: Pick<Inspection, 'observations'>): Carried {
  const o = ins.observations as Partial<Observations> | undefined;
  return Object.fromEntries(CARRIED.map((k) => [k, o?.[k] ?? null])) as Carried;
}

/** Whether any carried field holds a value. */
export const hasCarried = (c: Partial<Carried> | undefined) => c !== undefined && CARRIED.some((k) => c[k] != null);
