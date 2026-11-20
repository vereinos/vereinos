import { createContext, useContext, useEffect, useState, type ReactNode } from 'react';
import { Outlet } from 'react-router';
import { useTranslation } from 'react-i18next';
import { hasAnyRight, mayAdminister } from '@/lib/admin';
import { EXPORT_RIGHTS, wizardAccess } from '@/lib/club-export';
import { useGrants, type GrantsState } from '@/lib/grants-context';
import { Forbidden } from './forbidden';

/**
 * Whether the account may open the export wizard (/verwaltung/export):
 * - loading: not known yet;
 * - unknown: the rights could not be loaded; pages load and their API decides;
 * - true/false: known.
 */
export type ExportAccess = 'loading' | 'unknown' | boolean;

const ExportAccessContext = createContext<ExportAccess | null>(null);

/** The rights of grants outside the core, sorted; "" for none or one of EXPORT_RIGHTS. */
function moduleRights(grants: GrantsState): string {
  if (grants.state !== 'ready' || hasAnyRight(grants.grants, EXPORT_RIGHTS)) return '';
  return [...grants.grants.rights]
    .filter((r) => !r.startsWith('core.'))
    .sort()
    .join(' ');
}

/** What is known without asking the core. */
function directAccess(grants: GrantsState): ExportAccess {
  if (grants.state === 'loading') return 'loading';
  if (grants.state === 'error') return 'unknown';
  return hasAnyRight(grants.grants, EXPORT_RIGHTS);
}

/**
 * Knows whether the account may open the export wizard, for route, menu
 * and tile alike. EXPORT_RIGHTS or admin open it without a request. Only
 * an account with a right outside core.* asks GET /kinds, once per set of
 * such rights, and takes its "wizard"; a failed request counts as no
 * (fail closed). The core decides again on every call.
 */
export function ExportAccessProvider({ children }: { children: ReactNode }) {
  const grants = useGrants();
  const key = moduleRights(grants);
  const [loaded, setLoaded] = useState<{ key: string; wizard: boolean } | undefined>(undefined);

  useEffect(() => {
    if (key === '') return;
    const controller = new AbortController();
    wizardAccess(controller.signal).then(
      (wizard) => !controller.signal.aborted && setLoaded({ key, wizard }),
      () => !controller.signal.aborted && setLoaded({ key, wizard: false }),
    );
    return () => controller.abort();
  }, [key]);

  let value = directAccess(grants);
  if (value === false && key !== '') value = loaded?.key === key ? loaded.wizard : 'loading';
  return <ExportAccessContext value={value}>{children}</ExportAccessContext>;
}

/** Whether the account may open the export wizard; outside an ExportAccessProvider by EXPORT_RIGHTS alone. */
export function useExportAccess(): ExportAccess {
  const grants = useGrants();
  return useContext(ExportAccessContext) ?? directAccess(grants);
}

/**
 * Guard of the export and, with orAnyOf, of the overview of the
 * administration: open with one of orAnyOf or with export access
 * (useExportAccess). Like RequireRight it only spares the round trip;
 * every API checks its own right.
 */
export function RequireExport({ orAnyOf, orAdminister = false }: { orAnyOf?: readonly string[]; orAdminister?: boolean }) {
  const { t } = useTranslation();
  const grants = useGrants();
  const access = useExportAccess();
  if (grants.state === 'ready' && orAnyOf && hasAnyRight(grants.grants, orAnyOf)) return <Outlet />;
  if (grants.state === 'ready' && orAdminister && mayAdminister(grants.grants)) return <Outlet />;
  if (access === 'loading') {
    return (
      <p role="status" className="text-body-large">
        {t('admin.loading')}
      </p>
    );
  }
  if (access === false) return <Forbidden />;
  return <Outlet />;
}
