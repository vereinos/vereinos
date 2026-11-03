import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { belowMinimum, lotState } from './inventory';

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
