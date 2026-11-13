import { ChevronRight } from 'lucide-react';
import { Fragment, type ReactNode } from 'react';
import { useTranslation } from 'react-i18next';
import { Link } from 'react-router';
import { useTitle } from '@/lib/title';

export interface Crumb {
  label: string;
  to?: string;
}

/** Breadcrumbs Stand › Volk › Durchsicht; the last one is the current page. */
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
                <Link
                  to={c.to}
                  className="text-primary inline-flex min-h-12 min-w-12 items-center underline-offset-4 hover:underline"
                >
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

/** Heading of a page with optional breadcrumbs, a subtitle and buttons. */
export function PageHeader({
  title,
  crumbs,
  subtitle,
  actions,
}: {
  title: string;
  crumbs?: Crumb[];
  subtitle?: ReactNode;
  actions?: ReactNode;
}) {
  useTitle(title);
  return (
    <header className="flex flex-col gap-2">
      {crumbs && <Breadcrumbs items={crumbs} />}
      <div className="flex flex-wrap items-start justify-between gap-3">
        <div className="flex min-w-0 flex-col gap-1">
          <h1 className="text-headline-small break-words">{title}</h1>
          {subtitle && <div className="text-body-medium text-on-surface-variant">{subtitle}</div>}
        </div>
        {actions && <div className="flex flex-wrap gap-2">{actions}</div>}
      </div>
    </header>
  );
}
