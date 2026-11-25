import type { ExemptionStatus, Settings } from '@/types';

/** Whether the setup lacks something receipts will need: club data, the fee question, the backup or a valid notice. */
export function setupIncomplete(s: Settings | undefined, e: ExemptionStatus | undefined): boolean {
  if (!s || !e) return false;
  return !s.club_name || !s.club_address || !s.tax_office || !s.tax_number || s.fee_clause === null || !s.backup_confirmed_at || e.state === 'missing';
}
