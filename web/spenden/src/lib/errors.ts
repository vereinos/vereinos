import { ApiError } from './api';

/**
 * The codes of the table "Zuwendungsbestätigungen" of the README that the
 * routes of the receipts answer besides the ones above; their texts are
 * the README's word for word.
 */
export const RECEIPT_CODES = [
  'restore_unconfirmed',
  'backup_unconfirmed',
  'settings_incomplete',
  'exemption_expired',
  'exemption_incomplete',
  'not_receiptable',
  'address_missing',
  'restore_not_pending',
  'nothing_to_receipt',
  'replace_invalid',
  'already_replaced',
  'already_revoked',
  'revoked',
  'method_not_allowed',
  'not_money',
  'too_many_donations',
  'over_limit',
  'copy_mismatch',
] as const;

/** Every code of that table, as the README lists it (the shared ones included). */
export const RECEIPT_TABLE_CODES = [
  'unconfirmed',
  'restore_unconfirmed',
  'key_unavailable',
  'key_changed',
  'backup_unconfirmed',
  'settings_incomplete',
  'exemption_expired',
  'exemption_incomplete',
  'not_found',
  'donor_blocked',
  'not_receiptable',
  'donation_receipted',
  'address_missing',
  'restore_not_pending',
  'nothing_to_receipt',
  'already_proven',
  'replace_invalid',
  'already_replaced',
  'already_revoked',
  'revoked',
  'method_not_allowed',
  'not_money',
  'too_many_donations',
  'over_limit',
  'copy_mismatch',
  'unknown_member',
  'core_unavailable',
  'invalid',
  'busy',
] as const;

/** The hints of X-Receipt-Hints, hints and warnings, each with a text under hint.<code>. */
export const RECEIPT_HINTS = ['address_ignored', 'reclaim_original'] as const;

/**
 * Codes the server answers on the routes the UI uses, each with a text of
 * its own under error.code.<code> (modules/spenden/README.md).
 */
export const ERROR_CODES = [
  'invalid',
  'question_unanswered',
  'value_above_cost',
  'not_found',
  'donor_blocked',
  'is_member',
  'in_use',
  'already_cancelled',
  'is_cancellation',
  'donation_receipted',
  'already_proven',
  'key_changed',
  'key_unavailable',
  'unknown_member',
  'unknown_role',
  'core_unavailable',
  'busy',
  'unconfirmed',
  'too_large',
  'preview_stale',
  'already_imported',
  'import_invalid',
  'invalid_file',
  ...RECEIPT_CODES,
] as const;

/** Codes whose text depends on the form (context): error.code.<code>.<context> where there is one. */
const BY_CONTEXT: Record<string, readonly string[]> = {
  in_use: ['donor', 'exemption'],
  not_found: ['donor', 'exemption', 'receipt'],
  invalid: ['import'],
  unconfirmed: ['issue'],
};

/**
 * The i18n key of a failed call: a text of its own for every code the
 * server answers, by status otherwise. context names the form for codes
 * that mean something else there ("donor", "exemption", "import", "issue"
 * for issuing a receipt, "receipt" for printing or revoking one).
 */
export function errorKey(error: unknown, context?: string): string {
  if (!(error instanceof ApiError)) return 'error.save';
  if (error.status === 0) return 'error.offline';
  const code = error.code ?? '';
  if ((ERROR_CODES as readonly string[]).includes(code)) {
    if (context && BY_CONTEXT[code]?.includes(context)) return `error.code.${code}_${context}`;
    return `error.code.${code}`;
  }
  if (error.status === 403) return 'error.forbidden';
  if (error.status === 404) return 'error.gone';
  if (error.status === 409) return 'error.conflict';
  if (error.status === 422) return 'error.unprocessable';
  if (error.status === 400) return 'error.code.invalid';
  if (error.status === 503) return 'error.code.core_unavailable';
  return 'error.save';
}
