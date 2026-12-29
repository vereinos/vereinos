import { useCallback, useEffect, useId, useRef, useState, type ReactNode } from 'react';
import { Link, useLocation } from 'react-router';
import { Ellipsis, Info, PanelLeftClose, PanelLeftOpen } from 'lucide-react';
import { useTranslation } from 'react-i18next';
import { Tooltip } from '@vereinos/ui/components/tooltip';
import { cn } from '@vereinos/ui/lib/utils';
import { ADMIN_PATH, hasAnyRight, hasAnyRightSomewhere, isAdminPath } from '@/lib/admin';
import { useCoreVersion } from '@/lib/core-version';
import { useGrants, type GrantsState } from '@/lib/grants-context';
import { useSettings } from '@/lib/settings-context';
import { ADMIN_DESTINATIONS, MEMBER_DESTINATIONS, type Destination, type DestinationAccess } from './destinations';
import { navIndicatorClass, navItemClass } from './nav-styles';

/**
 * The destinations grants allow; while they are not known only those for
 * everyone. A destination with sections keeps the allowed ones and leads
 * to the first of them.
 */
export function allowedDestinations(list: Destination[], grants: GrantsState, access: Partial<Record<DestinationAccess, boolean>> = {}): Destination[] {
  const allowed = (d: Destination) =>
    d.access
      ? access[d.access] === true
      : !d.anyOf || (grants.state === 'ready' && (d.somewhere ? hasAnyRightSomewhere : hasAnyRight)(grants.grants, d.anyOf));
  return list.flatMap((d) => {
    if (!d.sections) return allowed(d) ? [d] : [];
    const sections = d.sections.filter(allowed);
    return sections.length > 0 ? [{ ...d, to: sections[0]!.to, sections }] : [];
  });
}

/** How many destinations the M3 navigation bar below 600px holds. */
export const BAR_MAX = 5;

/** Whether a link to `to` is current on pathname (start pages only exactly). */
function current(to: string, pathname: string): boolean {
  if (to === '/' || to === ADMIN_PATH) return pathname === to;
  return pathname === to || pathname.startsWith(to + '/');
}

/** Whether destination d is current on pathname: its page or one of its sections, with their subpages. */
export function isCurrent(d: Destination, pathname: string): boolean {
  return d.sections ? d.sections.some((s) => current(s.to, pathname)) : current(d.to, pathname);
}

/**
 * The destinations hidden in the navigation bar below 600px: with more than
 * BAR_MAX, all from the BAR_MAX-th on; the bar shows the others and "More",
 * which lists them (M3: at most five destinations in the bar).
 */
export function hiddenInBar(destinations: Destination[]): Set<string> {
  if (destinations.length <= BAR_MAX) return new Set();
  return new Set(destinations.slice(BAR_MAX - 1).map((d) => d.to));
}

/**
 * One <nav> for both layouts: an M3 navigation bar at the bottom below 600px,
 * a navigation rail on the left from 600px (breakpoint "medium"), below the top bar.
 * It holds the destinations of the area the page lies in: the members' area or
 * the administration (/verwaltung). The rail shows all of them, the bar at
 * most BAR_MAX, the rest behind "More" (hiddenInBar). Settings and account
 * open from the profile button of the top bar.
 *
 * The rail can drop its labels (settings.rail, per device): it narrows to
 * 80px and keeps each label for screen readers and as tooltip. The bar below
 * 600px stays as it is.
 */
