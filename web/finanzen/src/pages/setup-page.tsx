import type { ReactNode } from 'react';
import { useTranslation } from 'react-i18next';
import { NoAccessPage } from '@/components/states';
import { NotForSubCash } from '@/components/sub-cash';
import { usePermissions } from '@/lib/rights';

/** A page of the setup: only with finanzen.einrichten, else "Kein Zugriff" (for a sub cash box with its own text) and nothing loads. */
export function SetupOnly({ children }: { children: ReactNode }) {
  const { t } = useTranslation();
  const may = usePermissions();
  if (!may.setup) {
    return (
      <NotForSubCash>
        <NoAccessPage text={t('noAccess.setup')} />
      </NotForSubCash>
    );
  }
  return <>{children}</>;
}
