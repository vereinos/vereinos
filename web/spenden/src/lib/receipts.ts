import { type Donation, SIMPLE_PROOF_LIMIT_CENTS, SIMPLE_PROOF_METHODS } from '@/types';

/** A donation that can still get a receipt: receiptable, in no valid receipt and without a simplified proof. */
export function isOpen(d: Donation): boolean {
  return d.receiptable && d.covered === null;
}

/** An open donation of money that a simplified proof takes: by bank, at most 300 €. */
export function canProve(d: Donation): boolean {
  return isOpen(d) && d.kind === 'MONEY' && SIMPLE_PROOF_METHODS.includes(d.method) && d.amount_cents <= SIMPLE_PROOF_LIMIT_CENTS;
}

/** The years with open donations of money, newest first: the years a collective receipt can take (never a gift in kind). */
export function openYears(donations: readonly Donation[]): number[] {
  return [...new Set(donations.filter((d) => isOpen(d) && d.kind === 'MONEY').map((d) => Number(d.received_on.slice(0, 4))))].sort((a, b) => b - a);
}

/** items in blocks of at most size, in order. */
export function blocks<T>(items: readonly T[], size: number): T[][] {
  const out: T[][] = [];
  for (let i = 0; i < items.length; i += size) out.push(items.slice(i, i + size));
  return out;
}
