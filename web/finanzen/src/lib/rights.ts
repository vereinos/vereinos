import { useMe } from '@/api/hooks';
import { RIGHT_AUDIT, RIGHT_BOOK, RIGHT_CLOSE, RIGHT_CONFIRM, RIGHT_READ, RIGHT_SETUP, RIGHT_SUB_CASH } from '@/types';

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
  /** May confirm the next numbers after a restore, close a year and ask to reopen it (finanzen.abschliessen). */
  close: boolean;
  /** May confirm or decline another account's request to reopen a year (finanzen.bestaetigen). */
  confirm: boolean;
  /** May audit the books: the audit page, drafts, signatures and the report (finanzen.pruefen). */
  audit: boolean;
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
    confirm: read && rights.includes(RIGHT_CONFIRM),
    audit: read && rights.includes(RIGHT_AUDIT),
    setup: read && rights.includes(RIGHT_SETUP),
  };
}

export function usePermissions(): Permissions {
  return permissionsOf(useMe().data?.rights ?? []);
}
