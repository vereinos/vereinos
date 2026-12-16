import { Lock } from 'lucide-react';
import { useTranslation } from 'react-i18next';
import { Link } from 'react-router';
import { Alert, AlertDescription } from '@vereinos/ui/components/alert';
import { useExemptionStatus, useSettings } from '@/api/hooks';
import { type IssueLock, issueLock } from '@/lib/setup';

/** What locks issuing now (lib/setup.ts issueLock), from the settings and the notice. */
export function useIssueLock(): IssueLock | null {
  const settings = useSettings();
  const status = useExemptionStatus();
  return issueLock(settings.data, status.data);
}

/**
 * Why the buttons to issue (and, after a restore, to revoke) are off; the
 * buttons point at it with aria-describedby. Every lock but the restore
 * leads to the settings; the restore has its banner above.
 */
export function LockNote({ id, lock }: { id: string; lock: IssueLock }) {
  const { t } = useTranslation();
  return (
    <Alert role="status" id={id}>
      <Lock aria-hidden="true" />
      <AlertDescription>
        {t(`lock.${lock}`)}{' '}
        {lock !== 'restore' && (
          <Link to="/settings" className="font-medium underline underline-offset-4">
            {t('donations.toSettings')}
          </Link>
        )}
      </AlertDescription>
    </Alert>
  );
}
