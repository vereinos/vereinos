// After Stockkarte (fork of Hive-Pal, MIT, see modules/imkerei/NOTICE):
// apps/frontend/src/pages/inventory/stock-units.ts. New: kg and l go to g
// and ml by moving the decimal separator in the text, never by multiplying
// a float, so what is sent is exactly what was typed.
import { useTranslation } from 'react-i18next';
import { numberText } from '@/lib/format';
import type { DisplayUnit, StockUnit } from '@/types';

/** A decimal with a point or a comma, as people type it ("1," is none). */
const DECIMAL = /^(\d+)(?:[.,](\d+))?$/;

/** Decimal places the unit is away from the base unit of the item. */
const SHIFT: Record<DisplayUnit, number> = { kg: 3, g: 0, l: 3, ml: 0, pcs: 0 };

/**
 * Decimal places a quantity may have in its base unit (g, ml, pcs). More is
 * beyond what the server keeps exactly, so it is refused, never rounded.
 */
export const MAX_BASE_DECIMALS = 6;

/** The digits of a typed quantity in the base unit, or null when the text is no decimal. */
function parse(text: string, displayUnit: DisplayUnit): { whole: string; rest: string } | null {
  const m = DECIMAL.exec(text.trim());
  if (!m) return null;
  const shift = SHIFT[displayUnit];
  const fraction = m[2] ?? '';
  return { whole: `${m[1]!}${fraction.slice(0, shift).padEnd(shift, '0')}`, rest: fraction.slice(shift) };
}

/** Whether a decimal typed in displayUnit has more than MAX_BASE_DECIMALS places in the base unit. */
export function tooPrecise(text: string, displayUnit: DisplayUnit): boolean {
  const q = parse(text, displayUnit);
  return q !== null && q.rest.length > MAX_BASE_DECIMALS;
}

/**
 * The quantity typed in displayUnit, in the base unit (g, ml, pcs), or
 * null when the text is no decimal or too precise (tooPrecise). "1,1" l is
 * 1100, not 1100.0000000000002.
 */
export function toBaseQuantity(text: string, displayUnit: DisplayUnit): number | null {
  const q = parse(text, displayUnit);
  if (!q || q.rest.length > MAX_BASE_DECIMALS) return null;
  return Number(q.rest ? `${q.whole}.${q.rest}` : q.whole);
}

/** The unit a stored quantity is shown in: from 1000 g or ml on in kg or l. */
export function shownUnit(quantity: number, unit: StockUnit): DisplayUnit {
  if (Math.abs(quantity) < 1000) return unit;
  return unit === 'g' ? 'kg' : unit === 'ml' ? 'l' : unit;
}

/**
 * A stored quantity for people, at most 3 decimal places: 1500 ml is
 * "1,5 l". Only for showing; nothing shown is ever sent back. label names
 * the unit (i18n key inventory.unit.<unit>); sign adds "+" to an increase.
 */
export function formatStockQuantity(
  quantity: number,
  unit: StockUnit,
  lang: string,
  label: (unit: DisplayUnit) => string,
  { sign = false }: { sign?: boolean } = {},
): string {
  const shown = shownUnit(quantity, unit);
  const value = shown === unit ? quantity : quantity / 1000;
  const n = new Intl.NumberFormat(lang, { maximumFractionDigits: 3, signDisplay: sign ? 'exceptZero' : 'auto' }).format(value);
  return `${n} ${label(shown)}`;
}

/** A stored quantity as the text of a field, unrounded and without grouping (0.35 is "0,35" in German). */
export function quantityText(quantity: number, lang: string): string {
  return numberText(quantity, lang);
}

/**
 * A stored quantity (base unit, from 0 on) as the text of a field in
 * displayUnit, by moving the decimal separator in the text: 2000 ml in l
 * is "2", 0.35 g in kg is "0,00035". toBaseQuantity gives it back exactly.
 */
export function quantityTextIn(quantity: number, displayUnit: DisplayUnit, lang: string): string {
  const shift = SHIFT[displayUnit];
  if (shift === 0) return quantityText(quantity, lang);
  const [whole = '0', fraction = ''] = quantityText(quantity, 'en').split('.');
  const padded = whole.padStart(shift + 1, '0');
  const w = padded.slice(0, -shift).replace(/^0+(?=\d)/, '');
  const f = `${padded.slice(-shift)}${fraction}`.replace(/0+$/, '');
  if (f === '') return w;
  const sep = new Intl.NumberFormat(lang).formatToParts(1.5).find((p) => p.type === 'decimal')?.value ?? '.';
  return `${w}${sep}${f}`;
}

/** Quantities of an item for people, with the unit names of the page. */
export function useStockQuantity() {
  const { t, i18n } = useTranslation();
  const label = (u: DisplayUnit) => t(`inventory.unit.${u}`);
  return (quantity: number, unit: StockUnit, options?: { sign?: boolean }) =>
    formatStockQuantity(quantity, unit, i18n.language, label, options);
}

/** A calendar day stored as midnight UTC (expiry dates), in the language of the page. */
export function formatDay(iso: string, lang: string): string {
  return new Intl.DateTimeFormat(lang, { dateStyle: 'medium', timeZone: 'UTC' }).format(new Date(iso));
}
