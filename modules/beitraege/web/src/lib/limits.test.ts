import { describe, expect, it } from 'vitest';
import {
  addYears,
  AMOUNT,
  CORRECTION_AMOUNT,
  dueOnBounds,
  inAmount,
  inDays,
  isDay,
  MaxReturnFeeCents,
  paidOnBounds,
  periodEnd,
  RETURN_FEE,
  returnBounds,
  validNote,
} from './limits';

describe('limits as the server has them', () => {
  it.each([
    ['2026-11-23', 1, '2027-11-23'],
    ['2028-02-29', 1, '2029-03-01'],
    ['2027-12-31', 2, '2029-12-31'],
    ['2028-02-29', 4, '2032-02-29'],
  ])('addYears(%s, %d) = %s', (day, years, want) => {
    expect(addYears(day, years)).toBe(want);
  });

  it.each([
    ['2027', '2027-12-31'],
    ['2027-H1', '2027-06-30'],
    ['2027-H2', '2027-12-31'],
    ['2027-Q1', '2027-03-31'],
    ['2028-02', '2028-02-29'],
    ['2027-02', '2027-02-28'],
    ['2027-Q5', null],
    ['x', null],
  ])('periodEnd(%s) = %s', (period, want) => {
    expect(periodEnd(period)).toBe(want);
  });

  it.each([
    ['1999-12-31', false],
    ['2000-01-01', true],
    ['2026-11-23', true],
    ['2027-11-23', true],
    ['2027-11-24', false],
    ['2027-02-30', false],
    ['', false],
  ])('a payment on %s with today 2026-11-23: %s', (day, ok) => {
    expect(inDays(day, paidOnBounds('2026-11-23'))).toBe(ok);
  });

  it.each([
    ['2027-Q1', '2029-03-31'],
    ['2026-02', '2028-02-28'],
    ['2028-02', '2030-03-01'],
  ])('a due day of %s up to %s', (period, max) => {
    expect(dueOnBounds(period)).toEqual({ min: '2000-01-01', max });
  });

  it.each([
    [null, AMOUNT, false],
    [0, AMOUNT, false],
    [1, AMOUNT, true],
    [10_000_000, AMOUNT, true],
    [10_000_001, AMOUNT, false],
    [0, CORRECTION_AMOUNT, true],
    [-1, CORRECTION_AMOUNT, false],
  ] as const)('amount %s in %j: %s', (cents, bounds, ok) => {
    expect(inAmount(cents, bounds)).toBe(ok);
  });

  it.each([
    ['', true],
    ['a'.repeat(200), true],
    ['a'.repeat(201), false],
    ['ä'.repeat(200), true],
    ['😀'.repeat(200), true],
    ['line\nbreak', false],
    ['zero​width', false],
  ])('note %j: %s', (note, ok) => {
    expect(validNote(note)).toBe(ok);
  });

  it('isDay takes only real days', () => {
    expect(isDay('2028-02-29')).toBe(true);
    expect(isDay('2027-02-29')).toBe(false);
    expect(isDay('2027-2-1')).toBe(false);
  });
});

describe('bounds of a return', () => {
  it('takes a day from the collection day to today and a fee of 0,01 € to 50,00 €', () => {
    const b = returnBounds('2026-11-26', '2026-12-03');
    expect([inDays('2026-11-25', b), inDays('2026-11-26', b), inDays('2026-12-03', b), inDays('2026-12-04', b)]).toEqual([false, true, true, false]);
    expect([inAmount(0, RETURN_FEE), inAmount(1, RETURN_FEE), inAmount(MaxReturnFeeCents, RETURN_FEE), inAmount(5001, RETURN_FEE)]).toEqual([false, true, true, false]);
  });
});