export function Navigation() {
  const { t } = useTranslation();
  const { pathname } = useLocation();
  const grants = useGrants();
  const { settings, update } = useSettings();
  const listId = useId();
  const admin = isAdminPath(pathname);
  const destinations = allowedDestinations(admin ? ADMIN_DESTINATIONS : MEMBER_DESTINATIONS, grants);
  const hidden = hiddenInBar(destinations);
  const iconsOnly = settings.rail === 'icons';
  return (
    <nav
      aria-label={t(admin ? 'nav.adminLabel' : 'nav.label')}
      className={cn(
        'fixed inset-x-0 bottom-0 z-20 flex h-20 items-stretch bg-surface-container text-on-surface-variant medium:top-16 medium:right-auto medium:bottom-0 medium:h-auto medium:flex-col medium:items-center medium:gap-3 medium:py-6 motion-safe:transition-[width]',
        iconsOnly ? 'medium:w-20' : 'medium:w-24',
      )}
    >
      <ul id={listId} className="flex flex-1 items-stretch medium:w-full medium:flex-none medium:flex-col medium:gap-3">
        {destinations.map((d) => (
          <li key={d.to} className={cn('flex flex-1 medium:flex-none', hidden.has(d.to) && 'max-medium:hidden')}>
            <Item destination={d} pathname={pathname} iconsOnly={iconsOnly} />
          </li>
        ))}
      </ul>
      {hidden.size > 0 && (
        <More
          destinations={destinations.filter((d) => hidden.has(d.to))}
          pathname={pathname}
        />
      )}
      {admin && <Version iconsOnly={iconsOnly} />}
      <Tooltip mode="label" text={t(iconsOnly ? 'nav.rail.expand' : 'nav.rail.collapse')}>
        <button
          type="button"
          aria-expanded={!iconsOnly}
          aria-controls={listId}
          aria-label={t('nav.rail.toggle')}
          onClick={() => update({ rail: iconsOnly ? 'labels' : 'icons' })}
          className={cn(
            'flex size-12 shrink-0 items-center justify-center rounded-full text-on-surface-variant hover:bg-on-surface/8 focus-visible:outline-3 focus-visible:outline-solid focus-visible:-outline-offset-3 focus-visible:outline-ring max-medium:hidden',
            // The version block holds the foot of the rail in the administration.
            !admin && 'medium:mt-auto',
          )}
          data-rail-toggle=""
        >
          {iconsOnly ? <PanelLeftOpen aria-hidden="true" className="size-6" /> : <PanelLeftClose aria-hidden="true" className="size-6" />}
        </button>
      </Tooltip>
    </nav>
  );
}

/**
 * The version of the core at the foot of the rail, above the toggle; only in
 * the administration and only from 600px. With labels as selectable text,
 * without them an info symbol whose name and tooltip carry the text. While
 * loading the block keeps its height; after an error it is left out.
 */
function Version({ iconsOnly }: { iconsOnly: boolean }) {
  const { t } = useTranslation();
  const version = useCoreVersion();
  // Nothing to show, but the toggle stays at the foot of the rail.
  if (version.state === 'error') return <div className="max-medium:hidden medium:mt-auto" />;
  const text = version.state === 'ok' ? t('nav.version.text', { version: version.version }) : '';
  return (
    <div className="flex min-h-12 w-full shrink-0 items-center justify-center px-1 max-medium:hidden medium:mt-auto" data-core-version="">
      {text &&
        (iconsOnly ? (
          <Tooltip mode="label" text={text}>
            <span
              tabIndex={0}
              role="img"
              aria-label={text}
              className="flex size-12 items-center justify-center rounded-full text-on-surface-variant focus-visible:outline-3 focus-visible:outline-solid focus-visible:-outline-offset-3 focus-visible:outline-ring"
            >
              <Info aria-hidden="true" className="size-6" />
            </span>
          </Tooltip>
        ) : (
          <p className="w-full text-center text-label-small text-on-surface-variant select-text [overflow-wrap:anywhere]">{text}</p>
        ))}
    </div>
  );
}

/**
 * One destination: icon in its indicator and label below. Only the start
 * pages are current exactly; others stay current on their subpages, a
 * destination with sections on each of them.
 */
function Item({
  destination,
  pathname,
  onBar = true,
  iconsOnly = false,
}: {
  destination: Destination;
  pathname: string;
  onBar?: boolean;
  /** The rail without labels: the label stays for screen readers and shows on hover. */
  iconsOnly?: boolean;
}) {
  const { t } = useTranslation();
  const { to, label, icon: Icon } = destination;
  const active = isCurrent(destination, pathname);
  const link = (
    <Link
      to={to}
      aria-current={active ? 'page' : undefined}
      className={
        onBar
          ? cn(navItemClass, active ? 'text-on-surface' : 'text-on-surface-variant')
          : cn(moreItemClass, active ? 'bg-secondary-container text-on-secondary-container' : 'text-on-surface')
      }
    >
      {onBar ? (
        <>
          <Indicator icon={<Icon aria-hidden="true" className="size-6" />} active={active} />
          <Label text={t(label)} active={active} srOnly={iconsOnly} />
        </>
      ) : (
        <>
          <Icon aria-hidden="true" className="size-6 shrink-0" />
          <span className={cn(active && 'font-bold')}>{t(label)}</span>
        </>
      )}
    </Link>
  );
  // The label is in the link already; the tooltip only shows it.
  return iconsOnly ? <Tooltip mode="label" text={t(label)}>{link}</Tooltip> : link;
}

