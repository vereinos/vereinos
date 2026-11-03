// What the stock says about itself, for the stock page and the overview:
// lots that expired or expire soon, items below their minimum.
import { isoToDay, localDay } from '@/lib/format';
import type { StockItem } from '@/types';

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
