import { describe, expect, it } from 'vitest';
import type { EntryKind } from '@/types';
import { runningBalances } from './balance';
import { sharePercent } from './share';

describe('runningBalances', () => {
  it('adds IN, TAKINGS and TRANSFER_IN, takes OUT and TRANSFER_OUT, from the opening balance', () => {
    const e = (kind: EntryKind, amount_cents: number) => ({ kind, amount_cents });
    for (const tc of [
      { name: 'empty', opening: 500, entries: [], want: [] },
      { name: 'every kind', opening: 1000, entries: [e('IN', 100), e('TAKINGS', 50), e('TRANSFER_IN', 25), e('OUT', 300), e('TRANSFER_OUT', 75)], want: [1100, 1150, 1175, 875, 800] },
      { name: 'a reversal takes its original back', opening: 0, entries: [e('OUT', 300), e('IN', 300)], want: [-300, 0] },
    ]) {
      expect(runningBalances(tc.opening, tc.entries), tc.name).toEqual(tc.want);
    }
  });
});

describe('sharePercent', () => {
  it('rounds down as the page to print, and has no share of a negative basis', () => {
    for (const tc of [
      { basis: 4_000_000, limit: 5_000_000, want: 80n },
      { basis: 3_999_999, limit: 5_000_000, want: 79n },
      { basis: 4_999_999, limit: 5_000_000, want: 99n },
      { basis: 0, limit: 5_000_000, want: 0n },
      { basis: -1, limit: 5_000_000, want: null },
      { basis: -30, limit: 5_000_000, want: null },
      { basis: -1_000_000, limit: 5_000_000, want: null },
      { basis: Number.MAX_SAFE_INTEGER, limit: 100, want: BigInt(Number.MAX_SAFE_INTEGER) },
      { basis: 100, limit: 99, want: null },
      { basis: 1.5, limit: 5_000_000, want: null },
    ]) {
      expect(sharePercent(tc.basis, tc.limit), `${tc.basis}/${tc.limit}`).toBe(tc.want);
    }
  });
});
