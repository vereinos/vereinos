// The shapes of the API of the module (modules/finanzen/README.md).

export const RIGHT_READ = 'finanzen.lesen';
export const RIGHT_BOOK = 'finanzen.buchen';
export const RIGHT_CLOSE = 'finanzen.abschliessen';
export const RIGHT_CONFIRM = 'finanzen.bestaetigen';
export const RIGHT_SETUP = 'finanzen.einrichten';
export const RIGHT_SUB_CASH = 'finanzen.teilkasse';
export const RIGHT_AUDIT = 'finanzen.pruefen';

/** GET /api/me: no name of a person, no subject, no account. */
export interface Me {
  rights: string[];
  coreUrl: string;
  /** Today in Europe/Berlin (YYYY-MM-DD), as the server counts it. */
  today: string;
  /**
   * The name of the club for the printouts, "" when the core gives none
   * (an older core, or it did not answer).
   */
  clubName: string;
  /**
   * The accounts of the sub cash boxes of the session, with
   * finanzen.teilkasse (alone or beside finanzen.lesen); missing when the
   * core did not tell the roles.
   */
  sub_cash?: { account_ids: string[] };
  /** Whether a reversal needs a second person (settings.four_eyes); also for a sub cash box alone, which may not read the settings. */
  four_eyes: boolean;
  /** Whether a waiting approval reaches the role for notifications: false without sender or after the core refused the last one (F4d-v). */
  approval_notice: boolean;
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
  /** A reversal takes effect only when another account confirms it (F4d). */
  four_eyes: boolean;
  /** The template of categories applied last, null before the first. */
  template: string | null;
  created_at: string;
  updated_at: string | null;
  key_state: KeyState;
  restore_pending: boolean;
}

/** The body of PUT /api/settings; notify_role null is the default role, four_eyes missing keeps the switch. */
export interface SettingsInput {
  small_business: boolean;
  notify_role: string | null;
  four_eyes?: boolean;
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

/** The body of POST /api/festkassen: an open till and its change money from from_account_id (0: the account only). */
export interface FestkasseInput {
  code: string;
  name: string;
  default_area: Area;
  from_account_id: string;
  amount_cents: number;
  booked_on: string;
}

/** The answer of opening or closing a cash box: the account and the entries of its transfer (none at 0). */
export interface CashBoxResult {
  account: Account;
  entries: Entry[];
}

/** Opening or closing a cash box: done (200/201), or with four eyes the approval waiting for a second person (202). */
export type CashBoxAnswer = (CashBoxResult & { approval?: undefined }) | { approval: Approval; notified: boolean };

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
  /** The account of the other half of a transfer, if the session may see it; null otherwise, then never an own cash box (F3c-iv). */
  pair_account_id: string | null;
  reverses_id: string | null;
  reversed_by_id: string | null;
  source: (typeof SOURCES)[number];
  late: boolean;
  lines: Line[];
  /** Marks the entry of a carry correction of the closing of closed_year (F4a-iii); null for any other. */
  carry_correction?: EntryCarry | null;
}

/** A carry correction as GET /api/entries shows it: the opening balance before (from) and after (to). */
export interface EntryCarry {
  closed_year: number;
  reason: string;
  from_cents: number;
  to_cents: number;
}

/** A carry correction in a closing and the overview: amount_cents with sign (an income positive). */
export interface CarryCorrection {
  account_id: string;
  entry_id: string;
  doc_no: string;
  amount_cents: number;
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
  carry_corrections?: CarryCorrection[] | null;
  /** The audit note of the year (F4b); null without one. The cash report then carries the note instead of "Entwurf". */
  audit?: { audited_on: string; result: string } | null;
  /** The highest adopted budget against these sums (F5-iii); null without one, a draft is never compared. */
  budget?: BudgetComparison | null;
}

/** Planned (whole year), actual and actual − planned of income, expense and surplus. */
export interface BudgetFigures {
  planned_in_cents: number;
  planned_out_cents: number;
  planned_surplus_cents: number;
  in_cents: number;
  out_cents: number;
  surplus_cents: number;
  diff_in_cents: number;
  diff_out_cents: number;
  diff_surplus_cents: number;
}

/** A category of an area with a planned line or actual figures; planned_in/planned_out false: not planned, planned 0. */
export interface BudgetCompareLine {
  area: Area;
  category_id: string;
  key: string;
  name_de: string;
  name_en: string | null;
  planned_in_cents: number;
  planned_out_cents: number;
  in_cents: number;
  out_cents: number;
  diff_in_cents: number;
  diff_out_cents: number;
  planned_in: boolean;
  planned_out: boolean;
}

