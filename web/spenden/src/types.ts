// The shapes of the API of the module (modules/spenden/README.md).

export const RIGHT_READ = 'spenden.lesen';
export const RIGHT_MANAGE = 'spenden.verwalten';
export const RIGHT_CONFIRM = 'spenden.bestaetigen';
export const RIGHT_SETUP = 'spenden.einrichten';

export interface Me {
  rights: string[];
  coreUrl: string;
  /** Today in Europe/Berlin, YYYY-MM-DD. */
  today: string;
  /** The session belongs to a member who is a donor: "Meine Spenden" (/mine). */
  self: boolean;
}

export interface ClubAddress {
  street: string;
  postcode: string;
  city: string;
}

export const KEY_STATES = ['ok', 'key_unavailable', 'key_changed'] as const;
export type KeyState = (typeof KEY_STATES)[number];

export interface Settings {
  club_name: string | null;
  club_address: ClubAddress | null;
  tax_office: string | null;
  tax_number: string | null;
  signer_name: string | null;
  notify_role: string;
  fee_clause: boolean | null;
  /** Members with an account get a mail when a receipt is issued; off from the start. */
  member_mail: boolean;
  backup_confirmed_at: string | null;
  updated_at: string | null;
  key_state: KeyState;
  restore_pending: boolean;
  restored_at: string | null;
  next_numbers: Record<string, number>;
}

/** GET /api/settings/mail: the mails "receipt ready" per state. */
export interface MailCounts {
  pending: number;
  queued: number;
  skipped: number;
  failed: number;
}

/** The states of the setup wizard (vos-setup.v1); open is what a new module has. */
export const SETUP_STATES = ['open', 'later', 'dismissed', 'done'] as const;
export type SetupState = (typeof SETUP_STATES)[number];

/** GET /api/setup: the state of the wizard and each step done or not, read from the data. */
export interface SetupInfo {
  state: SetupState;
  steps: { club: boolean; fee: boolean; backup: boolean; exemption: boolean };
}

/** PUT /api/settings: always every field, or fee_clause would fall back to unanswered. */
export interface SettingsInput {
  club_name: string;
  club_address: ClubAddress;
  tax_office: string;
  tax_number: string | null;
  signer_name: string | null;
  notify_role: string | null;
  fee_clause: boolean | null;
  member_mail: boolean;
}

export const EXEMPTION_KINDS = ['FREISTELLUNG', 'ANLAGE_KST', 'FESTSTELLUNG_60A'] as const;
export type ExemptionKind = (typeof EXEMPTION_KINDS)[number];

export interface Exemption {
  id: string;
  kind: ExemptionKind;
  office: string;
  issued_on: string;
  period_to: number | null;
  purposes: string[];
  created_at: string;
}

export interface ExemptionInput {
  kind: ExemptionKind;
  office: string;
  issued_on: string;
  period_to: number | null;
  purposes: string[];
}

export const EXEMPTION_STATES = ['missing', 'ok', 'expiring', 'expired'] as const;
export type ExemptionState = (typeof EXEMPTION_STATES)[number];

export interface ExemptionStatus {
  state: ExemptionState;
  valid_until: string | null;
  warn_from: string | null;
  basis_id: string | null;
}

export interface Member {
  member: string;
  given_name: string;
  family_name: string;
  member_number: string | null;
}

export interface MaskedAddress {
  street: null;
  postcode: string;
  city: string;
}

export interface Address {
  street: string;
  postcode: string;
  city: string;
  /** ISO 3166-1 alpha-2; null is DE. */
  country: string | null;
}

export type DonorKind = 'member' | 'external';

export interface Donor {
  id: string;
  kind: DonorKind;
  member: string | null;
  name: string | null;
  address: MaskedAddress | null;
  blocked: boolean;
  created_at: string;
  donation_count: number;
}

export interface CreatedDonor extends Donor {
  possible_duplicates: string[];
}

export interface DonorAddress {
  id: string;
  name: string;
  address: Address | null;
}

export const METHODS = ['TRANSFER', 'DEBIT', 'CASH', 'BANK_DEPOSIT', 'OTHER'] as const;
export type Method = (typeof METHODS)[number];

export const CANCEL_REASONS = ['ENTRY_ERROR', 'RETURNED', 'OTHER'] as const;
export type CancelReason = (typeof CANCEL_REASONS)[number];

export const NOTICES = ['sponsoring', 'member_obligation', 'in_kind_business_assets', 'in_kind_valuation_missing'] as const;
export type Notice = (typeof NOTICES)[number];

export const DONATION_KINDS = ['MONEY', 'IN_KIND'] as const;
export type DonationKind = (typeof DONATION_KINDS)[number];