function Indicator({ icon, active }: { icon: ReactNode; active: boolean }) {
  return (
    <span
      className={cn(
        navIndicatorClass,
        active ? 'bg-secondary-container text-on-secondary-container' : 'group-hover:bg-on-surface/8',
      )}
    >
      {icon}
    </span>
  );
}

/** srOnly: only on the rail, for screen readers; the bar below 600px keeps it. */
function Label({ text, active, srOnly = false }: { text: string; active: boolean; srOnly?: boolean }) {
  return (
    <span
      className={cn(
        // Long labels ("Benachrichtigungen") hyphenate instead of overflowing the 96px rail.
        'w-full px-1 text-center text-label-medium hyphens-auto wrap-break-word',
        active && 'font-bold',
        srOnly && 'medium:sr-only',
      )}
    >
      {text}
    </span>
  );
}

const moreItemClass =
  'flex min-h-12 w-full items-center gap-3 rounded-medium px-3 py-2 text-body-large hover:bg-on-surface/8 focus-visible:outline-3 focus-visible:outline-solid focus-visible:-outline-offset-3 focus-visible:outline-ring';

/**
 * "More" in the navigation bar below 600px: a button that opens the list of
 * the destinations the bar has no room for. It is marked as current when
 * the page is one of them. Escape and a click outside close the list
 * (Escape gives the focus back to the button), and so does going to
 * another page.
 */
function More({ destinations, pathname }: { destinations: Destination[]; pathname: string }) {
  const { t } = useTranslation();
  const [open, setOpen] = useState(false);
  const wrap = useRef<HTMLDivElement>(null);
  const button = useRef<HTMLButtonElement>(null);
  const listId = useId();
  const active = destinations.some((d) => isCurrent(d, pathname));

  const close = useCallback(() => {
    setOpen(false);
    button.current?.focus();
  }, []);

  useEffect(() => {
    if (!open) return;
    wrap.current?.querySelector<HTMLElement>('a')?.focus();
    const outside = (e: PointerEvent) => {
      if (!wrap.current?.contains(e.target as Node)) setOpen(false);
    };
    document.addEventListener('pointerdown', outside);
    return () => document.removeEventListener('pointerdown', outside);
  }, [open]);

  // Going to another page closes the list; the focus goes to the heading
  // of the new page, as after every navigation.
  const seen = useRef(pathname);
  useEffect(() => {
    if (seen.current === pathname) return;
    seen.current = pathname;
    setOpen(false);
  }, [pathname]);

  return (
    <div
      ref={wrap}
      className="relative flex w-1/5 shrink-0 medium:hidden"
      onKeyDown={(e) => {
        if (e.key === 'Escape' && open) {
          e.stopPropagation();
          close();
        }
      }}
      data-nav-more=""
    >
      <button
        ref={button}
        type="button"
        aria-expanded={open}
        aria-controls={open ? listId : undefined}
        onClick={() => setOpen((o) => !o)}
        className={cn(navItemClass, active ? 'text-on-surface' : 'text-on-surface-variant')}
        data-active={active || undefined}
      >
        <Indicator icon={<Ellipsis aria-hidden="true" className="size-6" />} active={active} />
        <Label text={t('nav.more')} active={active} />
      </button>
      {open && (
        <ul
          id={listId}
          className="absolute end-2 bottom-full mb-2 flex w-max max-w-[calc(100vw-2rem)] min-w-48 flex-col gap-1 rounded-large bg-surface-container p-2 shadow-md shadow-shadow/30"
        >
          {destinations.map((d) => (
            <li key={d.to}>
              <Item destination={d} pathname={pathname} onBar={false} />
            </li>
          ))}
        </ul>
      )}
    </div>
  );
}
