// Pure helpers of the harvest pages: prefill of the wizard, sums per year
// and apiary, the words of the water content rating and of a failed call.
// The server rates the water content and finds the withdrawal conflicts;
// nothing here computes them again.
import { useSyncExternalStore } from 'react';
import { ApiError } from '@/lib/api';
import {
  type Action,
  type Hive,
  type HarvestListItem,
  MAX_HARVEST_FRAMES,
  MAX_HARVEST_WEIGHT,
  MAX_WATER_CONTENT,
  MIN_WATER_CONTENT,
  type WaterRating,
} from '@/types';

/** A hive as the first two steps of the wizard offer it. */
export interface HarvestPick {
  hiveId: string;
  name: string;
  /** Preselected: the hive has a honey box. */
  picked: boolean;
  /** Frames to take, as the text of the field. */
  frames: string;
}

const honeyBoxes = (h: Pick<Hive, 'boxes'>) => (h.boxes ?? []).filter((b) => b.type === 'HONEY');

/**
 * The active hives of an apiary for a new harvest, by name: those with a
 * honey box are picked, with the frames of their honey boxes (1 to 100),
 * the others start with 1 frame.
 */
export function prefillHives(hives: Pick<Hive, 'id' | 'name' | 'status' | 'boxes'>[]): HarvestPick[] {
  return hives
    .filter((h) => h.status === 'ACTIVE')
    .sort((a, b) => a.name.localeCompare(b.name))
    .map((h) => {
      const honey = honeyBoxes(h);
      const frames = honey.reduce((n, b) => n + b.frameCount, 0);
      return {
        hiveId: h.id,
        name: h.name,
        picked: honey.length > 0,
        frames: String(Math.min(Math.max(frames, 1), MAX_HARVEST_FRAMES)),
      };
    });
}

/** Frames as a whole number from 1 to 100, else null. */
export function framesOf(text: string): number | null {
  const v = text.trim();
  if (!/^\d+$/.test(v)) return null;
  const n = Number(v);
  return n >= 1 && n <= MAX_HARVEST_FRAMES ? n : null;
}

/** A decimal as typed, with comma or point; null when it is none. */
export function parseDecimal(text: string): number | null {
  const v = text.trim().replace(',', '.');
  return /^\d+(\.\d+)?$/.test(v) ? Number(v) : null;
}

/** A total weight the server takes: more than 0, at most 100 000; else null. */
export function weightOf(text: string): number | null {
  const n = parseDecimal(text);
  return n !== null && n > 0 && n <= MAX_HARVEST_WEIGHT ? n : null;
}

/**
 * A water content in percent: 10 to 30 with at most one decimal (step
 * 0.1); null for an empty field (clears it), undefined when invalid.
 */
export function waterOf(text: string): number | null | undefined {
  const v = text.trim();
  if (v === '') return null;
  if (!/^\d+([.,]\d)?$/.test(v)) return undefined;
  const n = Number(v.replace(',', '.'));
  return n >= MIN_WATER_CONTENT && n <= MAX_WATER_CONTENT ? n : undefined;
}

/** An amount in kg from kg or g; null for any other unit, which then counts nothing instead of a wrong number. */
export function toKg(amount: number, unit: string | undefined): number | null {
  if (unit === 'kg') return amount;
  if (unit === 'g') return amount / 1000;
  return null;
}

/** Start and end of a local calendar year as ISO 8601, both inclusive, for startDate and endDate. */
export function yearRange(year: number): { startDate: string; endDate: string } {
  return {
    startDate: new Date(year, 0, 1).toISOString(),
    endDate: new Date(new Date(year + 1, 0, 1).getTime() - 1).toISOString(),
  };
}

const inYear = (iso: string, year: number) => new Date(iso).getFullYear() === year;

export interface ApiaryTotal {
  apiaryId: string;
  /** The weight of the completed harvests in kg. */
  kg: number;
  /** The number of completed harvests. */
  count: number;
}

/**
 * The completed harvests of the local year per apiary: their weight in kg
 * and their number. Drafts and harvests in progress do not count.
 */
