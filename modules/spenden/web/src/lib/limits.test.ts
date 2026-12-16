import { describe, expect, it } from 'vitest';
import { addressOf, EMPTY_ADDRESS, inDays, isDay, issuedBounds, receivedBounds, validPeriodTo, validText } from './limits';

describe('limits as the server has them', () => {
  it.each([
    ['2018-01-01', true],
    ['2017-12-31', false],
    ['2026-11-24', true],
    ['2026-11-25', false],
    ['2026-02-30', false],
  ])('a donation on %s with today 2026-11-24: %s', (day, ok) => {
    expect(inDays(day, receivedBounds('2026-11-24'))).toBe(ok);
  });

  it('a notice from 1900 to today, its period not after its year', () => {
    expect(inDays('1900-01-01', issuedBounds('2026-11-24'))).toBe(true);
    expect(inDays('2026-11-25', issuedBounds('2026-11-24'))).toBe(false);
    expect(validPeriodTo(2024, '2025-03-01')).toBe(true);
    expect(validPeriodTo(2025, '2025-03-01')).toBe(true);
    expect(validPeriodTo(2026, '2025-03-01')).toBe(false);
    expect(validPeriodTo(1899, '2025-03-01')).toBe(false);
  });

  it.each([
    ['', 10, false],
    ['  ', 10, false],
    ['a'.repeat(10), 10, true],
    ['a'.repeat(11), 10, false],
    ['ä'.repeat(10), 10, true],
    ['zero​width', 100, false],
  ])('text %j up to %d: %s', (s, max, ok) => {
    expect(validText(s, max)).toBe(ok);
  });

  it('takes an address complete or not at all', () => {
    expect(addressOf(EMPTY_ADDRESS)).toEqual({ address: null, problems: {} });
    expect(addressOf({ street: 'Weg 1', postcode: '', city: 'Ort', country: 'DE' }).problems).toEqual({ postcode: 'donors.form.postcodeInvalid' });
    expect(addressOf({ street: 'Weg 1', postcode: '12345', city: 'Ort', country: 'de' }).address).toEqual({ street: 'Weg 1', postcode: '12345', city: 'Ort', country: null });
    expect(addressOf({ street: 'Weg 1', postcode: '1010', city: 'Wien', country: 'AT' }).address?.country).toBe('AT');
    expect(addressOf({ street: 'Weg 1', postcode: '1010', city: 'Wien', country: 'AUT' }).problems.country).toBe('donors.form.countryInvalid');
  });

  it('isDay takes only real days', () => {
    expect(isDay('2028-02-29')).toBe(true);
    expect(isDay('2027-02-29')).toBe(false);
  });
});