/** Overview.budget: the compared version (no reference, no account of a person), its lines, the four areas and the year. */
export interface BudgetComparison {
  budget_id: string;
  version: number;
  adopted_on: string;
  adopted_body: BudgetBody;
  lines: BudgetCompareLine[];
  areas: (BudgetFigures & { area: Area })[];
  totals: BudgetFigures;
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
  'inbox_clear',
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
  /** Current minus carried; the amount of a carry correction (F4a-iii). */
  difference_cents?: number;
  /** The conflict can be resolved by a carry correction of the closing. */
  correctable?: boolean;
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
  /** Only in the answer of POST …/close. */
  carry_corrections?: CarryCorrection[];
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
  /** The numbers of inbox_clear by the list that shows them; a NEW row with an open conflict is in both. Not part of checklist_sha256. */
  inbox?: { new: string[] | null; conflicts: string[] | null };
  /** Module IDs of the connected sources whose last fetch failed; a hint only, not part of checklist_sha256. */
  disturbed_sources?: string[] | null;
}

/** The body of POST /api/years/{year}/close. */
export interface CloseInput {
  confirm: true;
  checklist_sha256: string;
  bank: { account_id: string; statement_cents: number }[];
  corrections?: { account_id: string; area: Area; reason: string }[];
}

/** A list of the audit page: at most 1000 items, count all of them, truncated when items lacks some. */
export interface AuditList<T> {
  items: T[] | null;
  count: number;
  truncated: boolean;
}

/** The last closing of the year; head_matches: the head of the chain today is the one of the closing. */
export interface AuditClosing {
  id: string;
  closed_at: string;
  chain_head: string;
  entry_count: number;
  count_count: number;
  head_matches: boolean;
  /** The entries of the carry corrections the closings of the year booked in year + 1. */
  carry_doc_nos?: string[];
}

/** A carry correction on January 1st of the year with its reason; amount_cents with sign. */
export interface AuditCarryCorrection {
  doc_no: string;
  account_id: string;
  closed_year: number;
  amount_cents: number;
  from_cents: number;
  to_cents: number;
  reason: string;
}

/** Numbers of an account no entry has; after_restore: a restore explains them. */
export interface NumberGap {
  account_id: string;
  from: number;
  to: number;
  after_restore: boolean;
}

/** The check of the chain of a year (store.ChainResult). */
export interface AuditChain {
  state: string;
  broken_at: number | null;
  head: string;
  count: number;
  gaps: NumberGap[] | null;
  counts_state: string;
  counts_broken: string[] | null;
}

export interface AuditReversal {
  doc_no: string;
  account_id: string;
  booked_on: string;
  amount_cents: number;
  reverses_doc_no: string;
  reason: string;
}

/** A count of a ledger cash box with a difference (the witness comes with F3a-ii and is not shown). */
export interface AuditDifference {
  count_id: string;
  account_id: string;
  counted_on: string;
  diff_cents: number;
  reason: string | null;
  entry_doc_no: string | null;
}

export interface AuditLate {
  doc_no: string;
  account_id: string;
  booked_on: string;
  written_on: string;
  days: number;
  /** A half of the return of a cash box closed later than its count; missing otherwise. */
  closing?: boolean;
}

/** The closings after the first and the confirmed requests to reopen, without a person. */
export interface AuditReopenings {
  count: number;
  closed_at: string[] | null;
  requests?: { requested_at: string; reason: string; confirmed_at: string }[];
}

/** A row of the audit log without a person. */
export interface AuditChange {
  at: string;
  action: string;
  object_id: string;
  detail: string;
}

export interface AuditImport {
  account_id: string;
  count: number;
  sum_cents: number;
}

/** The rules of "Zur Durchsicht" (store.HintCashDifferenceCategory, store.HintTransferBeforeCount). */
export const AUDIT_HINT_RULES = ['CASH_DIFFERENCE_CATEGORY', 'TRANSFER_BEFORE_COUNT'] as const;
export type AuditHintRule = (typeof AUDIT_HINT_RULES)[number];

/**
 * An entry "Zur Durchsicht": computed on every call, outside the facts and
 * facts_sha256, no person and no text. amount_cents with sign (an income
 * positive); to_account_id and counted_on only for TRANSFER_BEFORE_COUNT.
 */
export interface AuditHint {
  rule: AuditHintRule;
  doc_no: string;
  account_id: string;
  booked_on: string;
  amount_cents: number;
  to_account_id?: string;
  counted_on?: string;
}

/** An entry of the sample; doc_no is filled when it is shown. */
export interface AuditSample {
  account_id: string;
  number: number;
  doc_no?: string;
}

/** A signature: the name the auditor typed, the rights held besides finanzen.pruefen, the time; never a person ID. */
export interface AuditSignature {
  display_name: string;
  held_rights: string[] | null;
  signed_at: string;
}

/** The results, discharges of an audit. */
export const AUDIT_RESULTS = ['CLEAN', 'FINDINGS'] as const;
export type AuditResult = (typeof AUDIT_RESULTS)[number];
export const DISCHARGES = ['YES', 'NO', 'NONE'] as const;
export type Discharge = (typeof DISCHARGES)[number];

/** The actions of the audit log the audit page lists as changes. */
export const AUDIT_CHANGE_ACTIONS = ['ACCOUNT_CHANGED', 'SCOPE_CHANGED', 'OPENING_SET', 'RESTORE_ACK', 'SETTINGS_CHANGED'] as const;

