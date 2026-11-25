import { KeyRound, ShieldAlert, TriangleAlert } from 'lucide-react';
import { useTranslation } from 'react-i18next';
import { Link } from 'react-router';
import { Alert, AlertDescription } from '@vereinos/ui/components/alert';
import { useExemptionStatus, useSettings } from '@/api/hooks';
import { formatDay } from '@/lib/format';

/**
 * What locks parts of the module: the data key (externals cannot be
 * entered), a restore waiting for confirmation (with S4b) and, with
 * exemption, the term of the notice of the tax office.
 */
export function StatusBanners({ exemption = false }: { exemption?: boolean }) {
  const { t, i18n } = useTranslation();
  const settings = useSettings();
  const status = useExemptionStatus();
  const s = settings.data;
  const e = status.data;
  return (
    <>
      {s && s.key_state !== 'ok' && (
        <Alert variant="destructive" role="status">
          <KeyRound aria-hidden="true" />
          <AlertDescription>{t(`banner.key.${s.key_state}`)}</AlertDescription>
        </Alert>
      )}
      {s?.restore_pending && (
        <Alert role="status">
          <ShieldAlert aria-hidden="true" />
          <AlertDescription>{t('banner.restorePending')}</AlertDescription>
        </Alert>
      )}
      {exemption && e && e.state !== 'ok' && (
        <Alert variant={e.state === 'expiring' ? 'default' : 'destructive'} role="status">
          <TriangleAlert aria-hidden="true" />
          <AlertDescription>
            {t(`banner.exemption.${e.state}`, { date: e.valid_until ? formatDay(e.valid_until, i18n.language) : '' })}{' '}
            <Link to="/settings#bescheide" className="font-medium underline underline-offset-4">
              {t('banner.exemption.link')}
            </Link>
          </AlertDescription>
        </Alert>
      )}
    </>
  );
}
