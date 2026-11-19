// The figures of a varroa count, as store.VarroaValue of the module with
// the same cases (lib/varroa.test.ts, store/varroa_test.go): mites per day
// of a natural fall, mites per 10 g of bees of a sample. 10 g are about 100
// bees, so the latter is about the infestation in percent.
import type { QueueEntry } from './queue';
import type { VarroaCount, VarroaCountInput, VarroaMethod, VarroaThresholds } from '@/types/varroa';

export function varroaValue(method: VarroaMethod, mites: number, days: number, beeGrams: number): number | null {
  if (method === 'NATURAL_FALL') return days >= 1 ? mites / days : null;
  return beeGrams >= 1 ? (mites * 10) / beeGrams : null;
}

const pad = (n: number) => String(n).padStart(2, '0');

/** The local day of d as yyyy-mm-dd. */
export function dayOf(d: Date): string {
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}`;
}

/** day (yyyy-mm-dd) moved by n days. */
export function addDays(day: string, n: number): string {
  const [y, m, d] = day.split('-').map(Number);
  return dayOf(new Date(y!, m! - 1, d! + n));
}

/** Whole days from one day to another. */
export function daysBetween(from: string, to: string): number {
  return Math.round((Date.parse(`${to}T00:00:00Z`) - Date.parse(`${from}T00:00:00Z`)) / 86_400_000);
}

/** The month (1–12) of a day. */
export const monthOf = (day: string) => Number(day.slice(5, 7));

/** The threshold of the keeper for a method in the month of day; null without one. */
export function thresholdFor(thresholds: VarroaThresholds | undefined, method: VarroaMethod, day: string): number | null | undefined {
  if (!thresholds) return undefined;
  const m = thresholds.months.find((x) => x.month === monthOf(day));
  if (!m) return null;
  return method === 'NATURAL_FALL' ? m.fallPerDay : m.per10g;
}

/** A count that waits in the offline queue, as the list shows it. */
export type ShownCount = VarroaCount & { unsent?: boolean };

/** The count a waiting varroaCount.create makes. */
export function unsentCount(e: Pick<QueueEntry, 'body' | 'createdAt'>): ShownCount {
  const b = e.body as unknown as VarroaCountInput;
  const days = b.boardInsertedAt ? daysBetween(b.boardInsertedAt, b.date) : null;
  return {
    id: b.id,
    hiveId: b.hiveId,
    apiaryId: '',
    method: b.method,
    date: b.date,
    boardInsertedAt: b.boardInsertedAt ?? null,
    days,
    mites: b.mites,
    beeGrams: b.beeGrams ?? null,
    value: varroaValue(b.method, b.mites, days ?? 0, b.beeGrams ?? 0),
    note: b.note ?? null,
    createdAt: e.createdAt,
    updatedAt: e.createdAt,
    createdByUserName: null,
    canDelete: false,
    unsent: true,
  };
}

/**
 * The counts of a hive: those of the module and those waiting on the
 * device for it, each once, newest first.
 */
export function mergeCounts(stored: readonly VarroaCount[], entries: readonly QueueEntry[], hiveId: string): ShownCount[] {
  const ids = new Set(stored.map((c) => c.id));
  const waiting = entries
    .filter((e) => e.kind === 'varroaCount.create' && e.body.hiveId === hiveId && !ids.has(String(e.body.id)))
    .map(unsentCount);
  return [...waiting, ...stored].sort((a, b) => b.date.localeCompare(a.date) || b.createdAt.localeCompare(a.createdAt));
}

const REVIEW_KEY = 'imkerei.varroa-review';

function storage(): Storage | null {
  try {
    return window.localStorage ?? null;
  } catch {
    return null;
  }
}

/**
 * Whether "Jetzt nicht" put the hint "Vorgaben bitte prüfen" away on this
 * device: the overview leaves it out, the page stays in the menu. Only a
 * convenience of the device; saving the thresholds ends the hint for good.
 */
export function reviewDismissed(): boolean {
  try {
    return storage()?.getItem(REVIEW_KEY) === 'dismissed';
  } catch {
    return false;
  }
}

export function dismissReview(dismissed = true): void {
  try {
    if (dismissed) storage()?.setItem(REVIEW_KEY, 'dismissed');
    else storage()?.removeItem(REVIEW_KEY);
  } catch {
    // Without storage the hint comes back, as after "Später".
  }
}

/** A threshold as typed: empty is none, a point or a comma, 0 to 1000; undefined when it is no such number. */
export function parseThreshold(v: string): number | null | undefined {
  const s = v.trim();
  if (s === '') return null;
  if (!/^\d+(?:[.,]\d+)?$/.test(s)) return undefined;
  const n = Number(s.replace(',', '.'));
  return n <= 1000 ? n : undefined;
}
