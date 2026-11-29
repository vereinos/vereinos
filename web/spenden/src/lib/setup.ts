import type { ExemptionStatus, Settings } from '@/types';

/** Whether the setup lacks something receipts will need: club data, the fee question, the backup or a valid notice. */
export function setupIncomplete(s: Settings | undefined, e: ExemptionStatus | undefined): boolean {
  if (!s || !e) return false;
  return !s.club_name || !s.club_address || !s.tax_office || !s.tax_number || s.fee_clause === null || !s.backup_confirmed_at || e.state === 'missing';
}

/** Why receipts cannot be issued now, in the order the server checks; null if nothing locks them. */
export type IssueLock = 'restore' | 'key_unavailable' | 'key_changed' | 'setup' | 'exemption_expired';

/**
 * What locks issuing ahead of the server (which stays the judge): a
 * restore waiting for its numbers, the data key, the setup or an expired
 * notice. Revoking is locked by the restore only, printing never.
 */
export function issueLock(s: Settings | undefined, e: ExemptionStatus | undefined): IssueLock | null {
  if (!s || !e) return null;
  if (s.restore_pending) return 'restore';
  if (s.key_state !== 'ok') return s.key_state;
  if (setupIncomplete(s, e)) return 'setup';
  if (e.state === 'expired') return 'exemption_expired';
  return null;
}

/** The steps of the setup wizard, from 1; the last is the summary. */
export const SETUP_STEPS = ['club', 'fee', 'backup', 'exemption', 'summary'] as const;
export type SetupStep = (typeof SETUP_STEPS)[number];
/** The steps the summary checks (the keys of SetupInfo.steps), with the number of each. */
export const SETUP_PARTS = [
  ['club', 1],
  ['fee', 2],
  ['backup', 3],
  ['exemption', 4],
] as const;
export type SetupPart = (typeof SETUP_PARTS)[number][0];

export type SetupClosing = 'later' | 'dismissed' | 'done';
/** What the page of donations learns from the wizard when it closes (location.state). */
export type SetupClosed = { setup: SetupClosing; missing: SetupPart[] };

/** The step of ?step=n; anything else is the first. */
export function stepOf(param: string | null): number {
  const n = Number(param);
  return Number.isInteger(n) && n >= 1 && n <= SETUP_STEPS.length ? n : 1;
}

/**
 * Whether two names of the club differ in spelling only: blanks, dots and
 * case do not count, so "TSV e.V." is "TSV e. V.".
 */
export function sameClubName(a: string, b: string): boolean {
  const norm = (s: string) => s.replace(/[\s.]/gu, '').toLowerCase();
  return norm(a) === norm(b);
}