/** The rights of the module the report names besides finanzen.pruefen (store.AuditorRights). */
export const AUDITOR_RIGHTS = ['finanzen.buchen', 'finanzen.abschliessen', 'finanzen.bestaetigen', 'finanzen.einrichten'] as const;

/** A draft of the audit note with its sample and signatures, oldest first. */
export interface AuditDraft {
  id: string;
  year: number;
  closing_id: string;
  created_at: string;
  audited_on: string;
  result: AuditResult;
  findings: string | null;
  discharge: Discharge;
  auditors_expected: number;
  snapshot_sha256: string;
  sample: AuditSample[] | null;
  state: string;
  signatures: AuditSignature[] | null;
}

/** The audit note of a year: unchangeable, it locks reopening the year. */
export interface AuditNote {
  id: string;
  year: number;
  audit_draft_id: string;
  audited_on: string;
  auditors: AuditSignature[] | null;
  result: AuditResult;
  findings: string | null;
  discharge: Discharge;
  snapshot_sha256: string;
  chain_head: string;
  closing_id: string;
  created_at: string;
}

/** GET /api/years/{year}/audit: the facts, their hash, the open draft, the note and the part of the session. */
export interface AuditPage {
  year: number;
  closing: AuditClosing | null;
  chain: AuditChain;
  reversals: AuditList<AuditReversal>;
  differences: AuditList<AuditDifference>;
  late: AuditList<AuditLate>;
  reopenings: AuditReopenings;
  changes: AuditList<AuditChange>;
  imports: AuditList<AuditImport>;
  carry_corrections?: AuditCarryCorrection[];
  facts_sha256: string;
  hints: AuditList<AuditHint>;
  draft: AuditDraft | null;
  audit: AuditNote | null;
  me: { conflict: boolean; held_rights: string[] | null; signed: boolean };
}

/** The body of POST /api/years/{year}/audit/drafts; findings only with FINDINGS. */
export interface AuditDraftInput {
  confirm: true;
  facts_sha256: string;
  audited_on: string;
  result: AuditResult;
  findings?: string;
  discharge: Discharge;
  auditors_expected: number;
}

/** The bodies that adopt a budget (store.BodyMembersMeeting …). */
export const BUDGET_BODIES = ['MEMBERS_MEETING', 'BOARD', 'OTHER'] as const;
export type BudgetBody = (typeof BUDGET_BODIES)[number];
/** The states of a version; "gültig" is the highest ADOPTED one (Budgets.current), no state of its own. */
export const BUDGET_STATES = ['DRAFT', 'ADOPTED'] as const;
export type BudgetState = (typeof BUDGET_STATES)[number];

/** A version of the budget of a year without its lines (F5-i); no account of a person. */
export interface Budget {
  id: string;
  year: number;
  version: number;
  state: BudgetState;
  adopted_on: string | null;
  adopted_body: BudgetBody | null;
  adopted_ref: string | null;
  created_at: string;
  adopted_at: string | null;
  in_cents: number;
  out_cents: number;
  lines_sha256: string;
}

/** A planned amount of a category, area and direction, with the key and names of the category. */
export interface BudgetLine {
  category_id: string;
  key: string;
  name_de: string;
  name_en: string | null;
  area: Area;
  direction: 'IN' | 'OUT';
  amount_cents: number;
}

/** The planned income and expense of an area. */
export interface BudgetAreaSum {
  area: Area;
  in_cents: number;
  out_cents: number;
}

/** GET /api/budgets/{id}: a version with its lines and the sums of the four areas. */
export interface BudgetDetail extends Budget {
  lines: BudgetLine[];
  areas: BudgetAreaSum[];
}

/** GET /api/years/{year}/budgets: every version, oldest first, and the ID of the valid one (null without). */
export interface Budgets {
  year: number;
  /** false for the year right after the last fiscal year, not opened yet. */
  opened: boolean;
  budgets: Budget[];
  current: string | null;
}

/** A line of PUT /api/budgets/{id}/lines. */
export type BudgetLineInput = Pick<BudgetLine, 'category_id' | 'area' | 'direction' | 'amount_cents'>;

/** The body of POST /api/budgets/{id}/adopt; adopted_ref is left out when empty. */
export interface AdoptInput {
  confirm: true;
  adopted_on: string;
  adopted_body: BudgetBody;
  adopted_ref?: string;
  lines_sha256: string;
}

/** The kinds of a reserve, § 62 Abs. 1 Nr. 1–3 AO, in the order of the list (store.ReserveKinds). */
export const RESERVE_KINDS = ['PURPOSE', 'REPLACEMENT', 'FREE'] as const;
export type ReserveKind = (typeof RESERVE_KINDS)[number];
/** The kinds of a move of a reserve: an allocation adds, a release takes away. */
export const RESERVE_MOVE_KINDS = ['ALLOCATE', 'RELEASE'] as const;
export type ReserveMoveKind = (typeof RESERVE_MOVE_KINDS)[number];
/** The hints of the list of a year (codes only, never a lock): of the year, of a reserve (no_plan), of a move (late_allocation). */
export const HINT_CODES = ['timely_use_exempt', 'free_cap', 'replacement_cap', 'exceeds_funds', 'no_plan', 'late_allocation'] as const;

