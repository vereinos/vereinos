/** The rights of the module (provides.rights in modules/beitraege/module.json). */
export const RIGHT_READ = 'beitraege.lesen';
export const RIGHT_MANAGE = 'beitraege.verwalten';
export const RIGHT_SETUP = 'beitraege.einrichten';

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

/** GET /api/settings. */
export interface Settings extends SettingsInput {
  creditor: Creditor | null;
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
