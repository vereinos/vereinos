import { describe, expect, it } from 'vitest';
import { cash, CATEGORIES, COUNT_CATEGORIES } from '@/test/fake-server';
import type { CashMode, Category, CountPreview } from '@/types';
import {
  countBody,
  countRule,
  countTotal,
  dayError,
  DENOMINATIONS,
  emptyCount,
  forgetCount,
  invalidPieces,
  keepCount,
  keepDay,
  keptCount,
  keptDay,
  lineCategory,
  offeredCategories,
  parsePieces,
  ruleDirection,
  validateCount,
} from './count';

const ALL = [...CATEGORIES, ...COUNT_CATEGORIES];

function preview(mode: CashMode, book: number): CountPreview {
  return {
    account_id: 'acc-cash',
    mode,
    day: '2026-11-25',
    opening_cents: book,
    in_cents: 0,
    takings_cents: 0,
    out_cents: 0,
    transfer_in_cents: 0,
    transfer_out_cents: 0,
    book_cents: book,
    last_counted_on: null,
    denominations: [...DENOMINATIONS],
  };
}

describe('parsePieces', () => {
  it.each([
    ['', 0],
    ['  ', 0],
    ['0', 0],
    ['7', 7],
    ['007', 7],
    ['1000000', 1_000_000],
    ['1000001', null],
    ['9999999', null],
    ['12345678', null],
    ['-1', null],
    ['1,5', null],
    ['1.5', null],
    ['1e3', null],
    ['0x10', null],
    ['zwei', null],
    ['٣', null],
  ])('%j → %s', (text, want) => {
    expect(parsePieces(text)).toBe(want);
  });
});

describe('countTotal', () => {
  it.each(DENOMINATIONS.map((d) => [d] as const))('one piece of %i cents', (d) => {
    expect(countTotal({ [String(d)]: '1' })).toBe(d);
  });

  it('sums every denomination in whole cents', () => {
    const all = Object.fromEntries(DENOMINATIONS.map((d) => [String(d), '1']));
    expect(countTotal(all)).toBe(88888);
    // 0.1 + 0.2 in euros would not be 0.3; in cents it is.
    expect(countTotal({ '10': '1', '20': '1' })).toBe(30);
    expect(countTotal({ '1': '3', '2': '3', '5': '3' })).toBe(24);
  });

  it('takes the most pieces of every denomination exactly', () => {
    const most = Object.fromEntries(DENOMINATIONS.map((d) => [String(d), '1000000']));
    expect(countTotal(most)).toBe(88_888_000_000);
    expect(Number.isSafeInteger(countTotal(most))).toBe(true);
  });

  it('counts what does not parse as nothing and names it', () => {
    const p = { '50000': '1', '100': '1,5', '1': 'x', '2': '1000001' };
    expect(countTotal(p)).toBe(50000);
    expect(invalidPieces(p)).toEqual([100, 2, 1]);
  });
});

describe('countRule', () => {
  it.each([
    ['OPEN_TILL', 1, 'takings', 'IN'],
    ['OPEN_TILL', 0, 'none', null],
    ['OPEN_TILL', -1, 'negative', null],
    ['LEDGER', 1, 'difference', 'IN'],
    ['LEDGER', 0, 'none', null],
    ['LEDGER', -1, 'difference', 'OUT'],
  ] as const)('%s with difference %i: %s', (mode, diff, kind, direction) => {
    const rule = countRule(mode, diff);
    expect(rule.kind).toBe(kind);
    expect(ruleDirection(rule)).toBe(direction);
  });
});

describe('the line of a count', () => {
  it('offers only active categories of the direction or both', () => {
    const keysOf = (cs: Category[]) => cs.map((c) => c.key).sort();
    expect(keysOf(offeredCategories(ALL, 'IN'))).toEqual(['bar', 'bar_sales', 'cash_difference', 'fees', 'misc']);
    expect(keysOf(offeredCategories(ALL, 'OUT'))).toEqual(['cash_difference', 'misc', 'rent']);
    expect(offeredCategories(ALL, null)).toEqual([]);
  });

  it('suggests bar_sales for an open till and cash_difference for a ledger, only if offered', () => {
    const f = emptyCount();
    expect(lineCategory(f, offeredCategories(ALL, 'IN'), 'OPEN_TILL')?.key).toBe('bar_sales');
    expect(lineCategory(f, offeredCategories(ALL, 'OUT'), 'LEDGER')?.key).toBe('cash_difference');
    const inactive = ALL.map((c) => (c.key === 'bar_sales' ? { ...c, active: false } : c));
    expect(lineCategory(f, offeredCategories(inactive, 'IN'), 'OPEN_TILL')).toBeUndefined();
    // A choice by hand that no longer fits the direction falls back to the suggestion.
    expect(lineCategory({ ...f, categoryId: 'cat-fee' }, offeredCategories(ALL, 'OUT'), 'LEDGER')?.key).toBe('cash_difference');
    expect(lineCategory({ ...f, categoryId: 'cat-misc' }, offeredCategories(ALL, 'OUT'), 'LEDGER')?.key).toBe('misc');
  });
});

