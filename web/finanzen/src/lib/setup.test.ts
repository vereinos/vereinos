import { describe, expect, it } from 'vitest';
import { amountKeyboard, CATEGORY_KEY, CHART_ACCOUNT, CODE, IBAN_LAST4, parseOpening, ROLE, validName } from './setup';

describe('amountKeyboard', () => {
  it('gives a bank account the full keyboard, since the decimal keypad of iOS has no minus', () => {
    expect(amountKeyboard('BANK')).toEqual({ inputMode: 'text', autoCapitalize: 'off', spellCheck: false });
    expect(amountKeyboard('CASH')).toEqual({ inputMode: 'decimal' });
  });
});

describe('parseOpening', () => {
  it.each([
    ['-12,50', 'BANK', { cents: -1250 }],
    ['−12,50', 'BANK', { cents: -1250 }],
    ['-12,50', 'CASH', { error: 'accounts.form.openingNegativeCash' }],
    ['0', 'CASH', { cents: 0 }],
    ['-0', 'CASH', { cents: 0 }],
    ['1250,5', 'BANK', { cents: 125050 }],
    ['1.250', 'BANK', { error: 'form.amountInvalid' }],
    ['150 €', 'CASH', { cents: 15000 }],
    ['1000000000', 'BANK', { cents: 100_000_000_000 }],
    ['-1000000000', 'BANK', { cents: -100_000_000_000 }],
    ['1000000000,01', 'BANK', { error: 'accounts.form.openingTooLarge' }],
    ['-99999999999999', 'BANK', { error: 'accounts.form.openingTooLarge' }],
    ['12,505', 'BANK', { error: 'form.amountInvalid' }],
    ['--1', 'BANK', { error: 'form.amountInvalid' }],
    ['', 'BANK', { error: 'form.amountMissing' }],
  ] as const)('%s on %s', (text, kind, want) => {
    expect(parseOpening(text, kind)).toEqual(want);
  });
});

describe('patterns', () => {
  it('match the README', () => {
    expect(['K', 'K1', 'KASSE', 'B2X9'].every((c) => CODE.test(c))).toBe(true);
    expect(['', 'k1', '1K', 'KASSE1', 'K-1'].some((c) => CODE.test(c))).toBe(false);
    expect(IBAN_LAST4.test('0815')).toBe(true);
    expect(IBAN_LAST4.test('815')).toBe(false);
    expect(CATEGORY_KEY.test('course_fees')).toBe(true);
    expect(CATEGORY_KEY.test('c')).toBe(false);
    expect(CHART_ACCOUNT.test('8400')).toBe(true);
    expect(CHART_ACCOUNT.test('123456789')).toBe(false);
    expect(ROLE.test('kassen-wart')).toBe(true);
    expect(ROLE.test('Vorstand')).toBe(false);
  });

  it('a name has 1 to 60 characters without control or format characters', () => {
    expect(validName(' Fest ')).toBe(true);
    expect(validName('  ')).toBe(false);
    expect(validName('ä'.repeat(60))).toBe(true);
    expect(validName('ä'.repeat(61))).toBe(false);
    expect(validName('Fest\n2026')).toBe(false);
    expect(validName('Fest​2026')).toBe(false);
    expect(validName('', 0)).toBe(true);
  });
});
