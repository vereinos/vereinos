import { useMe } from '@/api/hooks';
import { RIGHT_BOOK, RIGHT_CLOSE, RIGHT_READ, RIGHT_SETUP } from '@/types';

// Only the server decides; the UI just hides what it would refuse.

export interface Permissions {
  /** May see the cash book (finanzen.lesen). */
  read: boolean;
  /** May book, reverse and keep drafts (finanzen.buchen). */
  book: boolean;
  /** May confirm the next numbers after a restore (finanzen.abschliessen). */
  close: boolean;
  /** May set up the treasury: settings, years, accounts, categories, cost centres (finanzen.einrichten). */
  setup: boolean;
}

export function permissionsOf(rights: readonly string[]): Permissions {
  const read = rights.includes(RIGHT_READ);
  return {
    read,
    book: read && rights.includes(RIGHT_BOOK),
    close: read && rights.includes(RIGHT_CLOSE),
    setup: read && rights.includes(RIGHT_SETUP),
  };
}

export function usePermissions(): Permissions {
  return permissionsOf(useMe().data?.rights ?? []);
}
