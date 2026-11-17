import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { belowMinimum, groupByCategory, lotState, movementTypes } from './inventory';

// Node without @types/node in this package.
declare const process: { env: Record<string, string | undefined> };
process.env.TZ = 'Europe/Berlin';

/** Saturday 31 October 2026, 10:00 local. */
const NOW = new Date('2026-10-31T09:00:00Z');

beforeEach(() => {
  vi.useFakeTimers({ toFake: ['Date'] });
  vi.setSystemTime(NOW);
});
afterEach(() => {
  vi.useRealTimers();
});

describe('lotState', () => {
  it.each([
    ['no expiry', null, null],
    ['yesterday', '2026-10-30T00:00:00.000Z', 'expired'],
    ['today', '2026-10-31T00:00:00.000Z', 'soon'],
    ['in 10 days', '2026-11-10T00:00:00.000Z', 'soon'],
    ['in 30 days', '2026-11-30T00:00:00.000Z', 'soon'],
    ['in 31 days', '2026-12-01T00:00:00.000Z', null],
  ])('%s', (_, expiry, want) => {
    expect(lotState(expiry, NOW)).toBe(want);
  });
});

describe('belowMinimum', () => {
  it.each([
    ['no minimum', null, 0, false],
    ['below', 100, 99, true],
    ['at', 100, 100, false],
    ['above', 100, 101, false],
    ['minimum 0', 0, 0, false],
  ])('%s', (_, minQuantity, quantity, want) => {
    expect(belowMinimum({ minQuantity, quantity })).toBe(want);
  });
});

describe('groupByCategory', () => {
  const items = [
    { id: 'a', category: 'PACKAGING' },
    { id: 'b', category: 'FEED' },
    { id: 'c', category: 'TREATMENT' },
    { id: 'd', category: 'FEED' },
  ] as const;

  it('keeps the order of the page and of the items; ALL shows every category', () => {
    expect(groupByCategory(items, 'ALL').map((g) => [g.category, g.items.map((i) => i.id)])).toEqual([
      ['FEED', ['b', 'd']],
      ['TREATMENT', ['c']],
      ['SUPPLIES', []],
      ['PACKAGING', ['a']],
      ['OTHER', []],
      ['HONEY', []],
    ]);
  });

  it.each([
    ['FEED', ['b', 'd']],
    ['SUPPLIES', []],
  ] as const)('%s shows only that category', (filter, ids) => {
    const groups = groupByCategory(items, filter);
    expect(groups.map((g) => g.category)).toEqual([filter]);
    expect(groups[0]!.items.map((i) => i.id)).toEqual(ids);
  });
});

describe('movementTypes', () => {
  it.each([
    ['TREATMENT', ['PURCHASE', 'ADJUSTMENT']],
    ['FEED', ['PURCHASE', 'CONSUMPTION', 'ADJUSTMENT']],
    ['PACKAGING', ['PURCHASE', 'CONSUMPTION', 'ADJUSTMENT']],
    ['HONEY', ['CONSUMPTION', 'ADJUSTMENT']],
  ] as const)('%s → %j', (category, want) => {
    expect(movementTypes(category)).toEqual(want);
  });
});

describe('belowMinimum of material', () => {
  it('works for every category alike', () => {
    expect(belowMinimum({ minQuantity: 100, quantity: 60 })).toBe(true);
  });
});
