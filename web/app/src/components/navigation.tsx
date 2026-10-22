import { NavLink } from 'react-router';
import { useTranslation } from 'react-i18next';
import { cn } from '@vereinos/ui/lib/utils';
import { DESTINATIONS } from './destinations';
import { navIndicatorClass, navItemClass } from './nav-styles';
import { SettingsMenu } from './settings-menu';

/**
 * One <nav> for both layouts: an M3 navigation bar at the bottom below 600px,
 * a navigation rail on the left from 600px (breakpoint "medium").
 */
export function Navigation() {
  const { t } = useTranslation();
  return (
    <nav
      aria-label={t('nav.label')}
      className="fixed inset-x-0 bottom-0 z-20 flex h-20 items-stretch bg-surface-container text-on-surface-variant medium:inset-y-0 medium:right-auto medium:h-auto medium:w-24 medium:flex-col medium:items-center medium:gap-3 medium:py-6"
    >
      <ul className="flex flex-1 items-stretch medium:w-full medium:flex-none medium:flex-col medium:gap-3">
        {DESTINATIONS.map(({ to, label, icon: Icon }) => (
          <li key={to} className="flex flex-1 medium:flex-none">
            <NavLink
              to={to}
              // Only the start page matches exactly; others stay current on their subpages.
              end={to === '/'}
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
                  <span className={cn('text-label-medium', isActive && 'font-bold')}>
                    {t(label)}
                  </span>
                </>
              )}
            </NavLink>
          </li>
        ))}
      </ul>
      <div className="flex flex-1 medium:mt-auto medium:w-full medium:flex-none">
        <SettingsMenu />
      </div>
    </nav>
  );
}
