// What the stock says about itself, for the stock page and the overview:
// lots that expired or expire soon, items below their minimum, and how the
// page sorts items into categories.
import { isoToDay, localDay } from '@/lib/format';
import { STOCK_CATEGORIES, type StockCategory, type StockItem, type StockMovementType } from '@/types';

/** Days ahead in which a lot counts as expiring soon. */
const SOON_DAYS = 30;

export type LotState = 'expired' | 'soon';

/** expired before today, soon within the next 30 days (calendar days, local). */
export function lotState(expiryDate: string | null, now: Date): LotState | null {
  if (expiryDate === null) return null;
  const day = isoToDay(expiryDate);
  const today = localDay(now.toISOString());
  if (day < today) return 'expired';
  const limit = new Date(now);
  limit.setDate(limit.getDate() + SOON_DAYS);
  return day <= localDay(limit.toISOString()) ? 'soon' : null;
}

export function belowMinimum(item: Pick<StockItem, 'minQuantity' | 'quantity'>): boolean {
  return item.minQuantity !== null && item.quantity < item.minQuantity;
}

/** The chips of the page: all items or one category. */
export const CATEGORY_FILTERS = ['ALL', ...STOCK_CATEGORIES] as const;
export type CategoryFilter = (typeof CATEGORY_FILTERS)[number];

/** The categories the page shows for filter, each with its items in the order given. */
export function groupByCategory<T extends Pick<StockItem, 'category'>>(
  items: readonly T[],
  filter: CategoryFilter,
): { category: StockCategory; items: T[] }[] {
  const shown = filter === 'ALL' ? STOCK_CATEGORIES : [filter];
  return shown.map((category) => ({ category, items: items.filter((i) => i.category === category) }));
}

/**
 * What can be booked on an item by hand: a medicine is consumed by
 * treatments only, jars of honey come from fillings only.
 */
export function movementTypes(category: StockCategory): readonly StockMovementType[] {
  if (category === 'TREATMENT') return ['PURCHASE', 'ADJUSTMENT'];
  if (category === 'HONEY') return ['CONSUMPTION', 'ADJUSTMENT'];
  return ['PURCHASE', 'CONSUMPTION', 'ADJUSTMENT'];
}
