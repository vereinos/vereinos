// The shapes of the API of the module (modules/finanzen/README.md).

export const RIGHT_READ = 'finanzen.lesen';
export const RIGHT_BOOK = 'finanzen.buchen';
export const RIGHT_CLOSE = 'finanzen.abschliessen';
export const RIGHT_CONFIRM = 'finanzen.bestaetigen';
export const RIGHT_SETUP = 'finanzen.einrichten';
export const RIGHT_SUB_CASH = 'finanzen.teilkasse';

/** GET /api/me: no name, no subject, no account. */
export interface Me {
  rights: string[];
  coreUrl: string;
  /** Today in Europe/Berlin (YYYY-MM-DD), as the server counts it. */
  today: string;
  /**
   * The accounts of the sub cash boxes of the session, with
   * finanzen.teilkasse only; missing when the core did not tell the roles.
   */
  sub_cash?: { account_ids: string[] };
}

export const KEY_STATES = ['ok', 'key_unavailable', 'key_changed'] as const;
export type KeyState = (typeof KEY_STATES)[number];

/** The templates of categories (POST /api/categories/template). */
export const TEMPLATES = ['SPORT', 'CULTURE', 'SUPPORT', 'EMPTY'] as const;
export type Template = (typeof TEMPLATES)[number];

/** GET /api/settings. */
export interface Settings {
  notify_role: string;
  small_business: boolean;
  /** The template of categories applied last, null before the first. */
  template: string | null;
  created_at: string;
  updated_at: string | null;
  key_state: KeyState;
  restore_pending: boolean;
}

/** The body of PUT /api/settings; notify_role null is the default role. */
export interface SettingsInput {
  small_business: boolean;
  notify_role: string | null;
}

/** The four areas of a club (§ 63 Abs. 3 AO), in the order of the form. */
export const AREAS = ['IDEELL', 'VV', 'ZB', 'WGB'] as const;
export type Area = (typeof AREAS)[number];

/** Whether x is one of the four areas: '' and anything else are not. */
export function isArea(x: unknown): x is Area {
  return typeof x === 'string' && (AREAS as readonly string[]).includes(x);
}

export interface Year {
  year: number;
  state: string;
  opened_at: string;
}

export const ACCOUNT_KINDS = ['BANK', 'CASH'] as const;
export type AccountKind = (typeof ACCOUNT_KINDS)[number];
/** How a cash box is kept: every sale on its own, or counted at the end of the day. */
export const CASH_MODES = ['LEDGER', 'OPEN_TILL'] as const;
export type CashMode = (typeof CASH_MODES)[number];

export interface Account {
  id: string;
  code: string;
  name: string;
  kind: AccountKind;
  cash_mode: CashMode | null;
  default_area: Area | null;
  iban_last4: string | null;
  active: boolean;
  created_at: string;
  /** Opening balance on 1 January of the year asked for, null without. */
  opening_cents: number | null;
  /** The account has entries in the year asked for, or its opening balance was carried: it stays (always false without a year). */
  opening_locked: boolean;
  /** The opening balance was carried by the closing of the year before (CARRIED); it stays as well. */
  opening_carried: boolean;
}

export interface AccountList {
  year: number | null;
  accounts: Account[];
}

/** The body of POST /api/accounts. */
export interface AccountInput {
  code: string;
  name: string;
  kind: AccountKind;
  cash_mode: CashMode | null;
  default_area: Area | null;
  iban_last4: string | null;
}

/** The body of PATCH /api/accounts/{id}: only the fields that change. */
export type AccountPatch = Partial<Pick<AccountInput, 'name' | 'cash_mode' | 'default_area' | 'iban_last4'> & { active: boolean }>;

export const DIRECTIONS = ['IN', 'OUT', 'BOTH'] as const;
export type Direction = (typeof DIRECTIONS)[number];

export interface Category {
  id: string;
  key: string;
  name_de: string;
  name_en: string | null;
  direction: Direction;
  default_area: Area;
  /** Counts for the limit of § 19 UStG; only income. */
  taxable_turnover: boolean;
  /** A sports event (§ 67a AO); only income. */
  sport_event: boolean;
  chart_account: string | null;
  active: boolean;
}

/** The body of POST /api/categories. */
export interface CategoryInput {
  key: string;
  name_de: string;
  name_en: string | null;
  direction: Direction;
  default_area: Area;
  taxable_turnover: boolean;
  sport_event: boolean;
  chart_account: string | null;
}