/** How the value of a gift in kind was found (README, "Sachspende"). */
export const VALUATION_BASES = ['INVOICE', 'COMPARISON', 'APPRAISAL', 'OTHER'] as const;
export type ValuationBasis = (typeof VALUATION_BASES)[number];

/** The details of a gift in kind from private assets, as sent and as answered. */
export interface InKind {
  description: string;
  age: string;
  condition: string;
  /** Required for OTHER; null or missing otherwise. */
  valuation_note?: string | null;
  business_assets: boolean;
  held_under_year: boolean;
  /** Required when held_under_year; null or missing otherwise. */
  purchase_price_cents?: number | null;
  valuation_basis: ValuationBasis;
  valuation_present: boolean;
  not_service: boolean;
}

export interface Donation {
  id: string;
  donor_id: string;
  kind: DonationKind;
  received_on: string;
  amount_cents: number;
  method: Method;
  earmark: string | null;
  consideration: boolean;
  member_obligation: boolean | null;
  cancels_id: string | null;
  cancel_reason: CancelReason | null;
  cancelled: boolean;
  receiptable: boolean;
  notice: Notice | null;
  source: 'MANUAL' | 'IMPORT';
  import_id: string | null;
  created_at: string;
  retain_until: string;
  /** The details of a gift in kind; null for money, cancellations and without the data key. */
  in_kind: InKind | null;
  /** The valid receipt or the simplified proof the donation is in; null if neither. */
  covered: Coverage | null;
}

export type Coverage = { kind: 'receipt'; id: string; number: string } | { kind: 'proof'; id: string };

/** POST /api/donations for money: without kind, as before gifts in kind. */
export interface MoneyInput {
  donor_id: string;
  received_on: string;
  amount_cents: number;
  method: Method;
  earmark: string | null;
  consideration: boolean;
  member_obligation?: boolean;
}

/** POST /api/donations for a gift in kind: amount_cents is its value, no method (the server stores OTHER). */
export interface InKindInput {
  kind: 'IN_KIND';
  donor_id: string;
  received_on: string;
  amount_cents: number;
  earmark: string | null;
  consideration: boolean;
  member_obligation?: boolean;
  in_kind: InKind;
}

export type DonationInput = MoneyInput | InKindInput;

export interface ImportItem {
  line: number;
  donor_kind: DonorKind;
  donor_match: 'member' | 'existing' | 'new' | null;
  donor_id: string | null;
  received_on: string | null;
  amount_cents: number | null;
  method: Method | null;
}

export interface ImportLineError {
  line: number;
  field: string;
  code: string;
}

export interface ImportWarning {
  line: number;
  code: string;
}

export interface ImportPreview {
  digest: string;
  rows: number;
  members: number;
  existing_externals: number;
  new_externals: number;
  unanswered: { consideration: number; member_obligation: number };
  items: ImportItem[];
  errors: ImportLineError[];
  error_count: number;
  warnings: ImportWarning[];
}

export interface ImportAnswers {
  consideration?: boolean;
  member_obligation?: boolean;
}

export interface ImportResult {
  import_id: string;
  donations: number;
  donors_created: number;
}

/** Codes of a file as a whole (422 invalid_file). */
export const FILE_CODES = [
  'file_too_large',
  'empty_file',
  'no_rows',
  'invalid_csv',
  'too_many_rows',
  'too_many_columns',
  'cell_too_long',
  'unknown_column',
  'duplicate_column',
  'missing_column',
] as const;

/** Codes of a row. */
export const ROW_CODES = [
  'required',
  'invalid',
  'too_long',
  'formula',
  'invalid_amount',
  'ambiguous_amount',
  'in_future',
  'too_old',
  'unknown_member_number',
  'ambiguous_member_number',
  'ambiguous_donor',
  'incomplete_address',
  'address_conflict',
  'donor_blocked',
  'member_obligation_external',
] as const;

/** Codes of a hint of a row. */
export const WARNING_CODES = ['name_ignored', 'address_ignored', 'no_address', 'possible_duplicate'] as const;

/** The columns of the import, with their German and English header (README, "Spalten"). */
export const IMPORT_COLUMNS = [
  { de: 'Mitgliedsnummer', en: 'member_number', key: 'member_number' },
  { de: 'Name', en: 'name', key: 'name' },
  { de: 'Straße', en: 'street', key: 'street' },
  { de: 'PLZ', en: 'postcode', key: 'postcode' },
  { de: 'Ort', en: 'city', key: 'city' },
  { de: 'Land', en: 'country', key: 'country' },
  { de: 'Datum', en: 'date', key: 'date' },
  { de: 'Betrag', en: 'amount', key: 'amount' },
  { de: 'Zahlart', en: 'method', key: 'method' },
  { de: 'Zweck', en: 'earmark', key: 'earmark' },
  { de: 'Gegenleistung', en: 'consideration', key: 'consideration' },
  { de: 'Pflichtzahlung', en: 'member_obligation', key: 'member_obligation' },
] as const;

