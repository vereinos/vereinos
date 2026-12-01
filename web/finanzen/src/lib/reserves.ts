import { isDay } from './format';
import { withoutGrouping } from './money';
import { parseOpening } from './setup';
import {
  BUDGET_BODIES,
  type BudgetBody,
  HINT_CODES,
  type ReserveInput,
  type ReserveInYear,
  type ReserveKind,
  type ReserveMoveInput,
  type ReserveMoveKind,
} from '@/types';

// The limits of the server (store/reserves.go); it stays the judge.
export const MAX_NAME = 80;
export const MAX_PURPOSE = 500;
export const MAX_REF = 200;
export const MAX_REASON = 200;
export const FIRST_PLANNED_YEAR = 2000;
export const LAST_PLANNED_YEAR = 2100;

/** Characters as the server counts them: runes of the trimmed text. */
export const chars = (s: string) => [...s.trim()].length;

/** The year /reserves shows: the asked one if it is a fiscal year, else this year if it is one, else the youngest; null without years. */
export function reserveYear(years: readonly { year: number }[], asked: number | null, thisYear: number): number | null {
  if (asked !== null && years.some((y) => y.year === asked)) return asked;
  if (years.some((y) => y.year === thisYear)) return thisYear;
  return years.length > 0 ? Math.max(...years.map((y) => y.year)) : null;
}

/** The reserves by kind in the order of the server, which sorts by kind already. */
export function byKind(list: readonly ReserveInYear[]): { kind: ReserveKind; reserves: ReserveInYear[] }[] {
  const out: { kind: ReserveKind; reserves: ReserveInYear[] }[] = [];
  for (const r of list) {
    const last = out.at(-1);
    if (last?.kind === r.kind) last.reserves.push(r);
    else out.push({ kind: r.kind, reserves: [r] });
  }
  return out;
}

/** The i18n key of a hint; a code the UI does not know gets the general text that names it. */
export function hintKey(code: string): string {
  return (HINT_CODES as readonly string[]).includes(code) ? `reserves.hint.${code}` : 'reserves.hint.unknown';
}

/** What the dialog "Rücklage anlegen" holds, as typed. */
export interface ReserveForm {
  kind: ReserveKind | '';
  name: string;
  purpose: string;
  planned: string;
}

export type ReserveErrors = Partial<Record<keyof ReserveForm, string>>;

/** Checks a reserve as the server would: a kind, a name of 1–80 characters, a purpose of at most 500, a planned year 2000–2100 or none. */
export function checkReserve(f: ReserveForm): { errors: ReserveErrors } | { input: ReserveInput } {
  const errors: ReserveErrors = {};
  if (!f.kind) errors.kind = 'reserves.create.kindMissing';
  const name = chars(f.name);
  if (name === 0) errors.name = 'reserves.create.nameMissing';
  else if (name > MAX_NAME) errors.name = 'reserves.create.tooLong';
  if (chars(f.purpose) > MAX_PURPOSE) errors.purpose = 'reserves.create.tooLong';
  const planned = f.planned.trim();
  if (planned && (!/^\d{4}$/.test(planned) || Number(planned) < FIRST_PLANNED_YEAR || Number(planned) > LAST_PLANNED_YEAR)) {
    errors.planned = 'reserves.create.plannedInvalid';
  }
  if (Object.keys(errors).length > 0 || !f.kind) return { errors };
  return {
    input: { kind: f.kind, name: f.name.trim(), purpose: f.purpose.trim(), ...(planned ? { planned_year: Number(planned) } : {}) },
  };
}

/** What the dialog of an allocation or a release holds, as typed. */
export interface MoveForm {
  amount: string;
  day: string;
  body: BudgetBody | '';
  ref: string;
  confirmed: boolean;
}

export type MoveErrors = Partial<Record<'amount' | 'day' | 'body' | 'ref', string>>;

/**
 * Checks a move of kind in year as the server would: an amount from 1 cent
 * to 1,000,000,000.00 € (a release at most the state on December 31st
 * shown, closing), a day from January 1st of year to today, a body, a
 * reference of at most 200 characters. The move when all is well.
 */
export function checkMove(
  f: MoveForm,
  kind: ReserveMoveKind,
  year: number,
  today: string,
  closing: number,
  lang: string,
): { errors: MoveErrors } | { input: ReserveMoveInput } {
  const errors: MoveErrors = {};
  let cents = 0;
  const p = parseOpening(withoutGrouping(f.amount, lang), 'BANK');
  if ('error' in p) errors.amount = p.error === 'accounts.form.openingTooLarge' ? 'reserves.move.amountTooLarge' : p.error;
  else if (p.cents <= 0) errors.amount = 'form.amountZero';
  else if (kind === 'RELEASE' && p.cents > closing) errors.amount = 'reserves.move.releaseTooLarge';
  else cents = p.cents;
  if (!isDay(f.day)) errors.day = 'form.dayInvalid';
  else if (f.day < `${year}-01-01`) errors.day = 'reserves.move.dayEarly';
  else if (today && f.day > today) errors.day = 'form.dayFuture';
  if (!f.body || !(BUDGET_BODIES as readonly string[]).includes(f.body)) errors.body = 'budget.adopt.bodyMissing';
  if (chars(f.ref) > MAX_REF) errors.ref = 'reserves.create.tooLong';
  if (Object.keys(errors).length > 0 || !f.body) return { errors };
  const ref = f.ref.trim();
  return {
    input: { confirm: true, year, kind, amount_cents: cents, decided_on: f.day, decided_body: f.body, ...(ref ? { decided_ref: ref } : {}) },
  };
}

/** Checks the reason of a reversal: 1–200 characters; the i18n key of what is wrong, null when it is fine. */
export function reasonError(reason: string): string | null {
  const n = chars(reason);
  if (n === 0) return 'reserves.reverse.reasonMissing';
  if (n > MAX_REASON) return 'reserves.create.tooLong';
  return null;
}

/** The file name of the CSV of the moves of a reserve as printout.ReserveMovesCSVName: the first eight characters of its id, anything outside [0-9a-f-] as "x"; never the name. */
export function reserveMovesCSVName(id: string): string {
  return `ruecklage-${[...id].slice(0, 8).map((c) => (/^[0-9a-f-]$/.test(c) ? c : 'x')).join('')}.csv`;
}
