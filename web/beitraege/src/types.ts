/** The rights of the module (provides.rights in modules/beitraege/module.json). */
export const RIGHT_READ = 'beitraege.lesen';
export const RIGHT_MANAGE = 'beitraege.verwalten';

/** GET /api/me: the rights of the session and the public address of the core. */
export interface Me {
  rights: string[];
  coreUrl: string;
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
