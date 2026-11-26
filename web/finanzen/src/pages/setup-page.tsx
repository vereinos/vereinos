import type { ReactNode } from 'react';
import { useTranslation } from 'react-i18next';
import { NoAccessPage } from '@/components/states';
import { usePermissions } from '@/lib/rights';

/** A page of the setup: only with finanzen.einrichten, else "Kein Zugriff" and nothing loads. */
export function SetupOnly({ children }: { children: ReactNode }) {
  const { t } = useTranslation();
  const may = usePermissions();
  if (!may.setup) return <NoAccessPage text={t('noAccess.setup')} />;
  return <>{children}</>;
}