/** The state on January 1st, the allocations and releases of a year (reversals subtracted) and the state on December 31st, in cents. */
export interface ReserveFigures {
  opening_cents: number;
  allocated_cents: number;
  released_cents: number;
  closing_cents: number;
}

/** A reserve without its moves (F6-i); no account of a person. hints holds no_plan or nothing. */
export interface Reserve {
  id: string;
  kind: ReserveKind;
  name: string;
  purpose: string;
  planned_year: number | null;
  created_year: number;
  created_at: string;
  has_moves: boolean;
  hints: string[];
}

/**
 * A move; a reversal has reverses_id and reason and no decision, an original that was reversed reversed_by.
 * after_audit: recorded after the audit note of its year was written (F6-iii); a mark, no tax hint.
 */
export interface ReserveMove {
  id: string;
  reserve_id: string;
  year: number;
  kind: ReserveMoveKind;
  amount_cents: number;
  decided_on: string | null;
  decided_body: BudgetBody | null;
  decided_ref: string | null;
  reverses_id: string | null;
  reversed_by: string | null;
  reason: string | null;
  recorded_at: string;
  after_audit: boolean;
  hints: string[];
}

/** The figures of a reserve in one year (F6-iii). */
export interface ReserveYearFigures extends ReserveFigures {
  year: number;
}

/** GET /api/reserves/{id}: the reserve with every move (oldest year first), its balance after all of them and the figures of every year from the first move to the last; years is empty without a move. */
export interface ReserveDetail extends Reserve {
  balance_cents: number;
  moves: ReserveMove[];
  years: ReserveYearFigures[];
}

/** A reserve in the list of a year with its figures and the moves of the year. */
export interface ReserveInYear extends Reserve, ReserveFigures {
  moves: ReserveMove[];
}

/** GET /api/years/{year}/reserves: the reserves by kind and name, their sums, the closing balances of every account together and the hints of the year. */
export interface ReserveYear {
  year: number;
  reserves: ReserveInYear[];
  totals: ReserveFigures;
  funds_cents: number;
  hints: string[];
}

/** The body of POST /api/reserves; planned_year is left out when empty. */
export interface ReserveInput {
  kind: ReserveKind;
  name: string;
  purpose: string;
  planned_year?: number;
}

/** The body of POST /api/reserves/{id}/moves; decided_ref is left out when empty. */
export interface ReserveMoveInput {
  confirm: true;
  year: number;
  kind: ReserveMoveKind;
  amount_cents: number;
  decided_on: string;
  decided_body: BudgetBody;
  decided_ref?: string;
}

/** The states of an approval (store.ApprovalStates), in the order of a filter. */
export const APPROVAL_STATES = ['PENDING', 'CONFIRMED', 'DECLINED', 'WITHDRAWN', 'EXPIRED'] as const;
export type ApprovalState = (typeof APPROVAL_STATES)[number];

/** The actions of an approval (store.Action*); the server may know more. */
export const ACTION_REVERSE = 'REVERSE';
export const ACTION_FOUR_EYES_OFF = 'FOUR_EYES_OFF';
export const ACTION_CLOSE_YEAR = 'CLOSE_YEAR';
export const ACTION_OPEN_CASH_BOX = 'OPEN_CASH_BOX';
export const ACTION_CLOSE_CASH_BOX = 'CLOSE_CASH_BOX';
export const ACTION_ACCOUNT_CHANGE = 'ACCOUNT_CHANGE';
export const ACTION_COUNT_DIFFERENCE = 'COUNT_DIFFERENCE';
export const ACTION_SETTING_CHANGE = 'SETTING_CHANGE';

/**
 * The content of an approval of a change of a setting (action
 * SETTING_CHANGE, F4d-ix): for now field notify_role; before is the
 * stored role it is bound to, after the role that takes effect, each
 * null for the default role.
 */
export interface SettingChangePayload {
  action: string;
  field: string;
  before: string | null;
  after: string | null;
}

/**
 * The content of an approval of a count with a difference (action
 * COUNT_DIFFERENCE, F4d-vii): the whole count of a cash box with single
 * entries. mode, book_cents and last_count_id are what it is bound to;
 * the lines name categories by ID (Approval.categories has their names).
 */
export interface CountDifferencePayload {
  action: string;
  account_id: string;
  counted_on: string;
  mode: CashMode;
  /** Pieces by denomination in cents, all 15. */
  denominations: Record<string, number>;
  counted_cents: number;
  book_cents: number;
  diff_cents: number;
  last_count_id: string | null;
  lines: { area: string; category_id: string; cost_center_id: string | null; amount_cents: number }[];
  reason: string;
}

