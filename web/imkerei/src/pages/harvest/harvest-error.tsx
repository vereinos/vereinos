import { useTranslation } from 'react-i18next';
import { Alert, AlertDescription } from '@vereinos/ui/components/alert';
import { harvestErrorKey } from '@/lib/harvests';

/** Why a harvest call failed, in the words of the UI (never the server's text). */
export function HarvestErrorText({ error }: { error: unknown }) {
  const { t } = useTranslation();
  if (!error) return null;
  return (
    <Alert role="alert" variant="destructive">
      <AlertDescription>{t(harvestErrorKey(error))}</AlertDescription>
    </Alert>
  );
}
