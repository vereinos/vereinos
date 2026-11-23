import { describe, expect, it } from 'vitest';
import { centsText, formatCents, parseEuro } from './money';

describe('parseEuro', () => {
  it.each([
    ['12,5', 1250],
    ['12,50', 1250],
    ['12.5', 1250],
    ['12', 1200],
    ['0,01', 1],
    ['0', 0],
    [' 120,00 € ', 12000],
    ['100000', 10_000_000],
    ['0,1', 10],
  ])('%j → %d cents', (text, cents) => {
    expect(parseEuro(text)).toBe(cents);
  });

  it.each(['0,005', '12,345', '', 'abc', '-1', '1.234,50', '100000,01', '1e3', '12,', ',5'])('%j is no amount', (text) => {
    expect(parseEuro(text)).toBeNull();
  });

  it('never goes through floating point: every cent of 0–100 € comes back', () => {
    for (let c = 0; c <= 10_000; c++) {
      expect(parseEuro(centsText(c, 'de'))).toBe(c);
      expect(parseEuro(centsText(c, 'en'))).toBe(c);
    }
  });
});

describe('format', () => {
  it('writes the field text and the amount in the language', () => {
    expect(centsText(1250, 'de')).toBe('12,50');
    expect(centsText(1250, 'en')).toBe('12.50');
    expect(centsText(5, 'de')).toBe('0,05');
    expect(formatCents(2468000, 'de').replace(/\s/g, ' ')).toBe('24.680,00 €');
    expect(formatCents(2468000, 'en')).toBe('€24,680.00');
  });
});