/** The fields of an ACCOUNT_CHANGE (F4d-vi, store.Field*). */
export const ACCOUNT_CHANGE_FIELDS = ['CREATE', 'ACTIVE', 'CASH_MODE', 'SUB_CASH', 'OPENING'] as const;
export type AccountChangeField = (typeof ACCOUNT_CHANGE_FIELDS)[number];

/** A role of a sub cash box in an ACCOUNT_CHANGE of SUB_CASH, with its name at the core when it was requested ("" when unknown). */
export interface RoleName {
  role_id: string;
  name: string;
}

/**
 * The content of an approval of a change of an account (action
 * ACCOUNT_CHANGE): before is the state it is bound to, after what takes
 * effect; by field CREATE (after AccountInput), ACTIVE (true → false,
 * with the balance), CASH_MODE, SUB_CASH (roles) or OPENING (cents or
 * null, with year). Unused parts are null.
 */
export interface AccountChangePayload {
  action: string;
  code: string;
  account_id: string | null;
  field: AccountChangeField | string;
  year: number | null;
  before: unknown;
  after: unknown;
  balance_cents: number | null;
  /** ACTIVE only: the balance at the end of every open fiscal year, the rest of the check value. */
  open_balances: { year: number; balance_cents: number }[] | null;
}

/** A change of an account with four eyes on (202): the approval waiting for a second person. */
export interface AccountRequested {
  approval: Approval;
  notified: boolean;
}

/** Whether an answer of a route on accounts is the approval of four eyes (202). */
export function isRequested(x: unknown): x is AccountRequested {
  return typeof x === 'object' && x !== null && 'approval' in x;
}

/** The content of an approval of a reversal (action REVERSE). */
export interface ReversePayload {
  action: string;
  entry_id: string;
  booked_on: string;
  reason: string;
}

/** The content of an approval of a closing (action CLOSE_YEAR): the statements and carry corrections as requested. */
export interface CloseYearPayload {
  action: string;
  year: number;
  checklist_sha256: string;
  bank: { account_id: string; statement_cents: number }[];
  corrections: { account_id: string; area: string; reason: string }[];
}

/** The content of an approval of opening a cash box (action OPEN_CASH_BOX): the cash box and its change money as requested. */
export interface OpenCashBoxPayload {
  action: string;
  code: string;
  name: string;
  default_area: string;
  from_account_id: string;
  amount_cents: number;
  booked_on: string;
}

/** The content of an approval of closing a cash box (action CLOSE_CASH_BOX): count_id and amount_cents are the state it is bound to. */
export interface CloseCashBoxPayload {
  action: string;
  account_id: string;
  to_account_id: string;
  day: string;
  count_id: string;
  amount_cents: number;
}

/** GET /api/approvals/waiting: counts only, no ID, amount, account or person. */
export interface Waiting {
  /** Approvals of other accounts by action that a right of the session could decide with finanzen.lesen. */
  waiting: { action: string; count: number }[];
  /** The session's own waiting requests. */
  mine: number;
}

/**
 * An approval (F4d) as GET /api/approvals shows it: the content to
 * confirm with its SHA-256, no person; mine marks the session's own.
 */
export interface Approval {
  id: string;
  action: string;
  object_id: string;
  /** By action: ReversePayload, CloseYearPayload, OpenCashBoxPayload, CloseCashBoxPayload, AccountChangePayload, CountDifferencePayload, SettingChangePayload, {action} for FOUR_EYES_OFF; read it only after checking action. */
  payload: ReversePayload | CloseYearPayload | OpenCashBoxPayload | CloseCashBoxPayload | AccountChangePayload | CountDifferencePayload | SettingChangePayload | { action: string };
  payload_sha256: string;
  state: ApprovalState;
  requested_at: string;
  expires_at: string;
  decided_at: string | null;
  mine: boolean;
  /** The code of the cash box of OPEN_CASH_BOX, CLOSE_CASH_BOX and COUNT_DIFFERENCE. */
  cash_box?: string;
  /** COUNT_DIFFERENCE: the names of the categories of its lines by ID. */
  categories?: Record<string, { de: string; en: string | null }>;
}

/** PUT /api/settings with four eyes on switching it off or naming another role for notifications (202): the settings saved and the approval FOUR_EYES_OFF or SETTING_CHANGE. */
export interface SettingsRequested {
  settings: Settings;
  approval: Approval;
  /** Whether the core took the notification to the role for notifications. */
  notified: boolean;
}

/** POST /api/years/{year}/close: the closing (200), or with four eyes the approval CLOSE_YEAR (202). */
export type CloseResult = YearClosing | { approval: Approval; notified: boolean };

/** POST /api/entries/{id}/reverse: the reversals (201), or with four eyes the approval waiting for a second person (202). */
export type ReverseResult = { entries: Entry[]; approval?: undefined } | { approval: Approval; notified: boolean; entries?: undefined };

