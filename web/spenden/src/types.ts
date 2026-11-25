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
  backup_confirmed_at: string | null;
  updated_at: string | null;
  key_state: KeyState;
  restore_pending: boolean;
  restored_at: string | null;
  next_numbers: Record<string, number>;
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

export const NOTICES = ['sponsoring', 'member_obligation'] as const;
export type Notice = (typeof NOTICES)[number];

export interface Donation {
  id: string;
  donor_id: string;
  kind: string;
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
}

export interface DonationInput {
  donor_id: string;
  received_on: string;
  amount_cents: number;
  method: Method;
  earmark: string | null;
  consideration: boolean;
  member_obligation?: boolean;
}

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
