import { ChevronRight, CircleHelp } from 'lucide-react';
import { Fragment, type ReactNode, useEffect, useRef } from 'react';
import { useTranslation } from 'react-i18next';
import { Link, useLocation } from 'react-router';
import { cn } from '@vereinos/ui/lib/utils';
import { useMe } from '@/api/hooks';
import { useTitle } from '@/lib/title';
import { coreOrigin } from '@/lib/topbar';

/** The key of the location the document was loaded at. */
let loadKey: string | undefined;

export interface Crumb {
  label: string;
  to?: string;
}

/** Breadcrumbs Spender › Spender-Detail; the last one is the current page. */
export function Breadcrumbs({ items }: { items: Crumb[] }) {
  const { t } = useTranslation();
  return (
    <nav aria-label={t('nav.breadcrumbs')} className="text-body-medium text-on-surface-variant">
      <ol className="flex flex-wrap items-center gap-1">
        {items.map((c, i) => (
          <Fragment key={i}>
            {i > 0 && (
              <li aria-hidden="true" className="flex">
                <ChevronRight className="size-4" />
              </li>
            )}
            <li className="min-w-0">
              {c.to && i < items.length - 1 ? (
                <Link to={c.to} className="text-primary inline-flex min-h-12 min-w-12 items-center underline-offset-4 hover:underline">
                  {c.label}
                </Link>
              ) : (
                <span aria-current={i === items.length - 1 ? 'page' : undefined} className="inline-flex min-h-12 min-w-12 items-center">
                  {c.label}
                </span>
              )}
            </li>
          </Fragment>
        ))}
      </ol>
    </nav>
  );
}

/**
 * The help page of the core for this page (docs/hilfe/<lang>/spenden.md),
 * in a new tab. href is the path at the core,
 * "/hilfe/<page>#<section>";
 * docs/hilfe/hilfe_test.go checks that the section exists.
 */
export function HelpLink({ href, label, className }: { href: string; label?: string; className?: string }) {
  const { t } = useTranslation();
  const me = useMe();
  const core = me.data ? coreOrigin(me.data.coreUrl) : null;
  if (!core) return null;
  return (
    <a
      href={`${core}${href}`}
      target="_blank"
      rel="noopener noreferrer"
      className={cn(
        'text-primary text-label-large inline-flex min-h-12 items-center gap-2 rounded-full px-3 underline-offset-4 hover:underline focus-visible:outline-3 focus-visible:outline-offset-2 focus-visible:outline-ring',
        className,
      )}
    >
      <CircleHelp aria-hidden="true" className="size-5" />
      {label ?? t('help.link')}
    </a>
  );
}

/** Heading of a page with optional breadcrumbs, a subtitle, a help link and buttons. */
export function PageHeader({
  title,
  crumbs,
  subtitle,
  help,
  actions,
}: {
  title: string;
  crumbs?: Crumb[];
  subtitle?: ReactNode;
  help?: string;
  actions?: ReactNode;
}) {
  useTitle(title);
  // After a move within the app the focus goes to the heading of the new
  // page, so a screen reader starts there; not on the first load. A reload
  // keeps history.state, so the first location may have a key of its own.
  const { key } = useLocation();
  loadKey ??= key;
  const heading = useRef<HTMLHeadingElement>(null);
  const first = useRef(key === 'default' || key === loadKey);
  useEffect(() => {
    if (!first.current) heading.current?.focus();
  }, []);
  return (
    <header className="flex flex-col gap-2">
      {crumbs && <Breadcrumbs items={crumbs} />}
      <div className="flex flex-wrap items-start justify-between gap-3">
        <div className="flex min-w-0 flex-col gap-1">
          <h1 ref={heading} tabIndex={-1} className="text-headline-small break-words outline-none">
            {title}
          </h1>
          {subtitle && <div className="text-body-medium text-on-surface-variant">{subtitle}</div>}
        </div>
        <div className="flex flex-wrap items-center gap-2">
          {help && <HelpLink href={help} />}
          {actions}
        </div>
      </div>
    </header>
  );
}
