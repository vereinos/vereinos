import { createContext, useContext, useEffect, useState, type ComponentType, type ReactNode } from 'react';
import { Outlet } from 'react-router';
import { useTranslation } from 'react-i18next';
import { hasAnyRight, mayAdminister } from '@/lib/admin';
import { useGrants, type GrantsState } from '@/lib/grants-context';
import { Forbidden } from './forbidden';

/**
 * Whether the account may open a page that a right of a module can open too:
 * - loading: not known yet;
 * - unknown: the rights could not be loaded; pages load and their API decides;
 * - true/false: known.
 */
export type ModuleAccess = 'loading' | 'unknown' | boolean;

/**
 * Knows whether the account may open such a page, for route, menu and tile
 * alike. direct or admin open it without a request. Only an account with a
 * right outside core.* asks the core, once per set of such rights; a failed
 * request counts as no (fail closed). The core decides again on every call.
 */
export function createModuleAccess(
  direct: readonly string[],
  ask: (signal: AbortSignal) => Promise<boolean>,
): [Provider: ComponentType<{ children: ReactNode }>, useAccess: () => ModuleAccess] {
  const Context = createContext<ModuleAccess | null>(null);

  /** The rights of grants outside the core, sorted; "" for none or one of direct. */
  function moduleRights(grants: GrantsState): string {
    if (grants.state !== 'ready' || hasAnyRight(grants.grants, direct)) return '';
    return [...grants.grants.rights]
      .filter((r) => !r.startsWith('core.'))
      .sort()
      .join(' ');
  }

  /** What is known without asking the core. */
  function directAccess(grants: GrantsState): ModuleAccess {
    if (grants.state === 'loading') return 'loading';
    if (grants.state === 'error') return 'unknown';
    return hasAnyRight(grants.grants, direct);
  }

  function Provider({ children }: { children: ReactNode }) {
    const grants = useGrants();
    const key = moduleRights(grants);
    const [loaded, setLoaded] = useState<{ key: string; allowed: boolean } | undefined>(undefined);

    useEffect(() => {
      if (key === '') return;
      const controller = new AbortController();
      ask(controller.signal).then(
        (allowed) => !controller.signal.aborted && setLoaded({ key, allowed }),
        () => !controller.signal.aborted && setLoaded({ key, allowed: false }),
      );
      return () => controller.abort();
    }, [key]);

    let value = directAccess(grants);
    if (value === false && key !== '') value = loaded?.key === key ? loaded.allowed : 'loading';
    return <Context value={value}>{children}</Context>;
  }

  /** Outside the provider by direct alone. */
  function useAccess(): ModuleAccess {
    const grants = useGrants();
    return useContext(Context) ?? directAccess(grants);
  }

  return [Provider, useAccess];
}

/**
 * Guard of such a page and, with orAdminister, of the overview of the
 * administration, which any of access opens. Like RequireRight it only
 * spares the round trip; every API checks its own right.
 */
export function RequireModuleAccess({ access, orAdminister = false }: { access: readonly ModuleAccess[]; orAdminister?: boolean }) {
  const { t } = useTranslation();
  const grants = useGrants();
  if (grants.state === 'ready' && orAdminister && mayAdminister(grants.grants)) return <Outlet />;
  if (access.includes(true) || access.includes('unknown')) return <Outlet />;
  if (access.includes('loading')) {
    return (
      <p role="status" className="text-body-large">
        {t('admin.loading')}
      </p>
    );
  }
  return <Forbidden />;
}
