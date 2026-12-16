/** The rights of the module (provides.rights in modules/beitraege/module.json). */
export const RIGHT_READ = 'beitraege.lesen';
export const RIGHT_MANAGE = 'beitraege.verwalten';
export const RIGHT_SETUP = 'beitraege.einrichten';
export const RIGHT_COLLECT = 'beitraege.einziehen';

/** GET /api/me: the rights of the session, the public address of the core and today (YYYY-MM-DD) in the time zone of the club. */
export interface Me {
  rights: string[];
  coreUrl: string;
  today: string;
}

export const PERIOD_KINDS = ['YEAR', 'HALF', 'QUARTER', 'MONTH'] as const;
export type PeriodKind = (typeof PERIOD_KINDS)[number];

/** The largest due offset per period kind (store.maxDueOffset). */
export const MAX_DUE_OFFSET: Record<PeriodKind, number> = { YEAR: 364, HALF: 180, QUARTER: 89, MONTH: 27 };

export interface FeeRate {
  id: string;
  fee_type_id: string;
  /** The first of a month, YYYY-MM-01. */
  valid_from: string;
  amount_cents: number;
  period_kind: PeriodKind;
  due_offset_days: number;
}

export type FeeRateInput = Omit<FeeRate, 'id'>;

/** GET /api/fee-types: a fee type of the core with its department and the rate of today. */
export interface FeeType {
  id: string;
  name: string;
  department_id: string;
  department_name: string;
  current_rate: FeeRate | null;
}

/** GET /api/members: a member of the register, live from the core. */
export interface Member {
  member: string;
  given_name: string;
  family_name: string;
  member_number: string | null;
}

export const REDUCTION_KINDS = ['PERCENT', 'FIXED'] as const;
export type ReductionKind = (typeof REDUCTION_KINDS)[number];

export interface Reduction {
  id: string;
  name: string;
  kind: ReductionKind;
  /** Percent 1–100 or cents. */
  value: number;
  needs_proof: boolean;
}

export type ReductionInput = Omit<Reduction, 'id'>;

export interface MemberReduction {
  id: string;
  member: string;
  reduction_id: string;
  valid_from: string;
  valid_to: string | null;
  proof_checked_on: string | null;
}

export type MemberReductionInput = Omit<MemberReduction, 'id'>;

export const PAY_METHODS = ['TRANSFER', 'DEBIT'] as const;
export type PayMethod = (typeof PAY_METHODS)[number];

export interface Payer {
  member: string;
  /** null: the member pays themselves. */
  payer_member: string | null;
  method: PayMethod;
}

export const OPEN_ITEM_STATES = ['all', 'open', 'credit'] as const;
export type OpenItemState = (typeof OPEN_ITEM_STATES)[number];

/** The balance of one key (member, fee type, period). */
export interface OpenItem {
  member: string;
  fee_type_id: string;
  period: string;
  department_id: string;
  due_on: string;
  charged_cents: number;
  paid_cents: number;
  balance_cents: number;
  current_charge_id: string | null;
  /** return_fee for the bank fee of a return; missing in answers of older modules. */
  kind?: ChargeKind;
}

export interface OpenItemPage {
  items: OpenItem[];
  next: string | null;
}

export const HINT_CODES = ['fee_type_without_rate', 'member_without_payer_row', 'proof_missing_or_old', 'held_skipped'] as const;
export type HintCode = (typeof HINT_CODES)[number];

export interface Hint {
  code: HintCode;
  count: number;
  members: string[];
  fee_type_ids?: string[];
}

/** POST /api/charge-runs/preview. */
export interface Preview {
  period: string;
  count: number;
  total_cents: number;
  departments: { department_id: string; count: number; total_cents: number }[];
  hints: Hint[];
}

/** POST /api/charge-runs. */
export interface RunResult {
  created: number;
  total_cents: number;
}

/** The kinds of a charge: a fee, or the bank fee of a return (store.KindReturnFee). */
export const CHARGE_KINDS = ['fee', 'return_fee'] as const;
export type ChargeKind = (typeof CHARGE_KINDS)[number];

