/** The largest amount of a booking, in cents (POST /api/entries: at most 100 000 000 000). */
export const MAX_CENTS = 100_000_000_000;

const EURO = /^(\d{1,12})(?:[.,](\d{1,2}))?$/;

/**
 * Euros as typed ("12,5", "12.50", "12 €") in whole cents, without
 * floating point: "12,5" is 1250, "0,005" is null (more than cents), so is
 * anything above MAX_CENTS or not a number. "0" is 0; the form wants more.
 */
export function parseEuro(text: string): number | null {
  const m = EURO.exec(text.replace(/\s|€/g, ''));
  if (!m) return null;
  const cents = Number(m[1]) * 100 + Number((m[2] ?? '').padEnd(2, '0'));
  return cents <= MAX_CENTS ? cents : null;
}

/** The decimal separator of lang ("," in German). */
function separator(lang: string): string {
  return new Intl.NumberFormat(lang).formatToParts(1.5).find((p) => p.type === 'decimal')?.value ?? ',';
}

/** Cents as the text of a field: "12,50" in German, "12.50" in English, no grouping. */
export function centsText(cents: number, lang: string): string {
  const abs = Math.abs(cents);
  return `${cents < 0 ? '-' : ''}${Math.trunc(abs / 100)}${separator(lang)}${String(abs % 100).padStart(2, '0')}`;
}

/** Like formatCents, but with a true minus sign (U+2212), easier to see than a hyphen. */
export function formatSigned(cents: number, lang: string): string {
  return formatCents(cents, lang).replace('-', '\u2212');
}

/** Cents as an amount in euros in the language of the page ("24.680,00 €"). */
export function formatCents(cents: number, lang: string): string {
  return new Intl.NumberFormat(lang, { style: 'currency', currency: 'EUR' }).format(cents / 100);
}

/**
 * An amount as typed with the grouping of lang ("1.234,50" in German,
 * "1,234.50" in English) without it, for parseEuro; anything else stays
 * as it is, so "1.5" is still 1,50 in German.
 */
export function withoutGrouping(text: string, lang: string): string {
  const s = text.replace(/\s|€/g, '');
  const dec = separator(lang);
  const group = dec === ',' ? '.' : ',';
  const esc = (c: string) => `\\${c}`;
  const grouped = new RegExp(`^-?\\d{1,3}(?:${esc(group)}\\d{3})+(?:${esc(dec)}\\d{1,2})?$`);
  return grouped.test(s) ? s.split(group).join('') : s;
}