/** The states of a proposal of the ledger inbox (F8). */
export const INBOX_STATES = ['NEW', 'BOOKED', 'MATCHED', 'IGNORED', 'SUPERSEDED'] as const;
export type InboxState = (typeof INBOX_STATES)[number];

/** The fixed reasons to ignore a proposal (POST /api/inbox/{n}/ignore). */
export const IGNORE_REASONS = ['booked_by_hand', 'not_ours', 'no_change', 'source_error'] as const;
export type IgnoreReason = (typeof IGNORE_REASONS)[number];

/** last_error of a source and the error of a fetch result: storage is the treasury's own database, no fault of the source. */
export const SOURCE_ERRORS = ['invalid', 'unavailable', 'missing', 'storage'] as const;
export type SourceError = (typeof SOURCE_ERRORS)[number];

/** A name of the core in German and English. */
export interface LedgerName {
  de: string;
  en: string;
}

/** A kind of entries a source delivers. */
export interface LedgerKind {
  kind: string;
  name: LedgerName;
  personal: boolean;
}

/** A source as the core lists it (available, not connected yet). */
export interface CoreSource {
  module: string;
  name: LedgerName;
  reachable: boolean;
  kinds: LedgerKind[];
}

/** A connected source of GET /api/inbox/sources: name, kinds and reachable are null when the core did not answer, reachable false when it no longer lists it. */
export interface InboxSource {
  module: string;
  cutoff_on: string;
  connected_at: string;
  cursor: number;
  head: number;
  last_ok_at: string | null;
  last_error: string | null;
  failures: number;
  failing_since: string | null;
  notified_at: string | null;
  reset_at: string | null;
  /** Proposals by state. */
  counts: Partial<Record<InboxState, number>> | null;
  /** Conflicts not yet decided. */
  conflicts: number;
  /** A proposal of the source is booked or linked: its cutoff stays (F8-ii-b). */
  cutoff_fixed: boolean;
  /** Set while the source is disconnected (F8-ii-d): not fetched, not reconciled. */
  disconnected_at: string | null;
  name: LedgerName | null;
  kinds: LedgerKind[] | null;
  reachable: boolean | null;
}

/** POST /api/inbox/sources/{module}/disconnect: the open proposals it ignored. */
export interface Disconnected {
  ignored: number;
}

/** GET /api/inbox/sources. */
export interface InboxSources {
  sources: InboxSource[];
  available: CoreSource[];
  /** January 1st of the earliest open year; null without an open year. */
  cutoff_default: string | null;
}

/** GET /api/inbox/summary: what waits in the ledger inbox. */
export interface InboxSummary {
  open: number;
  conflicts: number;
}

/** What "Jetzt abholen" did with one source. */
export interface FetchResult {
  module: string;
  stored: number;
  ignored: number;
  superseded: number;
  conflicts: number;
  more: boolean;
  error?: string;
}

/** A proposal of the ledger inbox: the entry of the source and its state. Texts are data of the source. */
export interface InboxItem {
  n: number;
  source: string;
  id: string;
  rev: number;
  kind: string;
  date: string;
  direction: 'IN' | 'OUT';
  amount_cents: number;
  account_hint: 'BANK' | 'CASH';
  area_hint: Area | null;
  category_hint: string | null;
  text: string;
  count: number;
  /** SEPA identifiers and the key of the bank line; the page shows only line_key. */
  bank_ref: { line_key?: string } | null;
  reverses: string | null;
  doc_ref: string | null;
  payload_sha256: string;
  state: InboxState;
  reason: string | null;
  entry_id: string | null;
  decided_at: string | null;
  conflict_sha256: string | null;
  /** The version that differed under the same id and revision. */
  conflict_payload: Record<string, unknown> | null;
  conflict_at: string | null;
  conflict_decided_at: string | null;
  fetched_at: string;
  retain_until: string;
}

/** GET /api/inbox: a page by n. */
export interface InboxPage {
  entries: InboxItem[];
  more: boolean;
}

/** An entry a proposal points to: the one of its line_key, or a possible duplicate. */
export interface EntryMatch {
  id: string;
  doc_no: string;
  account_id: string;
  booked_on: string;
}

/** An entry a proposal can be linked with (GET /api/inbox/{n}/candidates, F8-iii-b). */
export interface InboxCandidate extends EntryMatch {
  kind: EntryKind;
  amount_cents: number;
  text: string;
}

/** GET /api/inbox/{n}/candidates: at most limit entries, more when further ones fit. */
export interface InboxCandidates {
  entries: InboxCandidate[];
  more: boolean;
}

/** The line a proposal suggests: the whole amount. */
export interface ProposalLine {
  area: Area | null;
  category_id: string | null;
  cost_center_id: string | null;
  amount_cents: number;
}

