import type { Entry, EntryKind } from '@/types';

/** Whether an entry of kind adds to its account: income, takings, transfer in (as balances in store/overview.go). */
export function adds(kind: EntryKind): boolean {
  return kind === 'IN' || kind === 'TAKINGS' || kind === 'TRANSFER_IN';
}

/**
 * The balance after each entry: opening plus the running sum in the order
 * of entries (by number, as GET /api/entries answers, not by day). A
 * reversal has the counter kind, so it takes its original back.
 */
export function runningBalances(opening: number, entries: readonly Pick<Entry, 'kind' | 'amount_cents'>[]): number[] {
  let balance = opening;
  return entries.map((e) => (balance += adds(e.kind) ? e.amount_cents : -e.amount_cents));
}
