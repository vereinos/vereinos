import { useCallback, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { useDesktopOnly } from '@/components/desktop-only';
import { DomainSetup } from '@/components/domain-setup';
import { Forbidden } from '@/components/forbidden';
import { PageHeading } from '@/components/page-heading';

/** Verwaltung → Verein → "Domain and certificates": the setup step "Domain" outside the wizard. */
export function DomainPage() {
  const { t } = useTranslation();
  const [forbidden, setForbidden] = useState(false);
  const onForbidden = useCallback(() => setForbidden(true), []);
  const desktop = useDesktopOnly('domain');
  if (forbidden) return <Forbidden />;
  return (
    <div className="flex flex-col gap-6">
      <header className="flex flex-col gap-2">
        <PageHeading>{t('domain.page.title')}</PageHeading>
        <p className="text-body-large text-on-surface-variant">{t('domain.page.intro')}</p>
      </header>
      {desktop.blocked ? desktop.notice : <DomainSetup onForbidden={onForbidden} />}
    </div>
  );
}
