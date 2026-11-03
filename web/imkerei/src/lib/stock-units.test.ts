import { describe, expect, it } from 'vitest';
import type { DisplayUnit, StockUnit } from '@/types';
import { formatStockQuantity, quantityText, quantityTextIn, shownUnit, toBaseQuantity, tooPrecise } from './stock-units';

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
    ['0,000001', 'g', 0.000001],
    ['0,0000001', 'g', null],
    ['0,000000001', 'kg', 0.000001],
    ['0,0000000001', 'kg', null],
    ['1,123456789', 'l', 1123.456789],
    ['1,12345678901234567', 'l', null],
    ['1,1234567', 'pcs', null],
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

describe('tooPrecise', () => {
  it.each<[string, DisplayUnit, boolean]>([
    ['1,12345678901234567', 'l', true],
    ['1,123456789', 'l', false],
    ['1,1234567', 'ml', true],
    ['1,123456', 'ml', false],
    ['abc', 'g', false],
    ['', 'g', false],
  ])('"%s" %s → %s', (text, unit, want) => {
    expect(tooPrecise(text, unit)).toBe(want);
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

describe('quantityTextIn', () => {
  it.each<[number, DisplayUnit, string, string]>([
    [2000, 'l', 'de', '2'],
    [1500.5, 'l', 'de', '1,5005'],
    [1100, 'kg', 'en', '1.1'],
    [0.35, 'kg', 'de', '0,00035'],
    [12, 'l', 'de', '0,012'],
    [0, 'l', 'de', '0'],
    [1234567.125, 'kg', 'de', '1234,567125'],
    [0.35, 'ml', 'de', '0,35'],
    [7, 'pcs', 'de', '7'],
  ])('%s in %s (%s) → %s', (q, unit, lang, want) => {
    expect(quantityTextIn(q, unit, lang)).toBe(want);
  });

  it('gives toBaseQuantity the stored quantity back exactly', () => {
    for (const q of [0.35, 1100.1, 2000, 0.000001, 999999.999999, 1e9]) {
      for (const unit of ['kg', 'g'] as const) {
        expect(toBaseQuantity(quantityTextIn(q, unit, 'de'), unit)).toBe(q);
      }
    }
  });
});
