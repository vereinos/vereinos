// The day boundary of planned inspections is the calendar day of the
// device, not of the server: the server counts in UTC (markOverdue,
// due-today), which between local and UTC midnight still shows yesterday.
import { DEFAULT_FREQUENCY_DAYS, type Hive } from '@/types';
import { localDay } from './format';

export type DueBucket = 'overdue' | 'today' | 'upcoming';

const dayOf = (at: string | Date) => localDay(typeof at === 'string' ? at : at.toISOString());

/** The local day of now as yyyy-mm-dd. */
export function today(now: Date = new Date()): string {
  return dayOf(now);
}

/** Before, on or after the local day of now, whatever status the server gives. */
export function dueBucket(iso: string, now: Date = new Date()): DueBucket {
  const day = dayOf(iso);
  const t = today(now);
  return day < t ? 'overdue' : day === t ? 'today' : 'upcoming';
}

/** 23:59:59.999 of the local day of now, as an ISO instant. */
export function endOfLocalDay(now: Date = new Date()): string {
  const d = new Date(now);
  d.setHours(23, 59, 59, 999);
  return d.toISOString();
}

/** The local day n days after day (yyyy-mm-dd), across summer time too. */
export function addDays(day: string, n: number): string {
  const [y = 0, m = 1, d = 1] = day.split('-').map(Number);
  return dayOf(new Date(y, m - 1, d + n, 12));
}

/** Every how many days the hive is inspected; without settings as the server's default. */
export function frequencyOf(hive: Hive): number {
  return hive.settings?.inspection?.frequencyDays ?? DEFAULT_FREQUENCY_DAYS;
}

/** The day of the next inspection after one on day: day plus the frequency, never before today. */
export function nextDay(day: string, frequencyDays: number, now: Date = new Date()): string {
  const next = addDays(day, frequencyDays);
  const t = today(now);
  return next < t ? t : next;
}

/**
 * The suggested day of the next inspection: the last one plus the
 * frequency. Without a last inspection, or when that day has passed, today.
 */
export function suggestDay(hive: Hive, now: Date = new Date()): string {
  const t = today(now);
  if (!hive.lastInspectionDate) return t;
  const next = addDays(dayOf(hive.lastInspectionDate), frequencyOf(hive));
  return next < t ? t : next;
}
