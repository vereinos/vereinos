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
