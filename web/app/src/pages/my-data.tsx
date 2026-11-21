import { useId } from 'react';
import { useTranslation } from 'react-i18next';
import { DataExportPanel } from '@/components/data-export-panel';
import { OwnMailObjection } from '@/components/mail-objection';
import { PageHeading } from '@/components/page-heading';

/**
 * "My data": the access report (Art. 15 GDPR) of the own account, from the
 * core and every module, as one ZIP for 24 hours.
 */
export function MyDataPage() {
  const { t } = useTranslation();
  const titleId = useId();
  return (
    <div className="flex max-w-2xl flex-col gap-6">
      <header className="flex flex-col gap-2">
        <PageHeading>{t('dataExport.page.title')}</PageHeading>
        <p className="text-body-large text-on-surface-variant">{t('dataExport.page.intro')}</p>
      </header>
      <section aria-labelledby={titleId} className="flex flex-col gap-3 rounded-large bg-surface-container-low p-4">
        <h2 id={titleId} className="text-title-large">
          {t('dataExport.page.section')}
        </h2>
        <p className="text-body-medium">{t('dataExport.page.what')}</p>
        <DataExportPanel />
      </section>
      <OwnMailObjection />
    </div>
  );
}
