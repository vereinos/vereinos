import { useMe } from '@/api/hooks';
import { RIGHT_BOOK, RIGHT_CLOSE, RIGHT_READ, RIGHT_SETUP, RIGHT_SUB_CASH } from '@/types';

// Only the server decides; the UI just hides what it would refuse.

export interface Permissions {
  /** May see the cash book of the whole club (finanzen.lesen). */
  read: boolean;
  /**
   * Keeps only the sub cash boxes of their roles (finanzen.teilkasse
   * without finanzen.lesen): cash book, booking, reversal, drafts and
   * counting on those accounts, no overview and no setup.
   */
  subCash: boolean;
  /** May open the module at all: read or subCash. */
  access: boolean;
  /** May book, reverse, count and keep drafts (finanzen.buchen, or a sub cash box on its accounts). */
  book: boolean;
  /** May confirm the next numbers after a restore (finanzen.abschliessen). */
  close: boolean;
  /** May set up the treasury: settings, years, accounts, categories, cost centres (finanzen.einrichten). */
  setup: boolean;
}

export function permissionsOf(rights: readonly string[]): Permissions {
  const read = rights.includes(RIGHT_READ);
  // With finanzen.lesen the server reads club-wide; finanzen.teilkasse then only widens booking there.
  const subCash = !read && rights.includes(RIGHT_SUB_CASH);
  return {
    read,
    subCash,
    access: read || subCash,
    book: (read && rights.includes(RIGHT_BOOK)) || subCash,
    close: read && rights.includes(RIGHT_CLOSE),
    setup: read && rights.includes(RIGHT_SETUP),
  };
}

export function usePermissions(): Permissions {
  return permissionsOf(useMe().data?.rights ?? []);
}
