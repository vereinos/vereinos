// Pure helpers of the sales pages: money in EUR, prices and tax rates as
// typed, the sum the quick sale shows (the server computes the one that
// counts), the period of the list, what the device remembers (the last
// channel and "Jetzt nicht" of the setup, nothing about people) and the
// words of a failed call.
import { ApiError } from '@/lib/api';
import { FREE_CHANNELS, MAX_PRICE_CENTS, MAX_VAT_RATE_BP, SALE_CHANNELS, type Sale, type SaleChannel, type SalePayment, type SaleProduct } from '@/types';

/** An amount in cents as EUR in the language of the page. */
export function formatMoney(cents: number, lang: string): string {
  return new Intl.NumberFormat(lang, { style: 'currency', currency: 'EUR' }).format(cents / 100);
}

/** A tax rate in basis points as "7 %" in the language of the page. */
export function formatRate(bp: number, lang: string): string {
  return new Intl.NumberFormat(lang, { style: 'percent', maximumFractionDigits: 2 }).format(bp / 10000);
}

/** Cents as the text of a price field ("6,50" in German). */
export function priceText(cents: number | null, lang: string): string {
  if (cents === null) return '';
  return new Intl.NumberFormat(lang, { minimumFractionDigits: 2, maximumFractionDigits: 2, useGrouping: false }).format(cents / 100);
}

/**
 * A gross price typed in EUR with a comma or a dot and at most two
 * decimals, as whole cents from 0 to 100 000 €; null for an empty field,
 * undefined when it is no such price.
 */
export function parsePrice(text: string): number | null | undefined {
  const v = text.trim().replace(/\s|€/g, '');
  if (v === '') return null;
  const m = /^(\d+)(?:[.,](\d{1,2}))?$/.exec(v);
  if (!m) return undefined;
  const cents = Number(m[1]) * 100 + Number((m[2] ?? '').padEnd(2, '0'));
  return cents <= MAX_PRICE_CENTS ? cents : undefined;
}

/** The rates to choose; anything else is "free" (0 to 27 %). */
export const VAT_CHOICES = [0, 700, 1900] as const;

/** A rate typed in percent (comma or dot, two decimals at most) as basis points from 0 to 2700; undefined otherwise. */
export function parseRate(text: string): number | undefined {
  const v = text.trim().replace('%', '').trim();
  const m = /^(\d+)(?:[.,](\d{1,2}))?$/.exec(v);
  if (!m) return undefined;
  const bp = Number(m[1]) * 100 + Number((m[2] ?? '').padEnd(2, '0'));
  return bp <= MAX_VAT_RATE_BP ? bp : undefined;
}

/** Basis points as the text of the free rate field ("5,5"). */
export function rateText(bp: number, lang: string): string {
  return new Intl.NumberFormat(lang, { maximumFractionDigits: 2, useGrouping: false }).format(bp / 100);
}

/** GIFT and OWN_USE: no payment (NONE) and no proceeds. */
export const isFree = (channel: SaleChannel) => FREE_CHANNELS.includes(channel);

/** The unit price the quick sale shows and sends: the price of the item, 0 for a gift or own use; null without a price. */
export function shownPrice(p: Pick<SaleProduct, 'salePriceCents'>, channel: SaleChannel): number | null {
  return isFree(channel) ? 0 : p.salePriceCents;
}

/** The sum of the counts at the prices shown, rounded per line as the server does. */
export function cartTotal(products: readonly SaleProduct[], counts: Readonly<Record<string, number>>, channel: SaleChannel): number {
  let total = 0;
  for (const p of products) {
    const n = counts[p.itemId] ?? 0;
    if (n > 0) total += Math.round(n * (shownPrice(p, channel) ?? 0));
  }
  return total;
}

/** The payment a sale goes with: NONE for a gift or own use, else the choice. */
export const paymentFor = (channel: SaleChannel, choice: Extract<SalePayment, 'CASH' | 'CARD'>): SalePayment => (isFree(channel) ? 'NONE' : choice);

const CHANNEL_KEY = 'imkerei.sales.channel';
const SETUP_KEY = 'imkerei.sales.setupNotNow';

/** The channel this device chose last; FARM_GATE ("Hoftor") at first. */
export function storedChannel(): SaleChannel {
  try {
    const v = localStorage.getItem(CHANNEL_KEY);
    return v !== null && (SALE_CHANNELS as readonly string[]).includes(v) ? (v as SaleChannel) : 'FARM_GATE';
  } catch {
    return 'FARM_GATE';
  }
}

export function storeChannel(channel: SaleChannel): void {
  try {
    localStorage.setItem(CHANNEL_KEY, channel);
  } catch {
    // only a convenience
  }
}

const dayOf = (d: Date) => `${d.getFullYear()}-${d.getMonth() + 1}-${d.getDate()}`;

/** "Jetzt nicht" of the setup: away for the rest of the day; only the time is kept. */
export function dismissSetup(now = new Date()): void {
  try {
    localStorage.setItem(SETUP_KEY, String(now.getTime()));
  } catch {
    // shows again on the next visit
  }
}

export function setupDismissed(now = new Date()): boolean {
  try {
    const at = Number(localStorage.getItem(SETUP_KEY));
    return at > 0 && dayOf(new Date(at)) === dayOf(now);
  } catch {
    return false;
  }
}

const pad = (n: number) => String(n).padStart(2, '0');
const dayText = (d: Date) => `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}`;

/** The default period of the list: the first day of this month to today (local days, yyyy-mm-dd). */
export function thisMonth(now = new Date()): { from: string; to: string } {
  return { from: dayText(new Date(now.getFullYear(), now.getMonth(), 1)), to: dayText(now) };
}

/** A period of local days as the instants of from and to of the module: the start of the first and the end of the last day. */
export function periodQuery(from: string, to: string): string {
  const start = new Date(`${from}T00:00:00`);
  const end = new Date(`${to}T23:59:59.999`);
  return new URLSearchParams({ from: start.toISOString(), to: end.toISOString() }).toString();
}

/** The sales the filters of the client keep. */
export function filterSales(list: readonly Sale[], channel: SaleChannel | '', payment: SalePayment | ''): Sale[] {
  return list.filter((s) => (channel === '' || s.channel === channel) && (payment === '' || s.payment === payment));
}

/** Why a sales call failed, in the words of the UI (never the server's text). */
export function salesErrorKey(error: unknown, conflict = 'sales.error.conflict'): string {
  const status = error instanceof ApiError ? error.status : 500;
  if (status === 0) return 'sales.error.offline';
  if (status === 400) return 'sales.error.invalid';
  if (status === 403) return 'sales.error.forbidden';
  if (status === 404) return 'sales.error.notFound';
  if (status === 409) return conflict;
  return 'sales.error.other';
}
