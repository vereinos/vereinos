import { NavLink, useLocation } from 'react-router';
import { useTranslation } from 'react-i18next';
import { cn } from '@vereinos/ui/lib/utils';
import { ADMIN_PATH, hasAnyRight, isAdminPath } from '@/lib/admin';
import { useGrants, type GrantsState } from '@/lib/grants-context';
import { ADMIN_DESTINATIONS, MEMBER_DESTINATIONS, type Destination } from './destinations';
import { navIndicatorClass, navItemClass } from './nav-styles';

/** The destinations grants allow; while they are not known only those for everyone. */
export function allowedDestinations(list: Destination[], grants: GrantsState, exportAccess = false): Destination[] {
  return list.filter((d) =>
    d.exportAccess ? exportAccess : !d.anyOf || (grants.state === 'ready' && hasAnyRight(grants.grants, d.anyOf)),
  );
}

/**
 * One <nav> for both layouts: an M3 navigation bar at the bottom below 600px,
 * a navigation rail on the left from 600px (breakpoint "medium"), below the top bar.
 * It holds the destinations of the area the page lies in: the members' area or
 * the administration (/verwaltung). Settings and account open from the profile
 * button of the top bar.
 */
export function Navigation() {
  const { t } = useTranslation();
  const { pathname } = useLocation();
  const grants = useGrants();
  const admin = isAdminPath(pathname);
  const destinations = allowedDestinations(admin ? ADMIN_DESTINATIONS : MEMBER_DESTINATIONS, grants);
  return (
    <nav
      aria-label={t(admin ? 'nav.adminLabel' : 'nav.label')}
      className="fixed inset-x-0 bottom-0 z-20 flex h-20 items-stretch bg-surface-container text-on-surface-variant medium:top-16 medium:right-auto medium:bottom-0 medium:h-auto medium:w-24 medium:flex-col medium:items-center medium:gap-3 medium:py-6"
    >
      <ul className="flex flex-1 items-stretch medium:w-full medium:flex-none medium:flex-col medium:gap-3">
        {destinations.map(({ to, label, icon: Icon }) => (
          <li key={to} className="flex flex-1 medium:flex-none">
            <NavLink
              to={to}
              // Only the start pages match exactly; others stay current on their subpages.
              end={to === '/' || to === ADMIN_PATH}
              className={({ isActive }) =>
                cn(navItemClass, isActive ? 'text-on-surface' : 'text-on-surface-variant')
              }
            >
              {({ isActive }) => (
                <>
                  <span
                    className={cn(
                      navIndicatorClass,
                      isActive
                        ? 'bg-secondary-container text-on-secondary-container'
                        : 'group-hover:bg-on-surface/8',
                    )}
                  >
                    <Icon aria-hidden="true" className="size-6" />
                  </span>
                  <span
                    className={cn(
                      // Long labels ("Benachrichtigungen") hyphenate instead of overflowing the 96px rail.
                      'w-full px-1 text-center text-label-medium hyphens-auto wrap-break-word',
                      isActive && 'font-bold',
                    )}
                  >
                    {t(label)}
                  </span>
                </>
              )}
            </NavLink>
          </li>
        ))}
      </ul>
    </nav>
  );
}
