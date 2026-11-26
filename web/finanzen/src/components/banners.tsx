import { KeyRound } from 'lucide-react';
import { useTranslation } from 'react-i18next';
import { Alert, AlertDescription } from '@vereinos/ui/components/alert';
import { useSettings } from '@/api/hooks';
import { RestoreBanner } from './restore-banner';

/** What the module says on every page: the state of the data key (a hint only, it locks nothing) and a restore waiting for its numbers. */
export function StatusBanners() {
  const { t } = useTranslation();
  const s = useSettings().data;
  return (
    <>
      {s && s.key_state !== 'ok' && (
        <Alert variant="destructive" role="status">
          <KeyRound aria-hidden="true" />
          <AlertDescription>{t(`banner.key.${s.key_state}`)}</AlertDescription>
        </Alert>
      )}
      <RestoreBanner />
    </>
  );
}
