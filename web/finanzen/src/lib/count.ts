import { type Account, type Area, type CashMode, type Category, type CountInput, type CountPreview, isArea } from '@/types';
import { lineArea } from './booking';

/** The 15 euro denominations in cents, highest first (store.Denominations). */
export const DENOMINATIONS = [50000, 20000, 10000, 5000, 2000, 1000, 500, 200, 100, 50, 20, 10, 5, 2, 1] as const;
/** The most pieces of one denomination a count takes; so a total stays below MAX_CENTS (1e6 × 888,88 €). */
export const MAX_PIECES = 1_000_000;
/** The longest reason of a cash difference. */
export const MAX_REASON = 140;

/** The pieces per denomination as typed, by cents ("50000": "2"); a missing key is none. */
export type Pieces = Readonly<Record<string, string>>;

/** Pieces as typed in whole numbers: '' is 0, anything but the digits of 0 to MAX_PIECES is null. */
export function parsePieces(text: string): number | null {
  const s = text.trim();
  if (s === '') return 0;
  if (!/^\d{1,7}$/.test(s)) return null;
  const n = Number(s);
  return n <= MAX_PIECES ? n : null;
}

/** The denominations whose pieces do not parse. */
export function invalidPieces(p: Pieces): number[] {
  return DENOMINATIONS.filter((d) => parsePieces(p[String(d)] ?? '') === null);
}

/** The sum of one denomination in cents; 0 while it does not parse. */
export function rowTotal(p: Pieces, d: number): number {
  return (parsePieces(p[String(d)] ?? '') ?? 0) * d;
}

/** What was counted, in whole cents (integers only, no floating point). */
export function countTotal(p: Pieces): number {
  return DENOMINATIONS.reduce((sum, d) => sum + rowTotal(p, d), 0);
}

/**
 * What a count books by mode and difference (store.SaveCount): an open
 * till books the takings when more is there, nothing when it fits, and
 * refuses less; a ledger books a difference either way, with a reason.
 */
export type CountRule = { kind: 'none' } | { kind: 'takings' } | { kind: 'difference'; direction: 'IN' | 'OUT' } | { kind: 'negative' };

export function countRule(mode: CashMode, diff: number): CountRule {
  if (diff === 0) return { kind: 'none' };
  if (mode === 'OPEN_TILL') return diff > 0 ? { kind: 'takings' } : { kind: 'negative' };
  return { kind: 'difference', direction: diff > 0 ? 'IN' : 'OUT' };
}

/** The direction the category of the line must fit, null without a line. */
export function ruleDirection(rule: CountRule): 'IN' | 'OUT' | null {
  if (rule.kind === 'takings') return 'IN';
  if (rule.kind === 'difference') return rule.direction;
  return null;
}

/** The key of the category suggested for the line of a mode. */
export function suggestedKey(mode: CashMode): string {
  return mode === 'OPEN_TILL' ? 'bar_sales' : 'cash_difference';
}

/** The categories one may choose for the line: active, of the direction or both. */
export function offeredCategories(categories: readonly Category[], direction: 'IN' | 'OUT' | null): Category[] {
  if (direction === null) return [];
  return categories.filter((c) => c.active && (c.direction === direction || c.direction === 'BOTH'));
}

/** The form of a count besides the pieces: categoryId and area '' / null until chosen by hand. */
export interface CountForm {
  pieces: Pieces;
  categoryId: string;
  area: Area | null;
  reason: string;
}

export function emptyCount(): CountForm {
  return { pieces: {}, categoryId: '', area: null, reason: '' };
}

/**
 * The category of the line: the one chosen by hand if it is offered,
 * else the suggestion of the mode if offered, else none.
 */
export function lineCategory(f: CountForm, offered: readonly Category[], mode: CashMode): Category | undefined {
  return offered.find((c) => c.id === f.categoryId) ?? offered.find((c) => c.key === suggestedKey(mode));
}

/** The area of the line as when booking: by hand, else of the category, else of the account. */
export function countArea(f: CountForm, category: Category | undefined, account: Account | undefined): Area | '' {
  const cats = new Map(category ? [[category.id, category]] : []);
  return lineArea({ area: f.area, categoryId: category?.id ?? '' }, cats, account);
}

