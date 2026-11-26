import { type Account, type Area, type BookKind, type Category, type EntryInput, isArea, type LineInput } from '@/types';
import type { BookBody } from './api';
import { isDay } from './format';
import { centsText, MAX_CENTS, parseEuro } from './money';

/** The most lines a booking takes (POST /api/entries). */
export const MAX_LINES = 20;
/** The longest text of a booking. */
export const MAX_TEXT = 140;

/** A line of the form: area is null until chosen by hand, then the suggestion no longer applies. */
export interface FormLine {
  key: number;
  amount: string;
  categoryId: string;
  area: Area | null;
  costCenterId: string;
}

export interface BookForm {
  kind: BookKind;
  accountId: string;
  toAccountId: string;
  bookedOn: string;
  text: string;
  split: boolean;
  /** Without split only the first line counts; a transfer takes its amount. */
  lines: FormLine[];
}

let nextKey = 0;

export function emptyLine(): FormLine {
  return { key: ++nextKey, amount: '', categoryId: '', area: null, costCenterId: '' };
}

export function emptyForm(accountId: string, today: string, kind: BookKind = 'IN'): BookForm {
  return { kind, accountId, toAccountId: '', bookedOn: today, text: '', split: false, lines: [emptyLine()] };
}

/** The lines that count: all when split, else the first. */
export function activeLines(f: BookForm): FormLine[] {
  return f.split ? f.lines : f.lines.slice(0, 1);
}

/** Whether a category fits the kind of the booking: its direction or both. */
export function fits(c: Category, kind: BookKind): boolean {
  return kind !== 'TRANSFER' && (c.direction === kind || c.direction === 'BOTH');
}

/**
 * The area of a line: the one chosen by hand, else the suggestion of its
 * category, else that of the account, else none.
 */
export function lineArea(line: Pick<FormLine, 'area' | 'categoryId'>, categories: ReadonlyMap<string, Category>, account: Account | undefined): Area | '' {
  return line.area ?? categories.get(line.categoryId)?.default_area ?? account?.default_area ?? '';
}

export interface LineErrors {
  amount?: string;
  category?: string;
  area?: string;
}

/** The problems of a form as i18n keys (with values where a text needs them). */
export interface FormErrors {
  bookedOn?: string;
  text?: string;
  toAccount?: string;
  total?: string;
  lines: LineErrors[];
}

export function hasErrors(e: FormErrors): boolean {
  return !!(e.bookedOn || e.text || e.toAccount || e.total || e.lines.some((l) => l.amount || l.category || l.area));
}

function amountError(text: string): string | undefined {
  if (!text.trim()) return 'form.amountMissing';
  const cents = parseEuro(text);
  if (cents === null) return 'form.amountInvalid';
  if (cents === 0) return 'form.amountZero';
  return undefined;
}

/** Checks the form as the server would, before anything is sent. */
export function validate(f: BookForm, today: string, categories: ReadonlyMap<string, Category>, account: Account | undefined): FormErrors {
  const errors: FormErrors = { lines: [] };
  if (!isDay(f.bookedOn)) errors.bookedOn = 'form.dayInvalid';
  else if (f.bookedOn > today) errors.bookedOn = 'form.dayFuture';
  const text = f.text.trim();
  if (!text) errors.text = 'form.textMissing';
  else if (text.length > MAX_TEXT) errors.text = 'form.textLong';
  const lines = activeLines(f);
  if (f.kind === 'TRANSFER') {
    if (!f.toAccountId) errors.toAccount = 'form.toAccountMissing';
    else if (f.toAccountId === f.accountId) errors.toAccount = 'form.toAccountSame';
    errors.lines = [{ amount: amountError(lines[0]!.amount) }];
    return errors;
  }
  errors.lines = lines.map((l) => ({
    amount: amountError(l.amount),
    category: l.categoryId ? undefined : 'form.categoryMissing',
    area: lineArea(l, categories, account) ? undefined : 'form.areaMissing',
  }));
  if (f.split && lines.length > MAX_LINES) errors.total = 'form.tooManyLines';
  else if (total(f) > MAX_CENTS) errors.total = 'form.totalTooLarge';
  return errors;
}

/** The sum of the amounts that parse, in cents. */
export function total(f: BookForm): number {
  return activeLines(f).reduce((sum, l) => sum + (parseEuro(l.amount) ?? 0), 0);
}

/** The body of POST /api/entries of a valid form. */
export function bookBody(f: BookForm, categories: ReadonlyMap<string, Category>, account: Account | undefined, draftId?: string): BookBody {
  const base = { kind: f.kind, account_id: f.accountId, booked_on: f.bookedOn, text: f.text.trim(), ...(draftId ? { draft_id: draftId } : {}) };
  const lines = activeLines(f);
  if (f.kind === 'TRANSFER') return { ...base, to_account_id: f.toAccountId, amount_cents: parseEuro(lines[0]!.amount)! };
  return {
    ...base,
    lines: lines.map((l, i) => {
      const area = lineArea(l, categories, account);
      // validate() lets no line without an area through; sending one anyway would be refused.
      if (!isArea(area)) throw new Error(`bookBody: line ${i + 1} has no area`);
      return { area, category_id: l.categoryId, cost_center_id: l.costCenterId || null, amount_cents: parseEuro(l.amount)! };
    }),
  };
}

/**
 * What a draft keeps of the form, however incomplete: no field is
 * checked, an amount that does not parse is left out.
 */
export function draftPayload(f: BookForm, categories: ReadonlyMap<string, Category>, account: Account | undefined): EntryInput {
  const p: EntryInput = { kind: f.kind, account_id: f.accountId, booked_on: f.bookedOn, text: f.text };
  const lines = activeLines(f);
  if (f.kind === 'TRANSFER') {
    p.to_account_id = f.toAccountId || null;
    const cents = parseEuro(lines[0]!.amount);
    if (cents !== null) p.amount_cents = cents;
    return p;
  }
  p.lines = lines.map((l) => {
    const line: LineInput = { category_id: l.categoryId, cost_center_id: l.costCenterId || null };
    const area = lineArea(l, categories, account);
    if (area) line.area = area;
    const cents = parseEuro(l.amount);
    if (cents !== null) line.amount_cents = cents;
    return line;
  });
  return p;
}

/**
 * The form of a draft. An area that differs from what the category or the
 * account would suggest was chosen by hand and stays so.
 */
export function formOf(
  p: EntryInput,
  accountId: string,
  today: string,
  lang: string,
  categories: ReadonlyMap<string, Category>,
  account: Account | undefined,
): BookForm {
  const kind = p.kind ?? 'IN';
  const amount = (cents: number | undefined) => (typeof cents === 'number' ? centsText(cents, lang) : '');
  let lines: FormLine[];
  if (kind === 'TRANSFER') {
    lines = [{ ...emptyLine(), amount: amount(p.amount_cents) }];
  } else {
    lines = (p.lines ?? []).map((l) => {
      const line: FormLine = { ...emptyLine(), amount: amount(l.amount_cents), categoryId: l.category_id ?? '', costCenterId: l.cost_center_id ?? '' };
      const suggested = lineArea(line, categories, account);
      if (l.area && l.area !== suggested) line.area = l.area;
      return line;
    });
    if (lines.length === 0) lines = [emptyLine()];
  }
  return {
    kind,
    accountId,
    toAccountId: p.to_account_id ?? '',
    bookedOn: p.booked_on || today,
    text: p.text ?? '',
    split: lines.length > 1,
    lines,
  };
}
