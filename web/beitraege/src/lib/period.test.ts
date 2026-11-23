import { describe, expect, it } from 'vitest';
import { createI18n } from '@/i18n';
import { parsePeriod, periodLabel, periodString, runYears } from './period';

describe('periods', () => {
  it.each(['2027', '2027-H1', '2027-H2', '2027-Q4', '2027-03', '2027-12'])('%s round trips', (s) => {
    expect(periodString(parsePeriod(s)!)).toBe(s);
  });

  it.each(['', '27', '2027-H3', '2027-Q5', '2027-13', '2027-3', 'x'])('%j is no period', (s) => {
    expect(parsePeriod(s)).toBeNull();
  });

  it('names a period in words', () => {
    const de = createI18n('de').t;
    expect(periodLabel('2027', de, 'de')).toBe('2027');
    expect(periodLabel('2027-H1', de, 'de')).toBe('1. Halbjahr 2027');
    expect(periodLabel('2027-Q2', de, 'de')).toBe('2. Quartal 2027');
    expect(periodLabel('2027-03', de, 'de')).toBe('März 2027');
    const en = createI18n('en').t;
    expect(periodLabel('2027-Q2', en, 'en')).toBe('Q2 2027');
    expect(periodLabel('2027-03', en, 'en')).toBe('March 2027');
  });

  it('offers five years back and two ahead', () => {
    expect(runYears(new Date(2026, 10, 23))).toEqual([2021, 2022, 2023, 2024, 2025, 2026, 2027, 2028]);
  });
});
