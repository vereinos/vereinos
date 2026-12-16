// "DATEV-Export" on the list of sales (commercial keepers only): the file
// for the tax office of the period of the list, fetched by the page so a
// failure shows as a sentence, not as the raw answer in the browser. While
// the accounts are not checked, a note leads to the settings; the download
// still works. Only with network.
import { Download } from 'lucide-react';
import { useTranslation } from 'react-i18next';
import { Link } from 'react-router';
import { Alert, AlertDescription } from '@vereinos/ui/components/alert';
import { Button } from '@vereinos/ui/components/button';
import { useDatevExport, useDatevSettings } from '@/api/sales-hooks';
import { ApiError } from '@/lib/api';
import { salesErrorKey } from '@/lib/sales';

/** Why the export failed, in the words of the UI. */
export function datevErrorText(error: unknown, t: (key: string, options?: Record<string, unknown>) => string): string {
  if (error instanceof ApiError && error.status === 400) {
    const receipts = (error.body as { receipts?: unknown } | undefined)?.receipts;
    if (Array.isArray(receipts) && receipts.length > 0) {
      return t('sales.datev.error.rates', { count: receipts.length, receipts: receipts.map(String).join(', ') });
    }
    return t('sales.datev.error.period');
  }
  if (error instanceof ApiError && (error.status === 0 || error.status === 403)) return t(salesErrorKey(error));
  return t('sales.datev.error.other');
}

/**
 * The button and what it tells. oneYear is false when the period of the
 * list crosses a year; offlineReason is the id of the reason without
 * network. The parent gives a key per period: a new period starts afresh.
 */
export function DatevExport({ query, oneYear, offlineReason }: { query: string; oneYear: boolean; offlineReason: string | undefined }) {
  const { t } = useTranslation();
  const settings = useDatevSettings();
  const download = useDatevExport();
  const unchecked = settings.data !== undefined && !settings.data.confirmed;

  return (
    <div className="flex flex-col gap-2">
      {unchecked && (
        <Alert role="note">
          <AlertDescription>
            {t('sales.datev.uncheckedList')}{' '}
            <Link to="/sales/settings" className="text-primary underline underline-offset-2">
              {t('sales.datev.checkAccounts')}
            </Link>
          </AlertDescription>
        </Alert>
      )}
      {oneYear ? (
        <>
          <Button
            type="button"
            variant="outline"
            className="w-full medium:w-auto medium:self-start"
            disabled={offlineReason !== undefined || download.isPending}
            aria-describedby={offlineReason}
            aria-busy={download.isPending}
            onClick={() => download.mutate(query)}
          >
            <Download aria-hidden="true" />
            {t('sales.datev.link')}
          </Button>
          <p className="text-body-small text-on-surface-variant">{t('sales.datev.linkHint')}</p>
        </>
      ) : (
        <p className="text-body-medium text-on-surface-variant">{t('sales.datev.oneYear')}</p>
      )}
      <div role="status" className="text-body-medium flex flex-col gap-1 empty:hidden">
        {download.isSuccess && <p>{t('sales.datev.done')}</p>}
        {download.isSuccess && download.data.skipped > 0 && <p>{t('sales.datev.skipped', { count: download.data.skipped })}</p>}
      </div>
      {download.isError && (
        <Alert role="alert" variant="destructive">
          <AlertDescription>{datevErrorText(download.error, t)}</AlertDescription>
        </Alert>
      )}
    </div>
  );
}
