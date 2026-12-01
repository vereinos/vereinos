import { useTranslation } from 'react-i18next';
import { Alert, AlertDescription } from '@vereinos/ui/components/alert';
import { errorValues } from '@/lib/errors';
import { formatDay } from '@/lib/format';
import { inboxErrorKey } from '@/lib/inbox';
import { formatCents } from '@/lib/money';

/** Why a call of the inbox failed, in the words of the UI: its own text per code, else that of the booking form. */
export function InboxError({ error }: { error: unknown }) {
  const { t, i18n } = useTranslation();
  if (!error) return null;
  return (
    <Alert role="alert" variant="destructive">
      <AlertDescription>
        {t(
          inboxErrorKey(error),
          errorValues(
            error,
            (d) => formatDay(d, i18n.language),
            (c) => formatCents(c, i18n.language),
            {},
            i18n.language,
          ),
        )}
      </AlertDescription>
    </Alert>
  );
}