describe('countBody', () => {
  const till = cash({ cash_mode: 'OPEN_TILL', default_area: null });
  const cases: {
    name: string;
    mode: CashMode;
    pieces: Record<string, string>;
    reason?: string;
    errors: Record<string, string>;
    body?: object;
  }[] = [
    {
      name: 'open till, more: one line of the takings with bar_sales and its area',
      mode: 'OPEN_TILL',
      pieces: { '2000': '3', '50': '2', '1': '0' },
      errors: {},
      body: {
        counted_on: '2026-11-25',
        denominations: { '2000': 3, '50': 2 },
        book_cents: 5000,
        lines: [{ area: 'WGB', category_id: 'cat-bar-sales', cost_center_id: null, amount_cents: 1100 }],
      },
    },
    {
      name: 'open till, even: only the count',
      mode: 'OPEN_TILL',
      pieces: { '5000': '1' },
      errors: {},
      body: { counted_on: '2026-11-25', denominations: { '5000': 1 }, book_cents: 5000 },
    },
    { name: 'open till, less: blocked', mode: 'OPEN_TILL', pieces: { '2000': '2' }, errors: { blocked: 'count.negative' } },
    { name: 'ledger, more without a reason', mode: 'LEDGER', pieces: { '5000': '1', '100': '3' }, errors: { reason: 'count.reasonMissing' } },
    {
      name: 'ledger, a reason too long',
      mode: 'LEDGER',
      pieces: { '5000': '1', '100': '3' },
      reason: 'x'.repeat(141),
      errors: { reason: 'count.reasonLong' },
    },
    {
      name: 'ledger, less: an expense of the difference with the reason trimmed',
      mode: 'LEDGER',
      pieces: { '2000': '2', '500': '1', '200': '2' },
      reason: '  Wechselgeld falsch herausgegeben ',
      errors: {},
      body: {
        counted_on: '2026-11-25',
        denominations: { '2000': 2, '500': 1, '200': 2 },
        book_cents: 5000,
        lines: [{ area: 'IDEELL', category_id: 'cat-cash-diff', cost_center_id: null, amount_cents: 100 }],
        reason: 'Wechselgeld falsch herausgegeben',
      },
    },
    {
      name: 'ledger, even: neither lines nor reason, whatever was typed',
      mode: 'LEDGER',
      pieces: { '5000': '1' },
      reason: 'egal',
      errors: {},
      body: { counted_on: '2026-11-25', denominations: { '5000': 1 }, book_cents: 5000 },
    },
    ...['Wechsel\ngeld', 'Wechsel\tgeld', 'Wechsel\u200bgeld', 'Wechsel\u202egeld', '\u0007'].map((reason) => ({
      name: `ledger, a reason with a control or format character ${JSON.stringify(reason)}`,
      mode: 'LEDGER' as const,
      pieces: { '5000': '1', '100': '3' },
      reason,
      errors: { reason: 'count.reasonInvalid' },
    })),
    {
      name: 'ledger, 140 characters beyond the basic plane are not too long',
      mode: 'LEDGER',
      pieces: { '5000': '1', '100': '3' },
      reason: '😀'.repeat(140),
      errors: {},
      body: {
        counted_on: '2026-11-25',
        denominations: { '5000': 1, '100': 3 },
        book_cents: 5000,
        lines: [{ area: 'IDEELL', category_id: 'cat-cash-diff', cost_center_id: null, amount_cents: 300 }],
        reason: '😀'.repeat(140),
      },
    },
    { name: 'pieces that do not parse', mode: 'LEDGER', pieces: { '5000': '1.0' }, errors: { pieces: 'count.piecesInvalid' } },
  ];
  it.each(cases)('$name', ({ mode, pieces, reason, errors, body }) => {
    const p = preview(mode, 5000);
    const f = { ...emptyCount(), pieces, reason: reason ?? '' };
    const offered = offeredCategories(ALL, ruleDirection(countRule(mode, countTotal(pieces) - 5000)));
    const account = { ...till, cash_mode: mode };
    const found = validateCount(f, p, offered, account);
    expect(Object.fromEntries(Object.entries(found).filter(([, v]) => v))).toEqual(errors);
    if (body) expect(countBody(f, p, offered, account)).toEqual(body);
    // countBody refuses what it cannot send at all; the rest validateCount stops before.
    else if (found.blocked || found.pieces) expect(() => countBody(f, p, offered, account)).toThrow();
  });

  it('wants category and area where nothing suggests them', () => {
    const p = preview('OPEN_TILL', 0);
    const f = { ...emptyCount(), pieces: { '100': '1' } };
    expect(validateCount(f, p, [], till)).toEqual({ category: 'form.categoryMissing', area: 'form.areaMissing' });
    // The area of the account fills in when the category has none to give.
    const chosen = offeredCategories(CATEGORIES, 'IN');
    expect(validateCount({ ...f, categoryId: 'cat-fee' }, p, chosen, till)).toEqual({});
    expect(countBody({ ...f, categoryId: 'cat-fee', area: 'ZB' }, p, chosen, till).lines).toEqual([
      { area: 'ZB', category_id: 'cat-fee', cost_center_id: null, amount_cents: 100 },
    ]);
  });
});

describe('dayError', () => {
  it.each([
    ['2026-11-25', null, undefined],
    ['2026-11-26', null, 'form.dayFuture'],
    ['2026-11-20', '2026-11-20', undefined],
    ['2026-11-19', '2026-11-20', 'count.dayBeforeLast'],
    ['', null, 'form.dayInvalid'],
  ])('%s after %s: %s', (day, last, want) => {
    expect(dayError(day, '2026-11-25', last)).toBe(want);
  });
});

describe('the counts kept in memory', () => {
  it('keeps the form by account and the day until saved', () => {
    forgetCount();
    const f = { ...emptyCount(), pieces: { '500': '2' } };
    keepCount('acc-till', f);
    keepDay('2026-11-24');
    expect(keptCount('acc-till')).toBe(f);
    expect(keptCount('acc-cash')).toBeUndefined();
    expect(keptDay()).toBe('2026-11-24');
    forgetCount('acc-till');
    expect(keptCount('acc-till')).toBeUndefined();
    expect(keptDay()).toBeNull();
  });
});
