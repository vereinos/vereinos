import { describe, expect, it } from 'vitest';
import { centsText, formatSigned, MAX_CENTS, parseEuro, withoutGrouping } from './money';

describe('parseEuro', () => {
  it.each([
    ['12,5', 1250],
    ['12.50', 1250],
    ['12 €', 1200],
    ['0,01', 1],
    ['0', 0],
    ['1000000000', MAX_CENTS],
    ['0,005', null],
    ['1000000000,01', null],
    ['-5', null],
    ['1.234,50', null],
    ['', null],
    ['abc', null],
  ])('%s → %s', (text, want) => {
    expect(parseEuro(text)).toBe(want);
  });
});

describe('centsText', () => {
  it('writes the field in the language of the page', () => {
    expect(centsText(1250, 'de')).toBe('12,50');
    expect(centsText(1250, 'en')).toBe('12.50');
    expect(centsText(5, 'de')).toBe('0,05');
  });
});

describe('formatSigned', () => {
  it.each([
    [-1250, 'de', '\u221212,50 €'],
    [1250, 'de', '12,50 €'],
    [-1250, 'en', '\u2212€12.50'],
    [0, 'de', '0,00 €'],
  ])('%i in %s', (cents, lang, want) => {
    expect(formatSigned(cents, lang).replace(/\s/g, ' ')).toBe(want);
  });
});

describe('withoutGrouping', () => {
  it.each([
    ['1.234,50', 'de', '1234,50'],
    ['1.234', 'de', '1234'],
    ['12.345.678,9', 'de', '12345678,9'],
    ['1,5', 'de', '1,5'],
    ['1.5', 'de', '1.5'],
    ['1.23,50', 'de', '1.23,50'],
    ['1,234.50', 'en', '1234.50'],
    ['1.234,50', 'en', '1.234,50'],
    [' 1.234,50 € ', 'de', '1234,50'],
  ])('%s (%s) → %s', (text, lang, want) => {
    expect(withoutGrouping(text, lang)).toBe(want);
  });
});
