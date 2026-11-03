import { describe, expect, it } from 'vitest';
import type { DisplayUnit, StockUnit } from '@/types';
import { formatStockQuantity, quantityText, shownUnit, toBaseQuantity } from './stock-units';

const DE: Record<DisplayUnit, string> = { kg: 'kg', g: 'g', l: 'l', ml: 'ml', pcs: 'Stk.' };
const label = (u: DisplayUnit) => DE[u];

describe('toBaseQuantity', () => {
  it.each<[string, DisplayUnit, number | null]>([
    ['0,0035', 'l', 3.5],
    ['2,5', 'ml', 2.5],
    ['1.1', 'kg', 1100],
    ['1,1', 'l', 1100],
    ['0,001', 'kg', 1],
    ['12', 'l', 12000],
    [' 3 ', 'pcs', 3],
    ['0', 'g', 0],
    ['1,23456', 'l', 1234.56],
    ['1000000', 'kg', 1_000_000_000],
    ['1,', 'l', null],
    [',5', 'ml', null],
    ['abc', 'g', null],
    ['', 'g', null],
    ['-1', 'g', null],
    ['1,2,3', 'g', null],
    ['1e3', 'g', null],
  ])('"%s" %s → %s', (text, unit, want) => {
    expect(toBaseQuantity(text, unit)).toBe(want);
  });

  it('never multiplies a float: every tenth of a litre is exact', () => {
    for (let i = 0; i < 100; i++) {
      const text = `${Math.floor(i / 10)},${i % 10}`;
      expect(toBaseQuantity(text, 'l')).toBe(i * 100);
    }
  });
});

describe('formatStockQuantity', () => {
  it.each<[number, StockUnit, string]>([
    [1500, 'ml', '1,5 l'],
    [999, 'ml', '999 ml'],
    [1000, 'g', '1 kg'],
    [2.5, 'g', '2,5 g'],
    [1234.5678, 'g', '1,235 kg'],
    [0.0004, 'ml', '0 ml'],
    [12, 'pcs', '12 Stk.'],
    [2500, 'pcs', '2.500 Stk.'],
    [-2500, 'ml', '-2,5 l'],
  ])('%s %s → %s', (q, unit, want) => {
    expect(formatStockQuantity(q, unit, 'de', label)).toBe(want);
  });

  it('marks increases with sign', () => {
    expect(formatStockQuantity(1100, 'ml', 'de', label, { sign: true })).toBe('+1,1 l');
    expect(formatStockQuantity(-2.5, 'g', 'de', label, { sign: true })).toBe('-2,5 g');
    expect(formatStockQuantity(1500, 'ml', 'en', label)).toBe('1.5 l');
  });

  it('shows from 1000 on in the larger unit', () => {
    expect(shownUnit(999.9, 'g')).toBe('g');
    expect(shownUnit(-1000, 'ml')).toBe('l');
    expect(shownUnit(5000, 'pcs')).toBe('pcs');
  });
});

describe('quantityText', () => {
  it('is unrounded and without grouping', () => {
    expect(quantityText(0.35, 'de')).toBe('0,35');
    expect(quantityText(1234567.125, 'de')).toBe('1234567,125');
    expect(quantityText(0.0035, 'en')).toBe('0.0035');
    expect(toBaseQuantity(quantityText(1100.25, 'de'), 'ml')).toBe(1100.25);
  });
});
