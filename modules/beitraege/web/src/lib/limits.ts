import { MAX_CENTS } from './money';
import { parsePeriod, PARTS } from './period';

// The bounds the server checks (modules/beitraege/internal/store/validate.go
// and charges.go), so a field can say them and refuse before sending.

/** The earliest day of a payment, a refund or a due day (store.minDate). */
export const MIN_DAY = '2000-01-01';

/** The longest note of a payment, in characters (store.MaxNoteLen). */
export const MAX_NOTE = 200;

/** Bounds of an amount in cents: payments, offsets and refunds from 1, a correction from 0. */
export const AMOUNT = { min: 1, max: MAX_CENTS } as const;
export const CORRECTION_AMOUNT = { min: 0, max: MAX_CENTS } as const;

export interface DayBounds {
  min: string;
  max: string;
}

const DAY = /^(\d{4})-(\d{2})-(\d{2})$/;

/** Whether s is a real calendar day YYYY-MM-DD. */
export function isDay(s: string): boolean {
  const m = DAY.exec(s);
  if (!m) return false;
  const [y, mo, d] = [Number(m[1]), Number(m[2]), Number(m[3])];
  const date = new Date(Date.UTC(y, mo - 1, d));
  return date.getUTCFullYear() === y && date.getUTCMonth() === mo - 1 && date.getUTCDate() === d;
}

function format(date: Date): string {
  return date.toISOString().slice(0, 10);
}

/** day plus years, with Go's AddDate: 29 February plus one year is 1 March. */
export function addYears(day: string, years: number): string {
  const [y, m, d] = day.split('-').map(Number) as [number, number, number];
  const date = new Date(Date.UTC(2000, m - 1, d));
  date.setUTCFullYear(y + years, m - 1, d);
  return format(date);
}

/** The last day of a period (2027, 2027-H1, 2027-Q2, 2027-03); null for anything else. */
export function periodEnd(period: string): string | null {
  const p = parsePeriod(period);
  if (!p) return null;
  const months = 12 / PARTS[p.kind];
  const date = new Date(Date.UTC(2000, 0, 1));
  // Day 0 of the month after the period is its last day.
  date.setUTCFullYear(p.year, (p.part - 1) * months + months, 0);
  return format(date);
}

/** Paid on of a payment or a refund: from 2000-01-01 to a year after today (store.validPaidOn). */
export function paidOnBounds(today: string): DayBounds {
  return { min: MIN_DAY, max: addYears(today, 1) };
}

/** Due day of a correction: from 2000-01-01 to two years after the end of the period (store.validDueOn). */
export function dueOnBounds(period: string): DayBounds | null {
  const end = periodEnd(period);
  return end ? { min: MIN_DAY, max: addYears(end, 2) } : null;
}

export function inDays(day: string, b: DayBounds): boolean {
  return isDay(day) && day >= b.min && day <= b.max;
}

export function inAmount(cents: number | null, b: { min: number; max: number }): cents is number {
  return cents !== null && cents >= b.min && cents <= b.max;
}

/** A note the server takes: at most MAX_NOTE characters, no control or format characters (store.validNote). */
export function validNote(note: string): boolean {
  return [...note].length <= MAX_NOTE && !/[\p{Cc}\p{Cf}]/u.test(note);
}

// Mandates (store.NewMandate.Validate, store.ValidMembers) and collections
// (store.collectionDate).

/** The longest name of an account holder, in characters (store.MaxHolderNameLen). */
export const HOLDER_NAME_MAX = 70;

/** How many members one mandate pays for (store.MaxMandateMembers). */
export const MANDATE_MEMBERS = { min: 1, max: 20 } as const;

/** A name of an account holder the server takes: 1 to 70 characters, not only spaces, no control or format characters (store.validText). */
export function validHolderName(name: string): boolean {
  return name.trim() !== '' && [...name].length <= HOLDER_NAME_MAX && !/[\p{Cc}\p{Cf}]/u.test(name);
}

/** The day a mandate was signed: from 2000-01-01 to today. */
export function signedOnBounds(today: string): DayBounds {
  return { min: MIN_DAY, max: today };
}

/** The day of a revocation: from the signature to today. */
export function revokeBounds(signedOn: string, today: string): DayBounds {
  return { min: signedOn, max: today };
}

/** The day of a collection: from the earliest day to a year after today; whether it is a bank day only the server knows. */
export function collectionBounds(earliest: string, today: string): DayBounds {
  return { min: earliest, max: addYears(today, 1) };
}

// Returns (store.ReturnInput.Validate, store.MaxReturnFeeCents).

/** The bank fee of a return, in cents: 0,01 € to 50,00 € (store.MaxReturnFeeCents, Prüfpunkt R8). */
export const MaxReturnFeeCents = 5000;
export const RETURN_FEE = { min: 1, max: MaxReturnFeeCents } as const;

/** The day of a return: from the day of the collection to today; whether it lies within 13 months only the server says (return_too_late). */
export function returnBounds(collected: string, today: string): DayBounds {
  return { min: collected, max: today };
}