/** The reason codes of a return (store.returnReasons). */
export const RETURN_REASONS = ['AM04', 'MS02', 'SL01', 'AC06', 'MD06', 'OTHER', 'MD01', 'AC04'] as const;
export type ReturnReason = (typeof RETURN_REASONS)[number];

/** What a return means for the item and the mandate: collect again, nothing, or the mandate becomes INVALID. */
export type ReturnEffect = 'recollect' | 'none' | 'invalid';

export const RETURN_EFFECTS: Record<ReturnReason, ReturnEffect> = {
  AM04: 'recollect',
  MS02: 'recollect',
  SL01: 'recollect',
  AC06: 'none',
  MD06: 'none',
  OTHER: 'none',
  MD01: 'invalid',
  AC04: 'invalid',
};

/** Reasons that allow no bank fee: an unauthorised debit is the club's fault (Prüfpunkt R8). */
export const NO_FEE_REASONS: readonly string[] = ['MD01'];

/** Methods of a payment by hand (POST /api/payments). */
export const MANUAL_METHODS = ['TRANSFER', 'CASH', 'OTHER'] as const;
export type ManualMethod = (typeof MANUAL_METHODS)[number];

/** Every method a payment can have; DEBIT and RETURN come with the direct debit. */
export const PAYMENT_METHODS = ['TRANSFER', 'CASH', 'OTHER', 'OFFSET', 'REFUND', 'DEBIT', 'RETURN'] as const;
export type PaymentMethod = (typeof PAYMENT_METHODS)[number];

/** The reduction of a charge as it was when the charge was created. */
export interface ReductionCopy {
  name: string;
  kind: ReductionKind;
  value: number;
}

export interface HistoryPayment {
  id: string;
  charge_id: string;
  /** > 0 money in, < 0 money out (offset, refund). */
  amount_cents: number;
  paid_on: string;
  method: PaymentMethod;
  /** The reason code of the bank of a RETURN. */
  return_reason?: string;
  note: string | null;
  created_at: string;
}

export interface HistoryCharge {
  id: string;
  member: string;
  fee_type_id: string;
  department_id: string;
  period: string;
  revision: number;
  due_on: string;
  base_cents: number;
  reduction: ReductionCopy | null;
  amount_cents: number;
  /** Set on a cancellation: the charge it cancels. */
  cancels_charge_id: string | null;
  /** A cancellation of this charge exists. */
  cancelled: boolean;
  kind?: ChargeKind;
  created_at: string;
  payments: HistoryPayment[];
}

/** GET /api/charge-history: one key with its balance and every charge with its payments. */
export interface ChargeHistory {
  item: OpenItem;
  /** The member was erased in the core: the books can be settled, not corrected. */
  held: boolean;
  charges: HistoryCharge[];
}

/** What identifies an item: member, fee type and period. */
export interface ItemKey {
  member: string;
  feeType: string;
  period: string;
}

/** How fees are charged for the part of a period after joining (store.Settings). */
export const PRORATIONS = ['FULL', 'MONTHS', 'NEXT'] as const;
export type Proration = (typeof PRORATIONS)[number];

/** PUT /api/settings; every field is required, mandate_prefix may be null. */
export interface SettingsInput {
  proration: Proration;
  lead_days: number;
  prenotice_days: number;
  mandate_prefix: string | null;
}

/** The creditor of the club as GET /api/settings shows it: the IBAN only masked. */
export interface Creditor {
  name: string;
  address: string;
  creditor_id: string;
  iban: string;
  changed_at: string;
}

/** The restore marker as GET /api/settings shows it: locked until the collections since restored_at were checked. */
export interface RestoreStatus {
  restored_at: string | null;
  acknowledged_at: string | null;
  locked: boolean;
}

/** GET /api/settings. */
export interface Settings extends SettingsInput {
  creditor: Creditor | null;
  /** Missing in answers of older modules: then nothing is locked. */
  restore?: RestoreStatus;
}