export function totalsByApiary(list: HarvestListItem[], year: number): ApiaryTotal[] {
  const out = new Map<string, ApiaryTotal>();
  for (const h of list) {
    if (h.status !== 'COMPLETED' || !inYear(h.date, year)) continue;
    const t = out.get(h.apiaryId) ?? { apiaryId: h.apiaryId, kg: 0, count: 0 };
    t.kg += toKg(h.totalWeight ?? 0, h.totalWeightUnit) ?? 0;
    t.count += 1;
    out.set(h.apiaryId, t);
  }
  return [...out.values()];
}

/** The amount of a HARVEST action, when it has the shape of the server. */
export function harvestAmountOf(a: Pick<Action, 'type' | 'details'>): { amount: number; unit: string } | null {
  const d = a.details;
  if (a.type !== 'HARVEST' || !d || typeof d.amount !== 'number' || typeof d.unit !== 'string') return null;
  return { amount: d.amount, unit: d.unit };
}

/** The honey of a hive in the local year in kg, from its HARVEST actions (kg and g mixed). */
export function hiveYearKg(actions: Pick<Action, 'type' | 'details' | 'date'>[], year: number): number {
  let kg = 0;
  for (const a of actions) {
    const h = harvestAmountOf(a);
    if (h && inYear(a.date, year)) kg += toKg(h.amount, h.unit) ?? 0;
  }
  return kg;
}

/** The i18n key of a water content rating; null without water content. */
export function waterRatingKey(rating: WaterRating | null | undefined): string | null {
  switch (rating) {
    case 'ok':
      return 'harvest.water.ok';
    case 'aboveQualityMark':
      return 'harvest.water.aboveQualityMark';
    case 'aboveLimit':
      return 'harvest.water.aboveLimit';
    default:
      return null;
  }
}

/** The last day a withdrawal period locks: the instant just before until, the start of the first free day. */
export function lastLockedDay(until: string): string {
  return new Date(Date.parse(until) - 1).toISOString();
}

const messageOf = (body: unknown) =>
  typeof body === 'object' && body !== null && typeof (body as { message?: unknown }).message === 'string'
    ? (body as { message: string }).message
    : '';

/**
 * Why a harvest call failed, as an i18n key: a fixed text for each known
 * 400 (by the fixed message of the server, which is never shown), else by
 * status.
 */
export function harvestErrorKey(error: unknown): string {
  const status = error instanceof ApiError ? error.status : 500;
  if (status === 400) {
    const m = messageOf((error as ApiError).body);
    if (m === 'harvestHives: unknown hive') return 'harvest.error.unknownHive';
    if (m.startsWith('Cannot edit completed harvest')) return 'harvest.error.completed';
    if (m.startsWith('Cannot finalize harvest without total weight')) return 'harvest.error.noWeight';
    return 'harvest.error.invalid';
  }
  return (
    { 0: 'harvest.error.offline', 403: 'harvest.error.forbidden', 404: 'harvest.error.notFound', 409: 'harvest.error.conflict' }[status] ??
    'harvest.error.save'
  );
}

// "Jetzt nicht" on the reminder of a begun harvest: only in memory of this
// tab, gone on reload; the draft stays on the server.
const dismissed = new Set<string>();
const listeners = new Set<() => void>();
let version = 0;

function changed() {
  version++;
  for (const l of listeners) l();
}

function subscribe(notify: () => void) {
  listeners.add(notify);
  return () => void listeners.delete(notify);
}

export function dismissHarvestReminder(harvestId: string): void {
  dismissed.add(harvestId);
  changed();
}

/** Forgets every "Jetzt nicht" (tests). */
export function resetHarvestReminders(): void {
  dismissed.clear();
  changed();
}

/** Whether the reminder of this harvest was put away in this tab. */
export function useHarvestReminderDismissed(): (harvestId: string) => boolean {
  useSyncExternalStore(subscribe, () => version);
  return (id) => dismissed.has(id);
}
