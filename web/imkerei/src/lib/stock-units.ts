// After Stockkarte (fork of Hive-Pal, MIT, see modules/imkerei/NOTICE):
// apps/frontend/src/pages/inventory/stock-units.ts. New: kg and l go to g
// and ml by moving the decimal separator in the text, never by multiplying
// a float, so what is sent is exactly what was typed.
import type { DisplayUnit, StockUnit } from '@/types';

/** A decimal with a point or a comma, as people type it ("1," is none). */
const DECIMAL = /^(\d+)(?:[.,](\d+))?$/;

/** Decimal places the unit is away from the base unit of the item. */
const SHIFT: Record<DisplayUnit, number> = { kg: 3, g: 0, l: 3, ml: 0, pcs: 0 };

/**
 * The quantity typed in displayUnit, in the base unit (g, ml, pcs), or
 * null when the text is no decimal. "1,1" l is 1100, not 1100.0000000000002.
 */
export function toBaseQuantity(text: string, displayUnit: DisplayUnit): number | null {
  const m = DECIMAL.exec(text.trim());
  if (!m) return null;
  const shift = SHIFT[displayUnit];
  const whole = m[1]!;
  const fraction = m[2] ?? '';
  const moved = `${whole}${fraction.slice(0, shift).padEnd(shift, '0')}`;
  const rest = fraction.slice(shift);
  return Number(rest ? `${moved}.${rest}` : moved);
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
  return new Intl.NumberFormat(lang, { useGrouping: false, maximumFractionDigits: 20 }).format(quantity);
}
