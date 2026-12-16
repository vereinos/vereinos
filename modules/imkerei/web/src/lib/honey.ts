// Pure helpers of the honey pages: which harvests may go into a lot, the
// preview of a filling, the label page of the server, the dismissed
// introduction and the words of a failed call. The server checks all of
// it again; nothing here decides.
import { ApiError } from '@/lib/api';
import { toKg } from '@/lib/harvests';
import {
  type ApiaryRole,
  BEST_BEFORE_YEARS,
  type ContainerKind,
  type HarvestListItem,
  type JarType,
  LABEL_FORMATS,
  type LabelFormat,
  LOT_NUMBER_PATTERN,
  MAX_HONEY_LOT_NUMBER,
  type StockItem,
  type WaterRating,
} from '@/types';

/**
 * The harvests a new lot may take: completed, in no lot, at an apiary of
 * one's own (role OWNER), newest first as the list has them.
 */
export function lotCandidates(harvests: readonly HarvestListItem[], roleOf: (apiaryId: string) => ApiaryRole | undefined): HarvestListItem[] {
  return harvests.filter((h) => h.status === 'COMPLETED' && !h.inLot && roleOf(h.apiaryId) === 'OWNER');
}

/** The honey of these harvests in kg, rounded to grams; harvests without a weight count nothing. */
export function harvestsKg(harvests: readonly Pick<HarvestListItem, 'totalWeight' | 'totalWeightUnit'>[]): number {
  const kg = harvests.reduce((sum, h) => sum + (toKg(h.totalWeight ?? 0, h.totalWeightUnit) ?? 0), 0);
  return Math.round(kg * 1000) / 1000;
}

/**
 * The rating of a water content before it is saved, as RateWaterContent of
 * the module (Honigverordnung 20 %, heather 23 %; DIB quality jar 18 %,
 * heather 21.4 %): only a hint while typing, the saved lot carries the
 * rating of the server.
 */
export function rateWater(percent: number | null, honeyType: string): WaterRating | null {
  if (percent === null) return null;
  const heather = /heide|heather/i.test(honeyType);
  if (percent > (heather ? 23 : 20)) return 'aboveLimit';
  if (percent > (heather ? 21.4 : 18)) return 'aboveQualityMark';
  return 'ok';
}

/** A lot number the server takes: 1 to 40 characters, letters or digits first. */
export function validLotNumber(text: string): boolean {
  const v = text.trim();
  return [...v].length >= 1 && [...v].length <= MAX_HONEY_LOT_NUMBER && LOT_NUMBER_PATTERN.test(v);
}

/** A fill weight for people: below 1000 g in g, else in kg with at most 3 decimals ("2,5 kg"). */
export function formatFillWeight(g: number, lang: string): string {
  if (g < 1000) return `${new Intl.NumberFormat(lang, { maximumFractionDigits: 0 }).format(g)} g`;
  return `${new Intl.NumberFormat(lang, { maximumFractionDigits: 3, useGrouping: false }).format(g / 1000)} kg`;
}

/** The default best-before day of a filling on day (yyyy-mm-dd): two years later. */
export function defaultBestBefore(day: string): string {
  const [y, m, d] = day.split('-').map(Number) as [number, number, number];
  const date = new Date(Date.UTC(y + BEST_BEFORE_YEARS, m - 1, d));
  return date.toISOString().slice(0, 10);
}

export interface PreviewLine {
  jarTypeId: string;
  jarCount: number;
}

export interface PartBooking {
  itemId: string;
  name: string;
  unit: string;
  needed: number;
  /** The stock now; null for an item that is not (any more) in the own stock. */
  available: number | null;
  /** Not enough in stock: a warning, the filling goes anyway. */
  short: boolean;
}

/**
 * What a filling takes from the stock: the parts of the jar types times
 * the jars, summed per item, against the stock of the item. Archived parts
 * are skipped, as the server skips them.
 */
export function fillingPreview(lines: readonly PreviewLine[], jarTypes: readonly JarType[], items: readonly StockItem[]): PartBooking[] {
  const out = new Map<string, PartBooking>();
  for (const line of lines) {
    const jt = jarTypes.find((j) => j.id === line.jarTypeId);
    if (!jt || !(line.jarCount > 0)) continue;
    for (const part of jt.components) {
      if (part.itemArchived) continue;
      const item = items.find((i) => i.id === part.itemId);
      const b = out.get(part.itemId) ?? {
        itemId: part.itemId,
        name: part.itemName,
        unit: part.unit,
        needed: 0,
        available: item ? item.quantity : null,
        short: false,
      };
      b.needed += part.quantity * line.jarCount;
      out.set(part.itemId, b);
    }
  }
  return [...out.values()].map((b) => ({ ...b, short: b.available === null || b.needed > b.available + 1e-9 }));
}

/** The honey the lines take, in kg. */
export function fillingKg(lines: readonly PreviewLine[], jarTypes: readonly JarType[]): number {
  let g = 0;
  for (const line of lines) {
    const jt = jarTypes.find((j) => j.id === line.jarTypeId);
    if (jt && line.jarCount > 0) g += jt.fillWeightG * line.jarCount;
  }
  return g / 1000;
}