/**
 * GET /api/settings/core-club: the name of the club at the core (null
 * without one) and whether it goes into a direct debit file unchanged.
 */
export interface CoreClub {
  name: string | null;
  fits: boolean;
}

/** PUT /api/settings/creditor; the IBAN leaves the page only here. */
export interface CreditorInput {
  name: string;
  address: string;
  creditor_id: string;
  iban: string;
}

export const SETUP_STATES = ['open', 'later', 'dismissed', 'done'] as const;
export type SetupState = (typeof SETUP_STATES)[number];

/** GET /api/setup: the state of the wizard and which steps are done, read from the data. */
export interface SetupInfo {
  state: SetupState;
  steps: { settings: boolean; rates: boolean; creditor: boolean; prefix: boolean };
}

/** INVALID: ended by a return MD01 or AC04. */
export const MANDATE_STATUSES = ['ACTIVE', 'REVOKED', 'EXPIRED', 'INVALID'] as const;
export type MandateStatus = (typeof MANDATE_STATUSES)[number];

/** A SEPA mandate as the API shows it: the IBAN only masked ("DE89 •••• 3000"). */
export interface Mandate {
  id: string;
  reference: string;
  holder_name: string;
  /** The account holder as member, null for one without membership. */
  holder_member: string | null;
  iban: string;
  status: MandateStatus;
  signed_on: string;
  ended_on: string | null;
  /** The members whose fees are collected through it. */
  payers: string[];
  /** The next collection reports a new IBAN or creditor ID. */
  amend_pending: boolean;
  iban_changed_on: string | null;
  /** The last day it is valid without a collection; null once it has ended. */
  expires_on: string | null;
}

/** POST /api/mandates. */
export interface NewMandate {
  holder_name: string;
  holder_member: string | null;
  iban: string;
  signed_on: string;
  members: string[];
  allow_duplicate?: boolean;
}

/** PATCH /api/mandates/{id}: at least one of name and IBAN. */
export interface MandateChange {
  holder_name?: string;
  iban?: string;
  allow_duplicate?: boolean;
}

/** A pre-notification of a mandate (GET /api/mandates/{id}/prenotices). */
export interface Prenotice {
  id: string;
  created_at: string;
  amount_cents: number;
  due_on: string;
  source: string;
}

/** The languages of the pages to print. */
export const PRINT_LANGS = ['de', 'en'] as const;
export type PrintLang = (typeof PRINT_LANGS)[number];

/** Why the preview of a collection skips a charge (store.Skip*). */
export const SKIP_REASONS = ['no_payer', 'no_mandate', 'mandate_ended', 'mandate_expired', 'in_collection', 'credit', 'limit', 'returned', 'return_fee'] as const;
export type SkipReason = (typeof SKIP_REASONS)[number];

export interface PreviewItem {
  mandate_reference: string;
  /** The last four characters only ("••••3000"). */
  iban: string;
  amount_cents: number;
  charges: number;
}

export interface SkippedCharge {
  charge_id: string;
  member: string;
  fee_type_id: string;
  period: string;
  open_cents: number;
  reason: SkipReason;
}

/** The creditor data changed since the last collection: creating needs creditor_confirmed_at = changed_at. */
export interface CreditorChange {
  iban_masked: string;
  changed_at: string;
  changed: boolean;
}

/** GET /api/collections/preview. */
export interface CollectionPreview {
  earliest_date: string;
  collection_date: string;
  nb_of_txs: number;
  ctrl_sum_cents: number;
  creditor_iban: string | null;
  items: PreviewItem[];
  skipped: SkippedCharge[];
  creditor_change: CreditorChange | null;
  restore_locked: boolean;
  /** Returned items the collection may take again, if ticked; missing in answers of older modules. */
  recollect?: RecollectItem[];
  /** Mandates of the debits without a fitting pre-notification; they block nothing. */
  prenotice_warnings?: PrenoticeWarning[];
}

/** A returned item the next collection may take again (store.RecollectItem). */
export interface RecollectItem {
  id: string;
  mandate_reference: string;
  amount_cents: number;
  reason: string;
  returned_on: string;
}

