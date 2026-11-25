import { type Donation, SIMPLE_PROOF_LIMIT_CENTS, SIMPLE_PROOF_METHODS } from '@/types';

/** A donation that can still get a receipt: receiptable, in no valid receipt and without a simplified proof. */
export function isOpen(d: Donation): boolean {
  return d.receiptable && d.covered === null;
}

/** An open donation that a simplified proof takes: by bank, at most 300 €. */
export function canProve(d: Donation): boolean {
  return isOpen(d) && SIMPLE_PROOF_METHODS.includes(d.method) && d.amount_cents <= SIMPLE_PROOF_LIMIT_CENTS;
}

/** The years with open donations, newest first: the years a collective receipt can take. */
export function openYears(donations: readonly Donation[]): number[] {
  return [...new Set(donations.filter(isOpen).map((d) => Number(d.received_on.slice(0, 4))))].sort((a, b) => b - a);
}

/** items in blocks of at most size, in order. */
export function blocks<T>(items: readonly T[], size: number): T[][] {
  const out: T[][] = [];
  for (let i = 0; i < items.length; i += size) out.push(items.slice(i, i + size));
  return out;
}
