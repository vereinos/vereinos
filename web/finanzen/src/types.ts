// The shapes of the API of the module (modules/finanzen/README.md).

export const RIGHT_READ = 'finanzen.lesen';
export const RIGHT_BOOK = 'finanzen.buchen';
export const RIGHT_CLOSE = 'finanzen.abschliessen';

/** GET /api/me: no name, no subject, no account. */
export interface Me {
  rights: string[];
  coreUrl: string;
  /** Today in Europe/Berlin (YYYY-MM-DD), as the server counts it. */
  today: string;
}

export const KEY_STATES = ['ok', 'key_unavailable', 'key_changed'] as const;
export type KeyState = (typeof KEY_STATES)[number];

/** GET /api/settings, the parts the UI reads. */
export interface Settings {
  key_state: KeyState;
  restore_pending: boolean;
}

/** The four areas of a club (§ 63 Abs. 3 AO), in the order of the form. */
export const AREAS = ['IDEELL', 'VV', 'ZB', 'WGB'] as const;
export type Area = (typeof AREAS)[number];

export interface Year {
  year: number;
  state: string;
  opened_at: string;
}

export interface Account {
  id: string;
  code: string;
  name: string;
  kind: 'BANK' | 'CASH';
  cash_mode: 'LEDGER' | 'OPEN_TILL' | null;
  default_area: Area | null;
  iban_last4: string | null;
  active: boolean;
  created_at: string;
  /** Opening balance on 1 January of the year asked for, null without. */
  opening_cents: number | null;
}

export interface AccountList {
  year: number | null;
  accounts: Account[];
}

export type Direction = 'IN' | 'OUT' | 'BOTH';

export interface Category {
  id: string;
  key: string;
  name_de: string;
  name_en: string | null;
  direction: Direction;
  default_area: Area;
  active: boolean;
}

export interface CostCenter {
  id: string;
  name: string;
  department_id: string | null;
  active: boolean;
}

/** What a booking is: income, expense or a transfer between two accounts. */
export const BOOK_KINDS = ['IN', 'OUT', 'TRANSFER'] as const;
export type BookKind = (typeof BOOK_KINDS)[number];

/** The kinds of an entry in the cash book (TAKINGS comes with F3a). */
export const ENTRY_KINDS = ['IN', 'OUT', 'TRANSFER_OUT', 'TRANSFER_IN', 'TAKINGS'] as const;
export type EntryKind = (typeof ENTRY_KINDS)[number];

export const SOURCES = ['MANUAL', 'IMPORT'] as const;

export interface Line {
  line_no: number;
  area: Area;
  category_id: string;
  cost_center_id: string | null;
  amount_cents: number;
}

export interface Entry {
  id: string;
  account_id: string;
  year: number;
  number: number;
  doc_no: string;
  booked_on: string;
  kind: EntryKind;
  amount_cents: number;
  text: string;
  transfer_pair_id: string | null;
  reverses_id: string | null;
  reversed_by_id: string | null;
  source: (typeof SOURCES)[number];
  late: boolean;
  lines: Line[];
}

export interface EntryPage {
  entries: Entry[];
  more: boolean;
}

/** A line of the body of POST /api/entries. */
export interface LineInput {
  area: Area | '';
  category_id: string;
  cost_center_id: string | null;
  amount_cents?: number;
}

/** The body of POST /api/entries without draft_id; a draft holds it, maybe incomplete. */
export interface EntryInput {
  kind?: BookKind;
  account_id?: string;
  to_account_id?: string | null;
  booked_on?: string;
  text?: string;
  amount_cents?: number;
  lines?: LineInput[];
}

export interface Draft {
  id: string;
  account_id: string;
  payload: EntryInput;
  created_at: string;
  updated_at: string;
  /** The last day the draft is kept. */
  expires_on: string;
  reminder: boolean;
}

export interface NextNumber {
  account_id: string;
  code: string;
  year: number;
  next: number;
}

/** GET /api/restore. */
export interface Restore {
  restored_at: string | null;
  acknowledged_at: string | null;
  locked: boolean;
  next_numbers: NextNumber[];
}
