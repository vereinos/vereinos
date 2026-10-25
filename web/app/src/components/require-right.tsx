import { Outlet } from 'react-router';
import { useTranslation } from 'react-i18next';
import { hasAnyRight } from '@/lib/admin';
import { useGrants } from '@/lib/grants-context';
import { Forbidden } from './forbidden';

/**
 * Guard of the administration routes: shows Forbidden when the own rights
 * hold none of anyOf. If the rights could not be loaded, the page loads
 * anyway: its API decides, and a 403 shows Forbidden there. The guard only
 * spares the round trip; it protects nothing.
 */
export function RequireRight({ anyOf }: { anyOf: readonly string[] }) {
  const { t } = useTranslation();
  const grants = useGrants();
  if (grants.state === 'loading') {
    return (
      <p role="status" className="text-body-large">
        {t('admin.loading')}
      </p>
    );
  }
  if (grants.state === 'ready' && !hasAnyRight(grants.grants, anyOf)) return <Forbidden />;
  return <Outlet />;
}
