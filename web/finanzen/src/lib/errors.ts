import { ApiError } from './api';

/**
 * Codes the server answers on the routes the UI uses (booking, reversal,
 * drafts, the list, the restore, the setup, the count, the sub cash boxes; modules/finanzen/README.md),
 * each with a text of its own under error.code.<code>.
 */
export const ERROR_CODES = [
  'invalid',
  'not_found',
  'too_large',
  'unconfirmed',
  'unknown_account',
  'account_inactive',
  'year_not_found',
  'year_not_open',
  'year_closed',
  'unknown_category',
  'category_inactive',
  'category_direction',
  'unknown_cost_center',
  'cost_center_inactive',
  'cash_negative',
  'is_reversal',
  'already_reversed',
  'draft_not_found',
  'too_many_drafts',
  'restore_unconfirmed',
  'restore_not_pending',
  'year_exists',
  'year_not_next',
  'code_exists',
  'too_many_accounts',
  'opening_locked',
  'key_exists',
  'too_many_categories',
  'name_exists',
  'department_taken',
  'unknown_department',
  'too_many_cost_centers',
  'unknown_role',
  'too_many_roles',
  'core_unavailable',
  'not_cash',
  'takings_negative',
  'count_order',
  'count_changed',
  'day_counted',
] as const;

/** Codes whose text depends on the form (context): error.code.<code>_<context> where there is one. */
const BY_CONTEXT: Record<string, readonly string[]> = {
  invalid: ['reverse', 'restore', 'year'],
  not_found: ['entry'],
  unknown_role: ['subCash'],
};

/**
 * The i18n key of a failed call: a text of its own for every code the
 * server answers, by status otherwise. context names the form for codes
 * that mean something else there ("reverse", "restore", "year", "entry", "subCash").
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
  return 'error.save';
}

/** What a text of errorKey fills in: the day of cash_negative, the balance of count_changed. */
export function errorValues(error: unknown, formatDay: (day: string) => string, formatMoney: (cents: number) => string): Record<string, string> {
  if (!(error instanceof ApiError)) return {};
  const values: Record<string, string> = {};
  if (error.day) values.day = formatDay(error.day);
  if (error.bookCents !== undefined) values.amount = formatMoney(error.bookCents);
  return values;
}
