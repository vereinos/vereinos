import { describe, expect, it } from 'vitest';
import { saleProduct } from '@/test/sales-server';
import { ApiError } from './api';
import {
  cartTotal,
  dismissSetup,
  filterSales,
  formatMoney,
  formatRate,
  parsePrice,
  parseRate,
  paymentFor,
  periodQuery,
  priceText,
  salesErrorKey,
  setupDismissed,
  shownPrice,
  storeChannel,
  storedChannel,
  thisMonth,
} from './sales';
import { saleCreateCommand } from './save';
import type { Sale } from '@/types';

declare const process: { env: Record<string, string | undefined> };
process.env.TZ = 'Europe/Berlin';

describe('parsePrice', () => {
  it.each([
    ['', null],
    ['  ', null],
    ['6,50', 650],
    ['6.5', 650],
    ['6', 600],
    ['0', 0],
    ['6,50 €', 650],
    ['100000', 10_000_000],
    ['100000,01', undefined],
    ['6,505', undefined],
    ['-1', undefined],
    ['1.000,00', undefined],
    ['abc', undefined],
  ])('%j → %j', (text, want) => {
    expect(parsePrice(text)).toBe(want);
  });
});

describe('parseRate', () => {
  it.each([
    ['7', 700],
    ['5,5', 550],
    ['10.7 %', 1070],
    ['0', 0],
    ['27', 2700],
    ['27,01', undefined],
    ['', undefined],
    ['x', undefined],
  ])('%j → %j', (text, want) => {
    expect(parseRate(text)).toBe(want);
  });
});

describe('money and rates', () => {
  it('formats in the language of the page', () => {
    expect(formatMoney(1700, 'de')).toBe('17,00 €');
    expect(formatMoney(-650, 'en')).toBe('-€6.50');
    expect(formatRate(700, 'de')).toBe('7 %');
    expect(formatRate(550, 'en')).toBe('5.5%');
    expect(priceText(650, 'de')).toBe('6,50');
    expect(priceText(null, 'de')).toBe('');
  });

  it('sums the cart at the prices shown; a gift is 0 and goes without payment', () => {
    const products = [saleProduct(), saleProduct({ itemId: 'b', salePriceCents: 333 }), saleProduct({ itemId: 'c', salePriceCents: null })];
    expect(cartTotal(products, { 'p-honey': 2, b: 1 }, 'MARKET')).toBe(1633);
    expect(cartTotal(products, { 'p-honey': 2 }, 'GIFT')).toBe(0);
    expect(shownPrice(products[2]!, 'MARKET')).toBeNull();
    expect(shownPrice(products[2]!, 'OWN_USE')).toBe(0);
    expect(paymentFor('GIFT', 'CARD')).toBe('NONE');
    expect(paymentFor('MARKET', 'CARD')).toBe('CARD');
  });
});

describe('what the device keeps', () => {
  it('the last channel, Hoftor at first', () => {
    expect(storedChannel()).toBe('FARM_GATE');
    storeChannel('MARKET');
    expect(storedChannel()).toBe('MARKET');
    localStorage.setItem('imkerei.sales.channel', 'BAZAAR');
    expect(storedChannel()).toBe('FARM_GATE');
  });

  it('"Jetzt nicht" holds for the rest of the day, as a time only', () => {
    const now = new Date('2026-10-26T20:00:00.000Z');
    expect(setupDismissed(now)).toBe(false);
    dismissSetup(now);
    expect(localStorage.getItem('imkerei.sales.setupNotNow')).toBe(String(now.getTime()));
    expect(setupDismissed(new Date('2026-10-26T22:59:00.000Z'))).toBe(true);
    expect(setupDismissed(new Date('2026-10-26T23:00:00.000Z'))).toBe(false);
  });
});

describe('period', () => {
  it('this month to today, in local days', () => {
    expect(thisMonth(new Date('2026-10-31T23:30:00.000Z'))).toEqual({ from: '2026-11-01', to: '2026-11-01' });
    expect(thisMonth(new Date('2026-10-26T10:00:00.000Z'))).toEqual({ from: '2026-10-01', to: '2026-10-26' });
  });

  it('as the instants of the module', () => {
    const q = new URLSearchParams(periodQuery('2026-10-01', '2026-10-26'));
    expect(q.get('from')).toBe('2026-09-30T22:00:00.000Z');
    expect(q.get('to')).toBe('2026-10-26T22:59:59.999Z');
  });

  it('filters by channel and payment', () => {
    const s = (channel: Sale['channel'], payment: Sale['payment']) => ({ channel, payment }) as Sale;
    const list = [s('MARKET', 'CASH'), s('MARKET', 'CARD'), s('FARM_GATE', 'CASH')];
    expect(filterSales(list, '', '')).toHaveLength(3);
    expect(filterSales(list, 'MARKET', '')).toHaveLength(2);
    expect(filterSales(list, 'MARKET', 'CASH')).toEqual([list[0]]);
  });
});

describe('salesErrorKey', () => {
  it.each([
    [new ApiError(0), 'sales.error.offline'],
    [new ApiError(400), 'sales.error.invalid'],
    [new ApiError(403), 'sales.error.forbidden'],
    [new ApiError(404), 'sales.error.notFound'],
    [new ApiError(409), 'sales.error.conflict'],
    [new ApiError(500), 'sales.error.other'],
    [new Error('x'), 'sales.error.other'],
  ])('%s → %s', (e, want) => {
    expect(salesErrorKey(e)).toBe(want);
  });

  it('names the conflict of the call', () => {
    expect(salesErrorKey(new ApiError(409), 'sales.detail.reversedAlready')).toBe('sales.detail.reversedAlready');
  });
});

describe('saleCreateCommand', () => {
  it('carries its own ID as clientId, never a customer it was not given', () => {
    const cmd = saleCreateCommand({
      date: '2026-10-26T10:00:00.000Z',
      channel: 'FARM_GATE',
      payment: 'CASH',
      lines: [{ itemId: 'p-honey', quantity: 2, unitPriceCents: 650 }],
    });
    expect(cmd).toMatchObject({ kind: 'sale.create', method: 'POST', path: '/api/sales' });
    expect(cmd.body).toEqual({
      date: '2026-10-26T10:00:00.000Z',
      channel: 'FARM_GATE',
      payment: 'CASH',
      lines: [{ itemId: 'p-honey', quantity: 2, unitPriceCents: 650 }],
      clientId: cmd.id,
    });
  });
});