const FORMAT_KEY = 'imkerei.honey-label-format';
const INTRO_KEY = 'imkerei.honey-intro';

function storage(): Storage | null {
  try {
    return window.localStorage ?? null;
  } catch {
    return null;
  }
}

const isFormat = (v: string | null): v is LabelFormat => LABEL_FORMATS.some((f) => f.id === v);

/** The label sheet chosen last on this device, else the first one. Only a convenience: no person, no data. */
export function storedLabelFormat(): LabelFormat {
  try {
    const v = storage()?.getItem(FORMAT_KEY) ?? null;
    return isFormat(v) ? v : LABEL_FORMATS[0].id;
  } catch {
    return LABEL_FORMATS[0].id;
  }
}

/** Kinds of container whose labels default to the large sheet. */
const LARGE_LABEL_KINDS: readonly ContainerKind[] = ['bucket', 'hobbock'];

/** The label sheet a filling into a container of kind starts with: large for buckets and hobbocks, else the last one chosen. */
export function defaultLabelFormat(kind: ContainerKind | undefined): LabelFormat {
  return kind !== undefined && LARGE_LABEL_KINDS.includes(kind) ? '105x74' : storedLabelFormat();
}

export function storeLabelFormat(format: LabelFormat): void {
  try {
    storage()?.setItem(FORMAT_KEY, format);
  } catch {
    // Only a convenience.
  }
}

/** Whether "Jetzt nicht" put the introduction of the honey page away for good on this device. */
export function introDismissed(): boolean {
  try {
    return storage()?.getItem(INTRO_KEY) === 'dismissed';
  } catch {
    return false;
  }
}

export function dismissIntro(): void {
  try {
    storage()?.setItem(INTRO_KEY, 'dismissed');
  } catch {
    // Without storage it comes back on the next visit, as after "Später".
  }
}

export interface LabelOptions {
  filling: string;
  format: LabelFormat;
  count: number;
  skip: number;
  origin: string;
  extra: string;
}

/** The label page of the server; origin and extra line only in the URL, never stored. */
export function labelsUrl(lotId: string, o: LabelOptions): string {
  const q = new URLSearchParams({
    filling: o.filling,
    format: o.format,
    count: String(o.count),
    skip: String(o.skip),
    origin: o.origin.trim(),
  });
  if (o.extra.trim() !== '') q.set('extra', o.extra.trim());
  return `/api/honey/lots/${encodeURIComponent(lotId)}/labels?${q.toString()}`;
}

export const traceUrl = (lotId: string, kind: 'print' | 'csv') => `/api/honey/lots/${encodeURIComponent(lotId)}/trace/${kind}`;

/** Characters the server refuses in a line of a label: control and bidi characters. */
const REFUSED = /[\u0000-\u001f\u007f-\u009f\u200e\u200f\u202a-\u202e\u2066-\u2069]/u;

export function labelTextOk(text: string, max: number): boolean {
  return [...text.trim()].length <= max && !REFUSED.test(text);
}

const messageOf = (body: unknown) =>
  typeof body === 'object' && body !== null && typeof (body as { message?: unknown }).message === 'string'
    ? (body as { message: string }).message
    : '';

/** The known answers of the server, by their fixed message (never shown). */
const KNOWN: Record<string, string> = {
  'Harvests must be completed, from your own apiaries and in no other lot': 'honey.error.harvests',
  'A lot with this number already exists': 'honey.error.lotNumberTaken',
  'The lot number cannot be changed once jars were filled': 'honey.error.lotNumberFixed',
  'The honey type cannot be changed once jars were filled': 'honey.error.honeyTypeFixed',
  'The quantity is less than the honey already filled into jars': 'honey.error.quantity',
  'Jars were filled from this lot; close it instead of deleting it': 'honey.error.lotFilled',
  'The lot is closed': 'honey.error.closed',
  'Unknown or archived container': 'honey.error.jarType',
  'Not enough honey left in the lot': 'honey.error.notEnough',
  'Jars of this filling are no longer in stock': 'honey.error.fillingOutOfStock',
  'A container with this name already exists': 'honey.error.jarTypeTaken',
  'The fill weight cannot be changed once honey was filled into the container': 'honey.error.fillWeightFixed',
  'Honey was filled into this container; archive it instead of deleting it': 'honey.error.jarTypeUsed',
  withdrawal_unconfirmed: 'honey.error.unconfirmed',
};

/** Why a honey call failed, as an i18n key: a fixed text for each known answer, else by status. */
export function honeyErrorKey(error: unknown): string {
  const status = error instanceof ApiError ? error.status : 500;
  const known = error instanceof ApiError ? KNOWN[messageOf(error.body)] : undefined;
  if (known) return known;
  if (status === 400) return 'honey.error.invalid';
  return (
    { 0: 'honey.error.offline', 403: 'honey.error.forbidden', 404: 'honey.error.notFound', 409: 'honey.error.conflict' }[status] ??
    'honey.error.save'
  );
}
