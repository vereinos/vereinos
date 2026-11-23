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

export const MANDATE_STATUSES = ['ACTIVE', 'REVOKED', 'EXPIRED'] as const;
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
export const SKIP_REASONS = ['no_payer', 'no_mandate', 'mandate_ended', 'mandate_expired', 'in_collection', 'credit', 'limit'] as const;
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
}

export const COLLECTION_STATES = ['CREATED', 'SUBMITTED', 'BOOKED', 'DISCARDED', 'REJECTED'] as const;
export type CollectionState = (typeof COLLECTION_STATES)[number];

export interface CollectionItem {
  id: string;
  mandate_reference: string;
  iban: string;
  amount_cents: number;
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