export const RECEIPT_KINDS = ['SINGLE_MONEY', 'COLLECTIVE', 'SINGLE_IN_KIND'] as const;
export type ReceiptKind = (typeof RECEIPT_KINDS)[number];

export const RECEIPT_STATES = ['ISSUED', 'REVOKED'] as const;
export type ReceiptState = (typeof RECEIPT_STATES)[number];

export const ADDRESS_SOURCES = ['MANUAL', 'DONOR', 'CORE'] as const;
export type AddressSource = (typeof ADDRESS_SOURCES)[number];

/** A receipt as GET /api/receipts lists it: without content, name or address. */
export interface Receipt {
  id: string;
  number: string;
  kind: ReceiptKind;
  donor_id: string;
  total_cents: number;
  issued_on: string;
  state: ReceiptState;
  address_source: AddressSource;
  sha256_prefix: string;
  replaces_id: string | null;
  replaced_by: string | null;
}

/** The most receipts one print takes (POST /api/receipts/print). */
export const MAX_PRINT = 50;

/** The longest reason of a revocation. */
export const MAX_REVOKE_REASON = 200;

/** What a receipt is about: one donation or the open donations of a donor in a year. */
export type ReceiptSubject = { donation_id: string } | { donor_id: string; year: number };

/** The body of a preview or an issue; recipient only for a member without an address from the core. */
export interface IssueInput {
  subject: ReceiptSubject;
  /** SINGLE_IN_KIND for the receipt of a gift in kind; missing is money. */
  kind?: 'SINGLE_IN_KIND';
  recipient?: Address;
  replaces_id?: string;
}

/** The page of an issued receipt with the headers of the server. */
export interface IssuedPage {
  blob: Blob;
  id: string | null;
  number: string | null;
  hints: string[];
}

/** The simplified proof (§ 50 Abs. 4 EStDV): up to this amount per donation. */
export const SIMPLE_PROOF_LIMIT_CENTS = 30000;

/** The methods a simplified proof takes; cash to the club's till does not count. */
export const SIMPLE_PROOF_METHODS: readonly Method[] = ['TRANSFER', 'DEBIT', 'BANK_DEPOSIT'];

/** A simplified proof as GET /api/simple-proofs lists it: without content or name. */
export interface SimpleProof {
  id: string;
  donation_id: string;
  donor_id: string;
  issued_on: string;
  sha256_prefix: string;
}

/** A donor and a code in the answer of a run (skipped, warnings). */
export interface RunNote {
  donor_id: string;
  code: string;
}

/** POST /api/receipts/runs/preview: who gets which receipt, who lacks an address (by name, never an address). */
export interface RunPreview {
  year: number;
  donors: number;
  donations: number;
  total_cents: number;
  ready: { donor_id: string; kind: ReceiptKind; address_source: AddressSource }[];
  missing: { donor_id: string; name: string }[];
  skipped: RunNote[];
}

/** A receipt issued by a run. */
export interface RunIssued {
  id: string;
  number: string;
  donor_id: string;
  kind: ReceiptKind;
}

/** POST /api/receipts/runs: one part of a run. */
export interface RunResult {
  year: number;
  issued: RunIssued[];
  skipped: RunNote[];
  warnings: RunNote[];
  /** Donors not examined yet: a further call takes them. */
  remaining: number;
  /** The code of an error outside a donor that stopped the run. */
  stopped?: string;
}

/** The most calls one start of a run makes by itself. */
export const MAX_RUN_CALLS = 20;

/** A receipt in the list of numbers: no donor, no name, no reason of a revocation. */
export interface NumberReceipt {
  number: string;
  issued_on: string;
  kind: ReceiptKind;
  state: ReceiptState;
  total_cents: number;
  replaces: string | null;
  replaced_by: string | null;
}

/** Numbers without receipt; explained by a restore (next number set then, and when). */
export interface NumberGap {
  from: string;
  to: string;
  explained: boolean;
  next: string | null;
  set_at: string | null;
}

export interface NumberList {
  year: number;
  chain: { state: 'complete' | 'broken'; broken_at: string; copies_checked: boolean };
  rows: { receipt?: NumberReceipt; gap?: NumberGap }[];
}