/** Why a pre-notification does not fit (store.Prenotice*): the first that applies. */
export const PRENOTICE_REASONS = ['missing', 'date', 'amount', 'iban_changed', 'too_late'] as const;
export type PrenoticeReason = (typeof PRENOTICE_REASONS)[number];

export interface PrenoticeWarning {
  mandate_id: string;
  mandate_reference: string;
  reason: PrenoticeReason;
}

export const COLLECTION_STATES = ['CREATED', 'SUBMITTED', 'BOOKED', 'DISCARDED', 'REJECTED'] as const;
export type CollectionState = (typeof COLLECTION_STATES)[number];

export interface CollectionItem {
  id: string;
  mandate_reference: string;
  iban: string;
  amount_cents: number;
  /** Members whose charges the item collected, sorted: who may owe the bank fee of a return. Only in the detail of a collection. */
  members?: string[];
  /** The return of the item, if booked. */
  returned?: ItemReturn;
}

export interface ItemReturn {
  returned_on: string;
  reason: string;
}

/** POST /api/collection-items/{id}/return; the fee only with fee_actual and never with MD01. */
export interface ReturnInput {
  returned_on: string;
  reason: ReturnReason;
  fee_cents?: number;
  fee_member?: string;
  fee_actual?: boolean;
}

/** A collection (Lastschrift-Lauf); items only in GET /api/collections/{id}. */
export interface Collection {
  id: string;
  collection_date: string;
  state: CollectionState;
  nb_of_txs: number;
  ctrl_sum_cents: number;
  creditor_iban: string;
  file_sha256_prefix: string;
  file_sha256_hint: string;
  created_at: string;
  state_at: string;
  /** Sum of DEBIT payments of the run, 0 until booked; only in the detail. */
  booked_cents?: number;
  items?: CollectionItem[];
}

/** The details of the audit log the report names (store.detail*); others are shown as they come. */
export const AUDIT_DETAILS = ['CREATED', 'DELETED', 'PAYERS', 'ENDED', 'REVOKED', 'EXPIRED', 'INVALID', 'NAME', 'IBAN', 'CREDITOR', 'CHANGED'] as const;

/** A change of a mandate or of the creditor data (GET /api/audit-report); no IBAN, no names. */
export interface AuditReportEntry {
  at: string;
  /** The pseudonymous ID of who changed it; null for changes of the system. */
  sub: string | null;
  action: 'MANDATE_CHANGED' | 'CREDITOR_CHANGED';
  mandate_id: string | null;
  /** null for a mandate that is gone, and for the creditor. */
  mandate_reference: string | null;
  detail: string | null;
}

/** GET /api/audit-report: the changes since `since` (null: everything the audit log keeps). */
export interface AuditReport {
  since: string | null;
  entries: AuditReportEntry[];
  created: number;
  changed: number;
}

/** The amounts of a row, a department or the whole account by department; members and returned_count count each once. */
export interface ReportSums {
  members: number;
  charged_cents: number;
  received_cents: number;
  /** RETURN as a positive amount. */
  returned_cents: number;
  /** Distinct collection items returned. */
  returned_count: number;
  /** REFUND as a positive amount. */
  refunded_cents: number;
  /** OFFSET, net. */
  offset_cents: number;
  /** received − returned − refunded + offset. */
  paid_cents: number;
  open_cents: number;
  credit_cents: number;
}

/** A fee type of a department, or its bank fees for returned debits (fee_type_id null). */
export interface ReportRow extends ReportSums {
  kind: 'fee' | 'bank_fees';
  fee_type_id: string | null;
  /** null when the core does not know (or does not answer). */
  fee_type_name: string | null;
}

export interface ReportDepartment {
  department_id: string;
  /** null when the core does not know (or does not answer). */
  department_name: string | null;
  rows: ReportRow[];
  total: ReportSums;
}

/** GET /api/department-report?within=: sums and counts only, no member. */
export interface DepartmentReport {
  within: string;
  departments: ReportDepartment[];
  total: ReportSums;
}
