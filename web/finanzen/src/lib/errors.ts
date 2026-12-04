import { ApiError } from './api';

/**
 * Codes the server answers on the routes the UI uses (booking, reversal,
 * drafts, the list, the restore, the setup, the count, the sub cash boxes,
 * the closing, reopening, for F4c-ii the audit, for F5-ii the budget, for F6-ii the reserves and for F4d-ii/-iii/-vi/-vii/-ix the approvals; modules/finanzen/README.md),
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
  'checklist_failed',
  'checklist_changed',
  'bank_mismatch',
  'opening_carried',
  'year_open',
  'audited',
  'next_year_closed',
  'reopening_pending',
  'closing_changed',
  'reopening_closed',
  'expired',
  'same_person',
  'read_required',
  'draft_open',
  'draft_closed',
  'facts_changed',
  'already_signed',
  'auditor_is_bookkeeper',
  'category_missing',
  'carry_correction',
  'cash_box_closed',
  'not_counted',
  'count_stale',
  'count_new_year',
  'target_counted',
  'budget_changed',
  'budget_draft_exists',
  'budget_exists',
  'too_many_versions',
  'budget_adopted',
  'budget_empty',
  'direction_mismatch',
  'reserve_has_moves',
  'reserve_negative',
  'move_reversed',
  'approval_pending',
  'approval_closed',
  'payload_mismatch',
  'forbidden',
  'cash_box_changed',
  'account_changed',
  'setting_changed',
] as const;

/** Codes whose text depends on the form (context): error.code.<code>_<context> where there is one. */
const BY_CONTEXT: Record<string, readonly string[]> = {
  invalid: ['reverse', 'restore', 'year', 'reopen', 'audit', 'close', 'budget', 'reserve', 'approval', 'approvalClose', 'approvalOpenBox', 'approvalCloseBox', 'approvalAccount', 'approvalCount'],
  year_open: ['audit'],
  year_closed: ['close', 'approval', 'approvalClose', 'approvalOpenBox', 'approvalCloseBox', 'approvalAccount', 'approvalCount'],
  year_not_open: ['approval'],
  audited: ['audit'],
  restore_unconfirmed: ['audit', 'budget', 'reserve', 'approval', 'approvalClose', 'approvalOpenBox', 'approvalCloseBox', 'approvalCount'],
  budget_changed: ['budgetCopy', 'budgetLines'],
  unknown_category: ['budget'],
  not_found: ['entry', 'pair', 'approval'],
  unknown_role: ['subCash', 'approvalSetting', 'approvalSettingMine'],
  is_reversal: ['reserve', 'approval'],
  same_person: ['approval', 'approvalOff', 'approvalClose', 'approvalOpenBox', 'approvalCloseBox', 'approvalAccount', 'approvalCount'],
  expired: ['approval', 'approvalOff', 'approvalClose', 'approvalOpenBox', 'approvalCloseBox', 'approvalAccount', 'approvalCount'],
  day_counted: ['approval'],
  cash_negative: ['approval', 'approvalOpenBox', 'approvalCount'],
  code_exists: ['approvalOpenBox', 'approvalAccount'],
  too_many_accounts: ['approvalAccount'],
  opening_locked: ['approvalAccount'],
  opening_carried: ['approvalAccount'],
  account_changed: ['approvalAccount'],
  account_inactive: ['approvalOpenBox', 'approvalCloseBox', 'approvalCount'],
  not_counted: ['approvalCloseBox'],
  count_stale: ['approvalCloseBox'],
  count_new_year: ['approvalCloseBox'],
  target_counted: ['approvalCloseBox'],
  cash_box_changed: ['approvalCloseBox'],
  already_reversed: ['approval'],
  carry_correction: ['approval'],
  cash_box_closed: ['approval', 'inbox'],
  checklist_changed: ['approval'],
  checklist_failed: ['approval'],
  bank_mismatch: ['approval'],
  category_missing: ['approval'],
  forbidden: ['approval'],
  approval_pending: ['fourEyes', 'closeYear', 'festkasse', 'close', 'account', 'subCash', 'count', 'settings'],
  count_changed: ['approvalCount', 'approvalCountMine'],
  setting_changed: ['approvalSetting', 'approvalSettingMine'],
};

/** Contexts of a decision on an approval other than a reversal: a code without a text of their own takes that of "approval". */
const APPROVAL_CONTEXTS = ['approvalOff', 'approvalClose', 'approvalOpenBox', 'approvalCloseBox', 'approvalAccount', 'approvalCount', 'approvalCountMine', 'approvalSetting', 'approvalSettingMine'];

/**
 * The i18n key of a failed call: a text of its own for every code the
 * server answers, by status otherwise. context names the form for codes
 * that mean something else there ("reverse", "restore", "year", "reopen", "audit", "entry", "subCash", "pair", "close", "budget", "budgetCopy", "budgetLines", "reserve", "approval", "approvalOff", "approvalClose", "approvalOpenBox", "approvalCloseBox", "approvalAccount", "approvalCount" (the deciding person), "approvalCountMine" (the requesting one), "approvalSetting", "approvalSettingMine" (the same for the role for notifications), "inbox" (the guided reversal of the ledger inbox), "fourEyes", "closeYear", "festkasse", "account", "count", "settings").
 */
export function errorKey(error: unknown, context?: string): string {
  if (!(error instanceof ApiError)) return 'error.save';
  if (error.status === 0) return 'error.offline';
  const code = error.code ?? '';
  // The requesting person of a count reads the texts of the deciding one but where a code has its own.
  if (context === 'approvalCountMine' && !BY_CONTEXT[code]?.includes(context)) context = 'approvalCount';
  if (context === 'approvalSettingMine' && !BY_CONTEXT[code]?.includes(context)) context = 'approvalSetting';
  if ((ERROR_CODES as readonly string[]).includes(code)) {
    if (context && BY_CONTEXT[code]?.includes(context)) return `error.code.${code}_${context}`;
    if (context && APPROVAL_CONTEXTS.includes(context) && BY_CONTEXT[code]?.includes('approval')) return `error.code.${code}_approval`;
    return `error.code.${code}`;
  }
  if (error.status === 403) return 'error.forbidden';
  if (error.status === 404) return 'error.gone';
  if (error.status === 409) return 'error.conflict';
  if (error.status === 422) return 'error.unprocessable';
  if (error.status === 400) return 'error.code.invalid';
  return 'error.save';
}

/** How a text names the points of a checklist and the accounts; without them the keys and IDs stand as they are. */
export interface ErrorNames {
  check?: (key: string) => string;
  account?: (id: string) => string;
}

/**
 * What a text of errorKey fills in: the day of cash_negative and
 * target_counted, the balance
 * of count_changed, the points of checklist_failed and the accounts of
 * bank_mismatch, each list joined in lang.
 */
export function errorValues(
  error: unknown,
  formatDay: (day: string) => string,
  formatMoney: (cents: number) => string,
  names: ErrorNames = {},
  lang = 'de',
): Record<string, string> {
  if (!(error instanceof ApiError)) return {};
  const values: Record<string, string> = {};
  const list = (items: string[]) => new Intl.ListFormat(lang, { type: 'conjunction' }).format(items);
  if (error.day) values.day = formatDay(error.day);
  if (error.bookCents !== undefined) values.amount = formatMoney(error.bookCents);
  if (error.keys) values.keys = list(error.keys.map(names.check ?? ((k) => k)));
  if (error.accounts) values.accounts = list(error.accounts.map(names.account ?? ((a) => a)));
  return values;
}
