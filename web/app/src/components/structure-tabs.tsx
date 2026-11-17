import { Link, useLocation } from 'react-router';
import { useTranslation } from 'react-i18next';
import { cn } from '@vereinos/ui/lib/utils';
import { useGrants } from '@/lib/grants-context';
import { STRUCTURE_SECTIONS } from './destinations';
import { allowedDestinations } from './navigation';

/**
 * The pages of the destination "Structure" (departments, groups) as M3
 * secondary tabs: links, the current one marked, so each page is one
 * address and the browser history works. With only one page allowed there
 * is nothing to switch and nothing is shown.
 */
export function StructureTabs() {
  const { t } = useTranslation();
  const { pathname } = useLocation();
  const grants = useGrants();
  const tabs = allowedDestinations(STRUCTURE_SECTIONS, grants);
  if (tabs.length < 2) return null;
  return (
    <nav aria-label={t('nav.structureTabs')} className="-mt-2 border-b border-outline-variant" data-structure-tabs="">
      <ul className="flex">
        {tabs.map(({ to, label }) => {
          const active = pathname === to || pathname.startsWith(`${to}/`);
          return (
            <li key={to} className="flex flex-1 medium:flex-none">
              <Link
                to={to}
                aria-current={active ? 'page' : undefined}
                className={cn(
                  'flex min-h-12 flex-1 items-center justify-center border-b-2 px-4 text-title-small hover:bg-on-surface/8 focus-visible:outline-3 focus-visible:outline-solid focus-visible:-outline-offset-3 focus-visible:outline-ring',
                  active ? 'border-primary text-on-surface' : 'border-transparent text-on-surface-variant',
                )}
              >
                {t(label)}
              </Link>
            </li>
          );
        })}
      </ul>
    </nav>
  );
}
