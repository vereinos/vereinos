import type { AccountKind } from '@/types';
import { parseEuro } from './money';

// The rules of the setup routes (modules/finanzen/README.md), checked
// before anything is sent; the server checks again.

/** The code of an account: the prefix of its document numbers. */
export const CODE = /^[A-Z][A-Z0-9]{0,4}$/;
/** The last four digits of an IBAN. */
export const IBAN_LAST4 = /^[0-9]{4}$/;
/** The key of a category. */
export const CATEGORY_KEY = /^[a-z][a-z0-9_]{1,39}$/;
/** An account of a chart of accounts (SKR), for a later export. */
export const CHART_ACCOUNT = /^[0-9]{4,8}$/;
/** The ID of a role of the core (notify_role). */
export const ROLE = /^[a-z][a-z0-9-]{1,31}$/;
/** The longest name of an account, a category or a cost centre. */
export const MAX_NAME = 60;
/** The first fiscal year the server takes. */
export const FIRST_YEAR = 2000;

/** Whether text, trimmed, has from min to MAX_NAME characters and no control or format characters. */
export function validName(text: string, min = 1): boolean {
  const s = text.trim();
  const n = [...s].length;
  return n >= min && n <= MAX_NAME && !/[\p{Cc}\p{Cf}]/u.test(s);
}

/** A free text: null when empty, else trimmed. */
export function optional(text: string): string | null {
  const s = text.trim();
  return s === '' ? null : s;
}

/**
 * The keyboard of the amount: a bank account may be below zero, and the
 * decimal keypad of iOS has no minus, so it gets the full keyboard.
 */
export function amountKeyboard(kind: AccountKind) {
  return kind === 'BANK' ? ({ inputMode: 'text', autoCapitalize: 'off', spellCheck: false } as const) : ({ inputMode: 'decimal' } as const);
}

/**
 * An opening balance as typed: cents, or the i18n key of what is wrong.
 * A bank account may be below zero ("-12,50"), a cash box not; at most
 * MAX_CENTS either way (parseEuro). Zero is a balance too.
 */
export function parseOpening(text: string, kind: AccountKind): { cents: number } | { error: string } {
  const s = text.replace(/\s|€/g, '');
  if (s === '') return { error: 'form.amountMissing' };
  const negative = s.startsWith('-') || s.startsWith('−');
  const abs = negative ? s.slice(1) : s;
  const cents = parseEuro(abs);
  if (cents === null) return { error: /^\d+(?:[.,]\d{1,2})?$/.test(abs) ? 'accounts.form.openingTooLarge' : 'form.amountInvalid' };
  if (negative && cents > 0 && kind === 'CASH') return { error: 'accounts.form.openingNegativeCash' };
  return { cents: negative && cents > 0 ? -cents : cents };
}

/** The year of a day YYYY-MM-DD. */
export function yearOf(day: string): number {
  return Number(day.slice(0, 4));
}

/** The steps of the setup wizard, from 1; the last is the summary. */
export const SETUP_STEPS = ['fiscal_year', 'accounts', 'categories', 'settings', 'summary'] as const;
export type SetupStep = (typeof SETUP_STEPS)[number];
/** The steps the summary checks (the keys of SetupInfo.steps), with the number of each. */
export const SETUP_PARTS = [
  ['fiscal_year', 1],
  ['accounts', 2],
  ['categories', 3],
  ['settings', 4],
] as const;
export type SetupPart = (typeof SETUP_PARTS)[number][0];

export type SetupClosing = 'later' | 'dismissed' | 'done';
/** What the cash book learns from the wizard when it closes (location.state). */
export type SetupClosed = { setup: SetupClosing; missing: SetupPart[] };

/** The step of ?step=n; anything else is the first. */
export function stepOf(param: string | null): number {
  const n = Number(param);
  return Number.isInteger(n) && n >= 1 && n <= SETUP_STEPS.length ? n : 1;
}

/** Where the wizard starts without ?step: at the first open step, with every step done at the summary. */
export function firstOpenStep(steps: Record<SetupPart, boolean>): number {
  return SETUP_PARTS.find(([key]) => !steps[key])?.[1] ?? SETUP_STEPS.length;
}
