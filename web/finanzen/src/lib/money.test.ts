import { describe, expect, it } from 'vitest';
import { centsText, MAX_CENTS, parseEuro } from './money';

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
