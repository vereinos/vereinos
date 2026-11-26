import { useMe } from '@/api/hooks';
import { RIGHT_BOOK, RIGHT_CLOSE, RIGHT_READ } from '@/types';

// Only the server decides; the UI just hides what it would refuse.

export interface Permissions {
  /** May see the cash book (finanzen.lesen). */
  read: boolean;
  /** May book, reverse and keep drafts (finanzen.buchen). */
  book: boolean;
  /** May confirm the next numbers after a restore (finanzen.abschliessen). */
  close: boolean;
}

export function permissionsOf(rights: readonly string[]): Permissions {
  const read = rights.includes(RIGHT_READ);
  return { read, book: read && rights.includes(RIGHT_BOOK), close: read && rights.includes(RIGHT_CLOSE) };
}

export function usePermissions(): Permissions {
  return permissionsOf(useMe().data?.rights ?? []);
}