/** What GET /api/inbox/{n} suggests to book, and why it cannot be decided (locked). */
export interface Proposal {
  account_id: string | null;
  kind: 'IN' | 'OUT';
  /** null when the year of the entry is closed or its day lies ahead. */
  booked_on: string | null;
  closed_year: boolean;
  future: boolean;
  text: string;
  lines: ProposalLine[];
  line_key_entry: EntryMatch | null;
  duplicates: EntryMatch[];
  /**
   * The entry of a booked revision to reverse first (F8-iii-b leads through it). approval_pending: an
   * approval REVERSE of the entry is open and not expired; approval_id its id, only for one who may
   * decide it (buchen or bestaetigen), else null.
   */
  reverse: { entry_id: string; reversed_by_id: string | null; approval_id: string | null; approval_pending: boolean } | null;
  locked: 'decided' | 'conflict' | 'old_rev' | null;
}

/** GET /api/inbox/{n}. */
export interface InboxProposal extends InboxItem {
  proposal: Proposal;
  /** For a proposal a person ignored: "ok" if the ignore can be taken back, else why not; null for any other (F8-ii-b). */
  reopen: ReopenWhy | 'ok' | null;
  /** For a linked proposal: "ok" if the link can be removed, else why not; null for any other (F8-ii-e). */
  unlink: UnlinkWhy | 'ok' | null;
  /** For unlink newer_rev or reversed: the row that took over (the newer revision, the reversal), where the page leads on. */
  unlink_next: { n: number; state: InboxState } | null;
}

/** Why an ignore cannot be taken back. */
export const REOPEN_WHY = ['newer_rev', 'reversed', 'before_cutoff'] as const;
export type ReopenWhy = (typeof REOPEN_WHY)[number];

/** Why a link cannot be removed. */
export const UNLINK_WHY = ['newer_rev', 'reversed', 'closed_year'] as const;
export type UnlinkWhy = (typeof UNLINK_WHY)[number];

/** POST /api/inbox/sources/{module}/cutoff: what the change of the cutoff does (with preview) or did. */
export interface CutoffChange {
  cutoff_on: string;
  /** Open proposals that go to "Ignoriert" before the cutoff. */
  ignored: number;
  /** Entries proposed again. */
  reopened: number;
  /** Rows a newer state or a reversal of the source settles. */
  superseded: number;
}

/** The answer of a decision: the row after it and, for a booking, the entry. */
export interface InboxDecision {
  item: InboxItem;
  entry: Entry | null;
}

/** POST /api/inbox/{n}/book: one line over the whole amount. */
export interface BookInboxBody {
  payload_sha256: string;
  account_id: string;
  booked_on: string;
  text: string;
  lines: { amount_cents: number; area: Area; category_id: string; cost_center_id: string | null }[];
  confirm_duplicate: boolean;
}

/** The verdicts of the reconciliation with the sources (F8-iv), in the order they win. */
export const RECONCILE_VERDICTS = ['no_sources', 'deviations', 'incomplete', 'pending', 'ok'] as const;
export type ReconcileVerdict = (typeof RECONCILE_VERDICTS)[number];

/** The states of a source in the reconciliation: complete, or why its IDs are not all there. */
export const RECONCILE_STATES = ['complete', 'unavailable', 'invalid', 'missing', 'busy', 'too_many', 'changed', 'timeout', 'disconnected'] as const;
export type ReconcileState = (typeof RECONCILE_STATES)[number];

/** The groups of the cash book (with amounts) and those only the source knows (count only), in the order shown. */
export const RECONCILE_CASH_GROUPS = ['booked', 'matched', 'ignored_cutoff', 'ignored', 'open', 'superseded', 'gone'] as const;
export const RECONCILE_SOURCE_GROUPS = ['not_fetched', 'missing_in_cash'] as const;
export type ReconcileCashGroup = (typeof RECONCILE_CASH_GROUPS)[number];
export type ReconcileSourceGroup = (typeof RECONCILE_SOURCE_GROUPS)[number];

export type ReconcileGroups = Record<ReconcileCashGroup, { count: number; in_cents: number; out_cents: number }> & Record<ReconcileSourceGroup, { count: number }>;

/** A row of the cash book the source no longer lists. */
export interface ReconcileGoneItem {
  n: number;
  date: string;
  kind: string;
  direction: 'IN' | 'OUT';
  amount_cents: number;
  state: string;
}

/** One connected source; groups only when its state is complete, name and kinds null when the system does not list it. */
export interface ReconcileSource {
  module: string;
  name: LedgerName | null;
  kinds: LedgerKind[] | null;
  cutoff_on: string;
  state: ReconcileState;
  /** Set in state disconnected (F8-ii-d). */
  disconnected_at: string | null;
  groups: ReconcileGroups | null;
  gone_items: AuditList<ReconcileGoneItem>;
  missing_items: AuditList<{ id: string; rev: number }>;
}

/** GET /api/years/{year}/audit/reconciliation (finanzen.lesen and finanzen.pruefen). */
export interface AuditReconciliation {
  year: number;
  checked_at: string;
  verdict: ReconcileVerdict;
  sources: ReconcileSource[];
}

/** A source of a recorded state (F8-iv-b): no kinds, no lists of entries. */
export type RecordedSource = Pick<ReconcileSource, 'module' | 'name' | 'cutoff_on' | 'state' | 'groups'>;