/** The body of PATCH /api/categories/{id}: only the fields that change; key and direction never. */
export type CategoryPatch = Partial<Omit<CategoryInput, 'key' | 'direction'> & { active: boolean }>;

export interface CostCenter {
  id: string;
  name: string;
  department_id: string | null;
  active: boolean;
}

/** The body of POST /api/cost-centers. */
export interface CostCenterInput {
  name: string;
  department_id: string | null;
  active: boolean;
}

export type CostCenterPatch = Partial<CostCenterInput>;

/** A role of the club (GET /api/roles): only ID and name, never its holders. */
export interface Role {
  id: string;
  name: string;
}

/** The roles that keep an account as a sub cash box (GET /api/sub-cash, PUT /api/accounts/{id}/sub-cash). */
export interface SubCash {
  account_id: string;
  role_ids: string[];
}

/** A department of the club (GET /api/departments): only ID and name. */
export interface Department {
  id: string;
  name: string;
}

/** What a booking is: income, expense or a transfer between two accounts. */
export const BOOK_KINDS = ['IN', 'OUT', 'TRANSFER'] as const;
export type BookKind = (typeof BOOK_KINDS)[number];

/** The kinds of an entry in the cash book (TAKINGS comes with F3a). */
export const ENTRY_KINDS = ['IN', 'OUT', 'TRANSFER_OUT', 'TRANSFER_IN', 'TAKINGS'] as const;
export type EntryKind = (typeof ENTRY_KINDS)[number];

/** Where an entry comes from: by hand, an import, or the count of a cash box. */
export const SOURCES = ['MANUAL', 'IMPORT', 'COUNT'] as const;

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
  area?: Area;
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

/** The states of the setup wizard (vos-setup.v1); open is what a new module has. */
export const SETUP_STATES = ['open', 'later', 'dismissed', 'done'] as const;
export type SetupState = (typeof SETUP_STATES)[number];

/** GET /api/setup: the state of the wizard, each step done or not (read from the data) and the latest open fiscal year. */
export interface SetupInfo {
  state: SetupState;
  steps: { fiscal_year: boolean; accounts: boolean; categories: boolean; settings: boolean };
  year: number | null;
}

/** The lights of the overview (package limits), in this order. */
export const LIGHT_KEYS = ['wgb', 'sport_events', 'small_business_prior', 'small_business_current', 'timely_use'] as const;
export type LightKey = (typeof LIGHT_KEYS)[number];
export const LIGHT_STATES = ['green', 'yellow', 'red', 'grey', 'off'] as const;
export type LightState = (typeof LIGHT_STATES)[number];
export const LIGHT_REASONS = ['no_limits', 'prior_year_missing', 'next_year_no_small_business'] as const;
export type LightReason = (typeof LIGHT_REASONS)[number];
/** The notes of every overview. */
export const OVERVIEW_NOTES = ['no_tax_advice', 'no_depreciation', 'vat_not_in_module'] as const;
export type OverviewNote = (typeof OVERVIEW_NOTES)[number];

/** A light to a tax limit: the state, why, the basis and, unless grey or off, the limit. */
export interface Light {
  key: LightKey;
  state: LightState;
  reason: LightReason | null;
  basis_cents: number;
  limit_cents: number | null;
  law: string;
  limits_year: number | null;
}

/** An account in the overview: opening (0 and opening_missing without one) plus income less expense is closing. */
export interface AccountBalance {
  id: string;
  code: string;
  name: string;
  kind: AccountKind;
  opening_cents: number;
  opening_missing: boolean;
  in_cents: number;
  out_cents: number;
  closing_cents: number;
}

export interface AreaSum {
  area: Area;
  in_cents: number;
  out_cents: number;
  surplus_cents: number;
}

export interface CategorySum {
  area: Area;
  category_id: string;
  key: string;
  name_de: string;
  name_en: string | null;
  in_cents: number;
  out_cents: number;
}

/** A cost centre in the overview; id and name null are the lines without one (last). */
export interface CostCenterSum {
  cost_center_id: string | null;
  name: string | null;
  in_cents: number;
  out_cents: number;
}

/** GET /api/years/{year}/overview (F1d). */
export interface Overview {
  year: number;
  state: string;
  /** Today in Europe/Berlin (YYYY-MM-DD). */
  as_of: string;
  chain: { head: string; count: number; broken_at: number | null };
  accounts: AccountBalance[];
  /** Always the four areas, in the order of AREAS. */
  areas: AreaSum[];
  categories: CategorySum[];
  cost_centers: CostCenterSum[];
  totals: { in_cents: number; out_cents: number; surplus_cents: number };
  transfers_cents: number;
  lights: Light[];
  notes: OverviewNote[];
}

