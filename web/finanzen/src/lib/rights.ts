import { useMe } from '@/api/hooks';
import { type Entry, type Me, RIGHT_AUDIT, RIGHT_BOOK, RIGHT_CLOSE, RIGHT_CONFIRM, RIGHT_READ, RIGHT_SETUP, RIGHT_SUB_CASH } from '@/types';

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
  /**
   * The accounts to book, reverse, count and keep drafts on: 'all' with
   * finanzen.lesen and finanzen.buchen, else the sub cash boxes of
   * sub_cash; none without them or while sub_cash is missing.
   */
  bookAccounts: 'all' | readonly string[];
  /** Books only through a sub cash box (finanzen.teilkasse without finanzen.lesen and finanzen.buchen together). */
  scoped: boolean;
  /** May book on at least one account. */
  book: boolean;
  /** May book, reverse, count and keep drafts on this account. */
  mayBook: (accountId: string) => boolean;
  /**
   * May reverse this entry: scoped, its account and for a transfer the
   * account of the other half must be own ones; a missing
   * pair_account_id counts as a foreign one (fail closed).
   */
  mayReverse: (e: Pick<Entry, 'account_id' | 'transfer_pair_id' | 'pair_account_id'>) => boolean;
  /** May confirm the next numbers after a restore, close a year and ask to reopen it (finanzen.abschliessen). */
  close: boolean;
  /** May confirm or decline another account's request to reopen a year (finanzen.bestaetigen). */
  confirm: boolean;
  /**
   * May see the approvals (F4d): finanzen.buchen or finanzen.bestaetigen,
   * or a sub cash box (only those on its accounts).
   */
  approvals: boolean;
  /** May confirm or decline another account's approval: finanzen.buchen or finanzen.bestaetigen, never a sub cash box alone. */
  decide: boolean;
  /** May audit the books: the audit page, drafts, signatures and the report (finanzen.pruefen). */
  audit: boolean;
  /** May set up the treasury: settings, years, accounts, categories, cost centres (finanzen.einrichten). */
  setup: boolean;
  /** May open and close a cash box in one step: finanzen.einrichten and finanzen.buchen together (R3-j). */
  cashBox: boolean;
}

/**
 * The permissions of rights; subCash is sub_cash of GET /api/me. Missing,
 * it means no own cash box, never every account (fail closed).
 */
export function permissionsOf(rights: readonly string[], subCash?: Me['sub_cash']): Permissions {
  const read = rights.includes(RIGHT_READ);
  // With finanzen.lesen the server reads club-wide; finanzen.teilkasse then only widens booking there.
  const onlySubCash = !read && rights.includes(RIGHT_SUB_CASH);
  const all = read && rights.includes(RIGHT_BOOK);
  const scoped = !all && rights.includes(RIGHT_SUB_CASH);
  const bookAccounts: 'all' | readonly string[] = all ? 'all' : scoped ? (subCash?.account_ids ?? []) : [];
  const mayBook = (id: string) => bookAccounts === 'all' || bookAccounts.includes(id);
  const decide = rights.includes(RIGHT_BOOK) || rights.includes(RIGHT_CONFIRM);
  return {
    read,
    subCash: onlySubCash,
    access: read || onlySubCash,
    bookAccounts,
    scoped,
    book: bookAccounts === 'all' || bookAccounts.length > 0,
    mayBook,
    mayReverse: (e) =>
      !scoped || (mayBook(e.account_id) && (e.transfer_pair_id === null || (e.pair_account_id != null && mayBook(e.pair_account_id)))),
    close: read && rights.includes(RIGHT_CLOSE),
    confirm: read && rights.includes(RIGHT_CONFIRM),
    approvals: (read || onlySubCash) && (decide || rights.includes(RIGHT_SUB_CASH)),
    decide: (read || onlySubCash) && decide,
    audit: read && rights.includes(RIGHT_AUDIT),
    setup: read && rights.includes(RIGHT_SETUP),
    cashBox: all && rights.includes(RIGHT_SETUP),
  };
}

export function usePermissions(): Permissions {
  const me = useMe().data;
  return permissionsOf(me?.rights ?? [], me?.sub_cash);
}