/** The problems of a count as i18n keys. */
export interface CountErrors {
  pieces?: string;
  category?: string;
  area?: string;
  reason?: string;
  blocked?: string;
}

export function hasCountErrors(e: CountErrors): boolean {
  return !!(e.pieces || e.category || e.area || e.reason || e.blocked);
}

// The server refuses control and format characters in a reason, line breaks too.
const UNSAFE = /[\p{Cc}\p{Cf}]/u;

/** Checks a count as the server would, before anything is sent. */
export function validateCount(f: CountForm, preview: CountPreview, offered: readonly Category[], account: Account | undefined): CountErrors {
  const errors: CountErrors = {};
  if (invalidPieces(f.pieces).length > 0) {
    errors.pieces = 'count.piecesInvalid';
    return errors;
  }
  const rule = countRule(preview.mode, countTotal(f.pieces) - preview.book_cents);
  if (rule.kind === 'negative') errors.blocked = 'count.negative';
  if (rule.kind === 'takings' || rule.kind === 'difference') {
    const category = lineCategory(f, offered, preview.mode);
    if (!category) errors.category = 'form.categoryMissing';
    if (!countArea(f, category, account)) errors.area = 'form.areaMissing';
  }
  if (rule.kind === 'difference') {
    const reason = f.reason.trim();
    if (!reason) errors.reason = 'count.reasonMissing';
    else if (UNSAFE.test(reason)) errors.reason = 'count.reasonInvalid';
    else if ([...reason].length > MAX_REASON) errors.reason = 'count.reasonLong';
  }
  return errors;
}

/**
 * The body of POST /api/accounts/{id}/counts of a valid form: the pieces
 * above 0, the balance of the preview it was counted against and, when
 * the count books, one line of the difference (and the reason of a
 * ledger). Throws on a form validateCount would refuse.
 */
export function countBody(f: CountForm, preview: CountPreview, offered: readonly Category[], account: Account | undefined): CountInput {
  const denominations: Record<string, number> = {};
  for (const d of DENOMINATIONS) {
    const n = parsePieces(f.pieces[String(d)] ?? '');
    if (n === null) throw new Error(`countBody: pieces of ${d} do not parse`);
    if (n > 0) denominations[String(d)] = n;
  }
  const diff = countTotal(f.pieces) - preview.book_cents;
  const body: CountInput = { counted_on: preview.day, denominations, book_cents: preview.book_cents };
  const rule = countRule(preview.mode, diff);
  if (rule.kind === 'negative') throw new Error('countBody: an open till below its balance');
  if (rule.kind === 'none') return body;
  const category = lineCategory(f, offered, preview.mode);
  const area = countArea(f, category, account);
  if (!category || !isArea(area)) throw new Error('countBody: the line lacks category or area');
  body.lines = [{ area, category_id: category.id, cost_center_id: null, amount_cents: Math.abs(diff) }];
  if (rule.kind === 'difference') body.reason = f.reason.trim();
  return body;
}

/** Why a day cannot be counted: in the future or before the last count of the account. */
export function dayError(day: string, today: string, lastCounted: string | null): string | undefined {
  if (!/^\d{4}-\d{2}-\d{2}$/.test(day)) return 'form.dayInvalid';
  if (day > today) return 'form.dayFuture';
  if (lastCounted && day < lastCounted) return 'count.dayBeforeLast';
  return undefined;
}

// Counts in progress, by account, while the app stays loaded: whoever books
// a missing expense on the way comes back to the pieces. Memory only, so a
// reload or another device starts afresh and nothing lands in the browser.
const drafts = new Map<string, CountForm>();
let draftDay: string | null = null;

export function keptCount(account: string): CountForm | undefined {
  return drafts.get(account);
}

export function keepCount(account: string, f: CountForm) {
  drafts.set(account, f);
}

export function keptDay(): string | null {
  return draftDay;
}

export function keepDay(day: string | null) {
  draftDay = day;
}

/** Forgets the count of an account once saved, or every count (tests). */
export function forgetCount(account?: string) {
  if (account === undefined) drafts.clear();
  else drafts.delete(account);
  draftDay = null;
}
