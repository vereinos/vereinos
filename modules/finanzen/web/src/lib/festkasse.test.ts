import { describe, expect, it } from 'vitest';
import { closeIsLate, closeTarget, festErrors, festInput, suggestCode } from './festkasse';

describe('suggestCode', () => {
  it.each([
    [[], 'F1'],
    [['K1', 'B1'], 'F1'],
    [['F1', 'F2', 'F4'], 'F3'],
    [['F1'], 'F2'],
  ])('%j gives %s', (codes, want) => {
    expect(suggestCode(codes.map((code) => ({ code })))).toBe(want);
  });
});

describe('closeTarget', () => {
  const accounts = [
    { id: 'B1', kind: 'BANK' as const, active: true },
    { id: 'K1', kind: 'CASH' as const, active: true },
    { id: 'K2', kind: 'CASH' as const, active: false },
    { id: 'F1', kind: 'CASH' as const, active: true },
  ];
  const into = (from: string, number: number, reverses: string | null = null) => ({ kind: 'TRANSFER_IN' as const, pair_account_id: from, reverses_id: reverses, number });
  it.each([
    ['the source of the change money', [into('B1', 1)], 'B1'],
    ['the latest transfer in', [into('B1', 1), into('K1', 3)], 'K1'],
    ['not a reversal', [into('B1', 1), into('K1', 3, 'x')], 'B1'],
    ['an inactive source falls back to the first cash box', [into('K2', 1)], 'K1'],
    ['without a transfer the first other active cash box', [], 'K1'],
    ['a hidden source (null) falls back', [{ kind: 'TRANSFER_IN' as const, pair_account_id: null, reverses_id: null, number: 1 }], 'K1'],
  ])('%s', (_, entries, want) => {
    expect(closeTarget({ id: 'F1' }, accounts, entries)).toBe(want);
  });
  it('falls back to a bank account, and to nothing', () => {
    expect(closeTarget({ id: 'F1' }, [accounts[0]!, accounts[3]!], [])).toBe('B1');
    expect(closeTarget({ id: 'F1' }, [accounts[3]!], [])).toBeNull();
  });
});

describe('festErrors and festInput', () => {
  const form = { name: ' Sommerfest ', code: 'F1', area: 'WGB' as const, from: 'K1', amount: '150,50', day: '2026-06-13' };
  it('a good form', () => {
    expect(festErrors(form, '2026-06-13')).toEqual({});
    expect(festInput(form)).toEqual({ code: 'F1', name: 'Sommerfest', default_area: 'WGB', from_account_id: 'K1', amount_cents: 15050, booked_on: '2026-06-13' });
  });
  it('no amount opens the account only, without a source', () => {
    expect(festErrors({ ...form, from: '', amount: '' }, '2026-06-13')).toEqual({});
    expect(festInput({ ...form, amount: '' }).amount_cents).toBe(0);
  });
  it('each problem', () => {
    expect(festErrors({ name: '', code: 'f1', area: 'WGB', from: '', amount: '5', day: '2026-06-14' }, '2026-06-13')).toEqual({
      name: 'accounts.form.nameInvalid',
      code: 'accounts.form.codeInvalid',
      from: 'festkasse.fromMissing',
      day: 'festkasse.dayInvalid',
    });
    expect(festErrors({ ...form, amount: '1,234' }, '2026-06-13')).toEqual({ amount: 'form.amountInvalid' });
  });
});

describe('closeIsLate', () => {
  it.each([
    ['2026-11-21', '2026-11-21', false],
    ['2026-11-21', '2026-11-22', false],
    ['2026-11-21', '2026-11-23', true],
    ['2026-12-31', '2027-01-01', false],
    ['2026-12-31', '2027-01-02', true],
    ['2026-02-28', '2026-03-02', true],
    ['', '2026-11-23', false],
  ])('counted %s, closed %s: %s', (counted, today, want) => {
    expect(closeIsLate(counted, today)).toBe(want);
  });
});