/** The recorded state of the reconciliation of a year (F8-iv-b); one per year, frozen with the audit draft. */
export interface RecordedReconciliation {
  year: number;
  /** The closing of the year it was recorded for; after a reopening it no longer counts. */
  closing_id: string;
  checked_at: string;
  recorded_at: string;
  verdict: ReconcileVerdict;
  sources: RecordedSource[];
}

// Import of old records from CSV (F1c, UI F2b-ii); codes of modules/finanzen/README.md, "Import Altbestand".

/** The fields of a row in a mapping and in the errors. */
export const IMPORT_COLUMN_FIELDS = ['date', 'text', 'amount', 'income', 'expense', 'account', 'category', 'doc_no'] as const;
export type ImportColumnField = (typeof IMPORT_COLUMN_FIELDS)[number];
export const IMPORT_FIELDS = [...IMPORT_COLUMN_FIELDS, 'target', 'opening', 'end_balance', 'file'] as const;

/** The codes of a row, of an account (line 0) and of the file as a whole. */
export const IMPORT_ROW_CODES = [
  'date_missing',
  'invalid_date',
  'wrong_year',
  'future_date',
  'invalid_amount',
  'both_amounts',
  'negative_amount',
  'amount_too_large',
  'text_missing',
  'text_too_long',
  'invalid_text',
  'formula',
  'unknown_account',
  'account_inactive',
  'unmapped',
  'unknown_category',
  'category_inactive',
  'category_direction',
  'unknown_cost_center',
  'cost_center_inactive',
  'transfer_unpaired',
  'transfer_same_account',
  'transfer_ambiguous',
  'day_counted',
  'cash_negative',
  'rejected',
  'opening_missing',
  'end_balance_missing',
  'no_entries',
] as const;

/** The codes of 422 invalid_file. */
export const IMPORT_FILE_CODES = [
  'file_empty',
  'file_too_large',
  'too_many_rows',
  'too_many_columns',
  'cell_too_long',
  'bad_quotes',
  'header_missing',
  'column_missing',
  'column_duplicate',
] as const;

/** The codes of a failed preview or import (error). */
export const IMPORT_ANSWER_CODES = [
  'invalid_file',
  'import_invalid',
  'end_balance_mismatch',
  'preview_stale',
  'already_imported',
  'year_not_open',
  'year_closed',
  'restore_unconfirmed',
  'import_busy',
  'import_timeout',
] as const;

/** Where a row goes: a category with its area (and cost centre), a transfer, or nowhere. */
export type ImportTarget = { category_id: string; area: Area; cost_center_id?: string } | { transfer: { counter_account_id?: string } } | { skip: true };

/** The mapping as the server takes it (importcsv.Mapping). */
export interface ImportMapping {
  header_line: number;
  columns: Partial<Record<ImportColumnField, string>> & { date: string; text: string };
  decimal: ',' | '.';
  account_id?: string;
  accounts?: Record<string, string>;
  categories?: Record<string, ImportTarget>;
  patterns?: { contains: string; target: ImportTarget }[];
  lines?: { lines: number[]; target: ImportTarget }[];
}

export interface ImportItem {
  line: number;
  booked_on: string;
  kind: 'IN' | 'OUT' | 'TRANSFER_OUT' | 'TRANSFER_IN';
  account_id: string;
  counter_account_id?: string;
  pair_line?: number;
  amount_cents: number;
  text: string;
  category_id?: string;
  area?: Area;
  cost_center_id?: string;
  rule: 'lines' | 'pattern' | 'category';
  pattern_index?: number;
}

export interface ImportRowError {
  line: number;
  field: string;
  code: string;
  account_id?: string;
}

export interface ImportAccount {
  account_id: string;
  code: string;
  required: boolean;
  opening_cents: number | null;
  existing_count: number;
  existing_cents: number;
  import_in_cents: number;
  import_out_cents: number;
  balance_after_cents: number;
  stated_cents: number | null;
  difference_cents: number | null;
}

export interface ImportRef {
  import_id: string;
  created_at: string;
}

/** POST /api/years/{year}/imports/preview: what the import would book; writes nothing. */
export interface ImportPreview {
  digest: string;
  file_sha256: string;
  columns: string[];
  values: { accounts: { value: string; count: number }[]; categories: { value: string; count: number }[] };
  items: ImportItem[];
  skipped: { line: number; reason: 'no_amount' | 'skip' }[];
  errors: ImportRowError[];
  error_count: number;
  accounts: ImportAccount[];
  already_imported: ImportRef | null;
  ready: boolean;
  notice: string;
}

/** POST /api/years/{year}/imports, 201. */
export interface ImportDone {
  import_id: string;
  entries: number;
  transfers: number;
  skipped: number;
}

/** A row of GET /api/years/{year}/imports: no file, no person. */
export interface ImportRow {
  id: string;
  year: number;
  file_sha256: string;
  row_count: number;
  entry_count: number;
  skipped_count: number;
  created_at: string;
}
