// "Einstellungen": the switch "Ich verkaufe gewerblich" with what it
// changes: how long new sales are kept (hobby 3 years for the trace,
// commercial 10 years for tax law, from the end of the year of the
// receipt). Sales already written keep their period. Below it, for a
// commercial keeper, the accounts of the DATEV export (datev-settings.tsx).
// Only with network.
import { useId } from 'react';
import { useTranslation } from 'react-i18next';
import { usePutSalesSettings, useSalesSettings } from '@/api/sales-hooks';
import { useOfflineReason } from '@/components/offline-reason';
import { PageHeader } from '@/components/page';
import { ErrorView, Loading } from '@/components/states';
import { DatevSection } from './datev-settings';
import { SalesErrorText, SalesNav, SalesOnly } from './sales-parts';

/** The switch, saved at once, and its explanation. */
export function CommercialSwitch() {
  const { t } = useTranslation();
  const id = useId();
  const settings = useSalesSettings();
  const put = usePutSalesSettings();
  const offline = useOfflineReason({ text: t('sales.offlineOnly') });
  if (settings.isPending) return <Loading />;
  if (settings.isError) return <ErrorView error={settings.error} retry={() => void settings.refetch()} />;
  const on = put.isPending && put.variables !== undefined ? put.variables : settings.data.commercial;
  return (
    <section className="flex flex-col gap-3" aria-labelledby={`${id}-title`}>
      <h2 id={`${id}-title`} className="text-title-large">
        {t('sales.settings.retention')}
      </h2>
      <label htmlFor={id} className="bg-surface-container-low flex min-h-12 cursor-pointer items-center justify-between gap-4 rounded-large p-4">
        <span className="text-body-large">{t('sales.settings.commercial')}</span>
        <input
          id={id}
          type="checkbox"
          role="switch"
          className="accent-primary size-6 shrink-0"
          checked={on}
          disabled={!offline.online || put.isPending}
          aria-describedby={[`${id}-text`, offline.describedBy].filter(Boolean).join(' ')}
          onChange={(e) => put.mutate(e.target.checked)}
        />
      </label>
      {offline.reason}
      <div id={`${id}-text`} className="text-body-medium text-on-surface-variant flex flex-col gap-2">
        <p>{t('sales.settings.hobby')}</p>
        <p>{t('sales.settings.business')}</p>
        <p>{t('sales.settings.existing')}</p>
        <p>{t('sales.settings.unsure')}</p>
      </div>
      <p role="status" className="text-body-medium empty:hidden">
        {put.isSuccess ? t(put.data.commercial ? 'sales.settings.savedOn' : 'sales.settings.savedOff') : ''}
      </p>
      <SalesErrorText error={put.error} />
    </section>
  );
}

export function SalesSettingsPage() {
  const { t } = useTranslation();
  // The DATEV export is for commercial sales only.
  const commercial = useSalesSettings().data?.commercial === true;
  return (
    <SalesOnly>
      <PageHeader title={t('sales.settings.title')} />
      <SalesNav />
      <CommercialSwitch />
      {commercial && <DatevSection />}
    </SalesOnly>
  );
}
