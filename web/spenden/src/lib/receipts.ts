import type { Donation } from '@/types';

/** A donation that can still get a receipt: receiptable, in no valid receipt and without a simplified proof. */
export function isOpen(d: Donation): boolean {
  return d.receiptable && d.covered === null;
}

/** The years with open donations, newest first: the years a collective receipt can take. */
export function openYears(donations: readonly Donation[]): number[] {
  return [...new Set(donations.filter(isOpen).map((d) => Number(d.received_on.slice(0, 4))))].sort((a, b) => b - a);
}
