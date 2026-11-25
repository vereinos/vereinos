import { ApiError } from './api';

/**
 * Codes the server answers on the routes the UI uses, each with a text of
 * its own under error.code.<code> (modules/spenden/README.md).
 */
export const ERROR_CODES = [
  'invalid',
  'question_unanswered',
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
] as const;

/** Codes whose text depends on the form (context): error.code.<code>.<context> where there is one. */
const BY_CONTEXT: Record<string, readonly string[]> = {
  in_use: ['donor', 'exemption'],
  not_found: ['donor', 'exemption'],
  invalid: ['import'],
};

/**
 * The i18n key of a failed call: a text of its own for every code the
 * server answers, by status otherwise. context names the form for codes
 * that mean something else there ("donor", "exemption", "import").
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