/** GET /api/accounts/{id}/count?day=: the balance of a cash box at the end of day as the cash book has it. */
export interface CountPreview {
  account_id: string;
  mode: CashMode;
  day: string;
  opening_cents: number;
  in_cents: number;
  takings_cents: number;
  out_cents: number;
  transfer_in_cents: number;
  transfer_out_cents: number;
  book_cents: number;
  /** The newest day the account was counted on, null before the first count. */
  last_counted_on: string | null;
  denominations: number[];
}

/** The entry a count booked. */
export interface CountEntry {
  id: string;
  doc_no: string;
  kind: EntryKind;
}

/** A count of a cash box (GET /api/accounts/{id}/counts). */
export interface Count {
  id: string;
  account_id: string;
  counted_on: string;
  mode: CashMode;
  /** Pieces by denomination in cents ("50000": 2), all 15. */
  denominations: Record<string, number>;
  counted_cents: number;
  book_cents: number;
  diff_cents: number;
  entry: CountEntry | null;
  reason: string | null;
  created_at: string;
  hash: string;
}

/** The body of POST /api/accounts/{id}/counts. */
export interface CountInput {
  counted_on: string;
  /** Only the denominations with pieces. */
  denominations: Record<string, number>;
  book_cents: number;
  lines?: LineInput[];
  reason?: string;
}

/** The keys of the checklist of a closing, in the order of the server (store/closing.go). */
export const CHECK_KEYS = [
  'year_ended',
  'previous_closed',
  'restore_confirmed',
  'chain_complete',
  'counts_intact',
  'cash_counted',
  'no_drafts',
  'carry_possible',
] as const;
export type CheckKey = (typeof CHECK_KEYS)[number];

/** What a closing locks in its year (ClosingLocks). */
export const CLOSING_LOCKS = ['entries', 'reversals', 'counts', 'drafts', 'openings'] as const;

/** The states of a request to reopen a year. */
export const REOPEN_STATES = ['PENDING', 'CONFIRMED', 'DECLINED', 'WITHDRAWN', 'EXPIRED'] as const;
export type ReopenState = (typeof REOPEN_STATES)[number];

/** Why no request to reopen can be made now (reopen_blocked). */
export const REOPEN_BLOCKS = ['year_open', 'audited', 'next_year_closed', 'pending'] as const;

/** A point of the checklist with the accounts and other IDs (counts, drafts) it concerns. */
export interface CheckItem {
  key: string;
  ok: boolean;
  accounts: string[] | null;
  ids: string[] | null;
}

/** A bank account whose closing balance is confirmed with the statement of 31 December. */
export interface BankBalance {
  account_id: string;
  closing_cents: number;
}

/** What the closing does to the opening balance of the next year of an account. */
export interface ClosingCarry {
  account_id: string;
  current_cents: number | null;
  current_source: string | null;
  carried_cents: number;
  conflict: boolean;
}

/** The closing balance of an account in a closing, with the confirmed statement of a bank account. */
export interface ClosingBalance {
  account_id: string;
  closing_cents: number;
  statement_cents?: number;
}

/** A closing of a fiscal year; the person is never shown. */
export interface YearClosing {
  id: string;
  year: number;
  closed_at: string;
  chain_head: string;
  entry_count: number;
  counts_sha256: string;
  count_count: number;
  balances: ClosingBalance[] | null;
  checklist_sha256: string;
}

/** A request to reopen a closed year; mine marks the session's own, the person is never shown. */
export interface Reopening {
  id: string;
  year: number;
  closing_id: string;
  state: ReopenState;
  reason: string;
  requested_at: string;
  expires_at: string;
  decided_at: string | null;
  mine: boolean;
}

/** GET /api/years/{year}/closing. */
export interface YearChecklist {
  year: number;
  state: string;
  checks: CheckItem[];
  bank: BankBalance[] | null;
  locks: string[] | null;
  carry: ClosingCarry[] | null;
  next_year_created: boolean;
  chain_head: string;
  entry_count: number;
  count_count: number;
  counts_sha256: string;
  checklist_sha256: string;
  closings: YearClosing[] | null;
  reopenings: Reopening[] | null;
  reopen_blocked: string | null;
}

/** The body of POST /api/years/{year}/close. */
export interface CloseInput {
  confirm: true;
  checklist_sha256: string;
  bank: { account_id: string; statement_cents: number }[];
}
